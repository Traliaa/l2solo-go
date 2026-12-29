package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type castleMap struct {
	castleArmy
	castleDefences
	Relic               json.RawMessage
	Spawn               [4]int32
	Flag                json.RawMessage
	Zone, HQ, NoLanding []territory
	Gate                [3]int32
	Manager             [4]int32
	HP, Defence         int32
}

func insideAreas(zones []territory) func(int32, int32, int32) bool {
	return func(x, y, z int32) bool {
		for _, a := range zones {
			if z >= a.Min && z <= a.Max && a.contains(x, y) {
				return true
			}
		}
		return false
	}
}
func (p *gamePack) loadCastle(root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "data/gludio.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	m := new(castleMap)
	if err = json.Unmarshal(raw, m); err != nil {
		return err
	}
	if len(m.HQ) == 0 || len(m.NoLanding) == 0 || m.HP <= 0 || m.Defence <= 0 || !insideAreas(m.Zone)(m.Gate[0], m.Gate[1], m.Gate[2]) {
		return fmt.Errorf("invalid Gludio geometry")
	}
	d, err := destinyDefs(root, 35101, 35100, 35102, 13002, 13004)
	if err != nil {
		return err
	}
	n := &npc{id: 0x20000000 + int32(p.report.NPCs), data: d[35101], point: point{m.Manager[0], m.Manager[1], m.Manager[2]}, heading: m.Manager[3], hp: 1, maxHP: 1}
	k := cellID(n.point)
	p.npcs[k] = append(p.npcs[k], n)
	p.report.NPCs++
	p.headquarters = new(npcData)
	if err := gamedata.DecodeDefinition(m.Flag, p.headquarters); err != nil {
		return err
	}
	if p.headquarters.ID != 35062 {
		return fmt.Errorf("invalid HQ")
	}
	relic := new(npcData)
	if err := gamedata.DecodeDefinition(m.Relic, relic); err != nil {
		return err
	}
	if relic.ID != 35063 {
		return fmt.Errorf("invalid artifact")
	}
	p.relic = &npc{id: 0x20000000 + int32(p.report.NPCs), data: relic, point: point{m.Spawn[0], m.Spawn[1], m.Spawn[2]}, heading: m.Spawn[3], hp: 1, maxHP: 1}
	k = cellID(p.relic.point)
	p.npcs[k] = append(p.npcs[k], p.relic)
	p.report.NPCs++
	if err := m.prepareArmy(); err != nil {
		return err
	}
	if err := p.loadDefences(root, m, d); err != nil {
		return err
	}
	if err := p.bindServitors(root, m); err != nil {
		return err
	}
	p.gludio = m
	return nil
}

type castleClock struct {
	postings    []hiredGuard
	single      bool
	mu          sync.Mutex
	next, start time.Time
	current     *NobleField
}

