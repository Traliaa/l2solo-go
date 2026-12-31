package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

type castleWall struct {
	ID, HP, Defence, Z, Height int32
	Corners                    [4][2]int32
}

func (w castleWall) nearest(p point) point {
	lo, hi := w.Corners[0], w.Corners[0]
	for _, v := range w.Corners[1:] {
		for i := range 2 {
			lo[i] = min(lo[i], v[i])
			hi[i] = max(hi[i], v[i])
		}
	}
	return point{max(lo[0], min(hi[0], p.x)), max(lo[1], min(hi[1], p.y)), max(w.Z, min(w.Z+w.Height, p.z))}
}

type siegeObjects struct {
	retired     atomic.Bool
	start       time.Time
	phase, lord int32
	walls       map[int32]castleWall
	durability  map[int32]int32
	towers      []*npc
	traps       []castleTrap
	guards      []*npc
}
type castleArmy struct {
	Guards    [][7]int32
	Templates []json.RawMessage
	Walls     []castleWall
	defs      map[int32]*npcData
}

func (m *castleMap) prepareArmy() error {
	if len(m.Walls) != 9 || len(m.Guards) == 0 {
		return fmt.Errorf("incomplete Gludio data")
	}
	m.defs = map[int32]*npcData{}
	for _, raw := range m.Templates {
		d := new(npcData)
		if e := gamedata.DecodeDefinition(raw, d); e != nil {
			return e
		}
		if d.Stats.HP.Value <= 0 || d.Stats.Attack.Speed <= 0 {
			return fmt.Errorf("bad guard %d", d.ID)
		}
		d.armed = true
		m.defs[d.ID] = d
	}
	seen := map[int32]bool{}
	for _, r := range m.Guards {
		if seen[r[0]] || m.defs[r[1]] == nil || r[0] <= 0 || r[6] < 0 {
			return fmt.Errorf("invalid guard spawn")
		}
		seen[r[0]] = true
	}
	clear(seen)
	for _, w := range m.Walls {
		if seen[w.ID] || w.ID < 19210001 || w.ID > 19210009 || w.HP <= 0 || w.Defence <= 0 || w.Height <= 0 {
			return fmt.Errorf("invalid Gludio door")
		}
		seen[w.ID] = true
	}
	return nil
}
func (g *Game) newPhase(row storage.InterludeCastle, rows []storage.SiegeClansRow, old *NobleField) *NobleField {
	levels, hired, err := decodeDefences(row, g.gludio)
	if err != nil {
		return nil
	}
	m := g.gludio
	c := CastleField{Inside: insideAreas(m.Zone), Headquarters: insideAreas(m.HQ), Attackers: map[int32]bool{}, Defenders: map[int32]bool{}, GateID: 19210001, GateX: m.Gate[0], GateY: m.Gate[1], GateZ: m.Gate[2], GateHP: m.HP, GateDef: m.Defence}
	if row.Lord.Valid {
		c.Defenders[row.Lord.Int32] = true
	}
	for _, r := range rows {
		if r.Defending || r.Clan == row.Lord.Int32 {
			c.Defenders[r.Clan] = true
			continue
		}
		c.Attackers[r.Clan] = true
	}
	f := &NobleField{active: true, flags: map[int32]Headquarters{}, castle: c}
	f.siegeObjects = siegeObjects{start: row.StartAt, phase: row.Phase, lord: row.Lord.Int32, walls: map[int32]castleWall{}, durability: map[int32]int32{}}
	if old != nil {
		old.mu.Lock()
		old.active = false
		old.retired.Store(true)
		for clan, flag := range old.flags {
			if c.Attackers[clan] {
				f.flags[clan] = flag
			}
		}
		f.guards = old.guards
	} else if !row.Lord.Valid {
		for _, r := range m.Guards {
			d := m.defs[r[1]]
			hp := int32(d.Stats.HP.Value * g.mods.conAt(d.Stats.Con))
			n := &npc{castleGuard: true, id: 0x31000000 + r[0], data: d, point: point{r[2], r[3], r[4]}, heading: r[5], maxHP: hp, hp: hp, respawn: time.Duration(r[6]) * time.Second}
			f.guards = append(f.guards, n)
		}
	}
	for _, w := range m.Walls {
		for key, pair := range gludioPairs {
			if w.ID == pair[0] || w.ID == pair[1] {
				w.HP *= max(1, levels[key])
			}
		}
		f.walls[w.ID] = w
		hp := w.HP
		if old != nil {
			hp = min(w.HP, old.durability[w.ID])
			if hp == 0 {
				hp = w.HP / 2
			}
		}
		f.durability[w.ID] = hp
	}
	if old != nil {
		old.mu.Unlock()
		for _, guard := range f.guards {
			guard.mu.Lock()
			guard.cancelGuardCast()
			guard.forgetGuardTarget()
			guard.mu.Unlock()
		}
	}
	g.spawnCastleArmy(f, hired, levels, old)
	f.castle.GateHP = f.durability[c.GateID]
	return f
}

func (s *play) transferGludio(ctx context.Context, f *NobleField) error {
	g := s.game
	c := &g.siege
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current != f {
		return errRefused
	}
	// Alliance changes during Seal of Ruler count until capture. Use the
	// same snapshot for the victory decision and SwitchGludio, even if a
	// clan joins or leaves between the two SQL statements.
	tx, e := g.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback() }()
	q := g.q.WithTx(tx)
	id := s.actor.id
	phase := storage.SiegeClansParams{Castle: 1, StartAt: f.start}
	current, e := q.SiegeClans(ctx, phase)
	if e != nil {
		return e
	}
	finalWin := gludioImmediateVictory(f.lord, id, current)
	if _, e = q.EngraveGludio(ctx, storage.EngraveGludioParams{StartAt: f.start, Phase: f.phase, Winner: id, FinalWin: finalWin}); e != nil {
		return e
	}
	var row storage.InterludeCastle
	var sides []storage.SiegeClansRow
	if !finalWin {
		if f.lord > 0 {
			if e = q.FormerLordAttacks(ctx, storage.FormerLordAttacksParams{StartAt: f.start, Clan: f.lord}); e != nil {
				return e
			}
		}
		if e = q.SwitchGludio(ctx, storage.SwitchGludioParams{StartAt: f.start, Leader: id}); e != nil {
			return e
		}
		row, e = q.CastleStatus(ctx, 1)
		if e != nil {
			return e
		}
		sides, e = q.SiegeClans(ctx, phase)
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if finalWin {
		f.End()
		c.current = nil
	} else {
		c.current = g.newPhase(row, sides, f)
	}
	c.next = time.Time{}
	s.battlefield = c.current
	return nil
}

func (s *play) hqSpawn() (point, bool) {
	f := s.battlefield
	if f == nil || s.actor == nil || !s.inSiege(f) || !f.castle.Attackers[s.actor.clan.id] {
		return point{}, false
	}
	_, h := f.Status(s.actor.clan.id)
	return point{h.X, h.Y, h.Z}, h.HP > 0
}
func (s *play) castleBlocks(path []point) bool {
	f := s.battlefield
	if f == nil || s.mount == 12621 {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, w := range f.walls {
		if f.durability[id] == 0 {
			continue
		}
		for _, p := range path {
			if w.nearest(p) == p {
				return true
			}
		}
	}
	return false
}
func (s *play) guardHostile(n *npc) bool {
	f := s.battlefield
	return f != nil && !f.retired.Load() && s.actor != nil && !f.castle.Defenders[s.actor.clan.id] && s.inSiege(f) && n.castleGuard
}