func (s *play) syncCastle(now time.Time) error {
	g := s.game
	m := g.gludio
	if m == nil {
		return nil
	}
	pos := position(s.selected)
	if !insideAreas(m.Zone)(pos.x, pos.y, pos.z) {
		s.battlefield = nil
		return s.showPostings(nil)
	}
	current, err := s.refreshCastle(now)
	if err != nil {
		return err
	}
	g.siege.mu.Lock()
	posts := g.siege.postings
	g.siege.mu.Unlock()
	if err := s.showPostings(posts); err != nil {
		return err
	}
	previous := s.battlefield
	s.battlefield = current
	if previous != nil && previous != current {
		s.target = 0
		s.pending = nil
		s.ready = time.Time{}
		s.move.path = nil
		s.move.remaining = nil
		s.auto = nil
		if err := s.send(s.info()); err != nil {
			return err
		}
		if current != nil && s.health > 0 && !current.castle.Defenders[s.actor.clan.id] {
			dest, ok := s.hqSpawn()
			if !ok {
				options := g.restart.town(pos, s.base().race)
				if len(options) == 0 {
					return nil
				}
				dest = options[0]
			}
			if _, loaded := g.geo.nearest(dest); loaded {
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = dest.x, dest.y, dest.z
				s.move = motion{dirty: true}
				return s.send(packet{0x28}.ints(s.actor.id, dest.x, dest.y, dest.z, 0, 0))
			}
		}
	}
	return nil
}
func (s *play) refreshCastle(now time.Time) (*NobleField, error) {
	g := s.game
	c := &g.siege
	c.mu.Lock()
	defer c.mu.Unlock()
	if !now.Before(c.next) {
		ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
		defer cancel()
		row, e := g.q.CastleStatus(ctx, 1)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return nil, e
		}
		c.postings = nil
		if e == nil && now.Before(row.StartAt) {
			_, posts, err := decodeDefences(row, g.gludio)
			if err != nil {
				return nil, err
			}
			c.postings = posts
		}
		active := e == nil && !now.Before(row.StartAt) && now.Before(row.StartAt.Add(2*time.Hour))
		if e == nil && !now.Before(row.StartAt.Add(2*time.Hour)) {
			if err := g.q.FinishGludio(ctx, row.StartAt); err != nil {
				return nil, err
			}
		}
		if c.current != nil && (!active || !c.start.Equal(row.StartAt) || c.current.phase != row.Phase) {
			c.current.End()
			c.current = nil
		}
		if active && c.current == nil {
			ids, err := g.q.SiegeClans(ctx, storage.SiegeClansParams{Castle: 1, StartAt: row.StartAt})
			if err != nil {
				return nil, err
			}
			if len(ids) > 0 {
				c.current, c.single = g.newPhase(row, ids, nil)
				if c.current == nil {
					return nil, fmt.Errorf("invalid castle defences")
				}
				if len(c.current.castle.Attackers) == 0 {
					c.current = nil
				}
				c.start = row.StartAt
			}
		}
		c.next = now.Add(time.Second)
		if e == nil && now.Before(row.StartAt) {
			c.next = minTimeCastle(c.next, row.StartAt)
		}
		if active {
			c.next = minTimeCastle(c.next, row.StartAt.Add(2*time.Hour))
		}
	}
	return c.current, nil
}
func minTimeCastle(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (s *play) showCastle() error {
	f := s.battlefield
	var out []packet
	if f == nil {
		for id := range s.wallHealth {
			out = append(out, packet{0x12}.ints(id, 0))
		}
		s.wallHealth = nil
	} else {
		if s.wallHealth == nil {
			s.wallHealth = map[int32]int32{}
		}
		f.mu.Lock()
		for id, w := range f.walls {
			hp := f.durability[id]
			if prev, seen := s.wallHealth[id]; seen && prev == hp {
				continue
			}
			s.wallHealth[id] = hp
			var closed int32
			if hp > 0 {
				closed = 1
			}
			out = append(out, packet{0x4c}.ints(id, id, 1, 1, closed, w.HP, hp, 0, 0))
		}
		f.mu.Unlock()
	}
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}
func mountKind(id int32) byte {
	if id == 12621 {
		return 2
	}
	if id >= 12526 && id <= 12528 {
		return 1
	}
	return 0
}
func mountDisplay(id int32) int32 {
	if id == 0 {
		return 0
	}
	return id + 1000000
}
func flySpeeds(id, run, walk int32) (int32, int32) {
	if id == 12621 {
		return run, walk
	}
	return 0, 0
}

func (s *play) nearbyFlags(out []*npc) []*npc {
	f := s.battlefield
	if f == nil || s.game.headquarters == nil {
		return out
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active {
		return out
	}
	out = append(out, f.guards...)
	out = append(out, f.towers...)
	for clan, v := range f.flags {
		if v.HP <= 0 {
			continue
		}
		pos := point{v.X, v.Y, v.Z}
		if nearCell(cellID(pos), cellID(position(s.selected))) {
			out = append(out, &npc{id: 0x40000000 + clan, flagClan: clan, data: s.game.headquarters, point: pos, hp: v.HP, maxHP: 100000})
		}
	}
	return out
}
func (s *play) attackFlag(n *npc, now time.Time) error {
	fail := func() error { return s.send(packet{37}) }
	f := s.battlefield
	if f == nil || !s.inSiege(f) {
		return fail()
	}
	_, v := f.Status(n.flagClan)
	if v.HP <= 0 || n.point != (point{v.X, v.Y, v.Z}) {
		return fail()
	}
	if s.target != n.id {
		s.target = n.id
		return s.send(packet{0xa6}.ints(n.id).short(0).ints(0), packet{14}.ints(n.id, 2, 9, v.HP, 10, 100000))
	}
	t, _, _ := s.attributes()
	if s.actor.clan.id == n.flagClan || s.mount != 0 || s.sitting || len(s.pending) > 0 || now.Before(s.ready) || t.pSpeed <= 0 || distance3(position(s.selected), n.point) > float64(t.reach)+80 || s.game.geo == nil || !s.game.geo.canSeeTarget(position(s.selected), n.point) {
		return fail()
	}
	damage := physicalSkillDamage(t.attack, 0, 1, 753, 1, false)
	if damage < 1 || !f.DamageHeadquarters(n.flagClan, damage) {
		return fail()
	}
	s.ready = now.Add(time.Duration(500000/t.pSpeed) * time.Millisecond)
	_, v = f.Status(n.flagClan)
	return s.send(packet{14}.ints(n.id, 1, 9, v.HP))
}

// Seal of Ruler is bound to the exact siege phase at launch.
func (s *play) engrave(now time.Time) error {
	fail := func() error { return s.send(packet{37}) }
	f, n := s.battlefield, s.visible[s.target]
	valid := func() bool {
		if f == nil || s.battlefield != f || n == nil || n != s.game.relic || s.visible[s.target] != n || !s.ownsCharacter() || s.mount != 0 || !s.actor.clan.leader || !f.castle.Attackers[s.actor.id] || !s.inSiege(f) || len(s.move.path) != 0 || s.sitting || s.seat != nil {
			return false
		}
		p := position(s.selected)
		return p.z >= n.z && p.z-n.z <= 45 && distance3(p, n.point) <= 85
	}
	if !valid() || len(s.pending) > 0 || s.mp < 50 || now.Before(s.ready) || now.Before(s.skillReuse[246]) {
		return fail()
	}
	c := &s.game.siege
	c.mu.Lock()
	start := c.start
	eligible := c.current == f
	c.mu.Unlock()
	if !eligible {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	s.mp -= 50
	s.ready = now.Add(180 * time.Second)
	s.startReuse(246, 1, now, 5000)
	s.pending = []impact{{at: s.ready, support: func(at time.Time) error {
		if !valid() || !at.Before(start.Add(2*time.Hour)) {
			return fail()
		}
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		e := s.transferGludio(ctx, f)
		if errors.Is(e, sql.ErrNoRows) || errors.Is(e, errRefused) {
			return fail()
		}
		if e != nil {
			return e
		}
		return s.send(packet{0x76}.ints(s.actor.id, 246, 1, 1, n.id), s.info())
	}}}
	p := position(s.selected)
	return s.send(packet{0x48}.ints(s.actor.id, n.id, 246, 1, 180000, 5000, p.x, p.y, p.z, 0, n.x, n.y, n.z), s.mana())
}
