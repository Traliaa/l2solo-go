//go:build localdev && botworldtest

package interlude

import (
	"encoding/json"
	"errors"
	"time"
)

// A checkpoint belongs to a single isolated hunt. IDs refer to fresh
// sessions and freshly loaded spawn templates, never to Go pointers.
type huntCheckpoint struct {
	Version       int
	Expired, Uses int64
	At            time.Time
	First         int

	Players  []huntPlayer
	Monsters []huntMonster
	Parties  []huntParty
	Drops    map[string]visibleDrop
}

type huntPlayer struct {
	Path, Remaining                           [][3]int32
	Started                                   time.Time
	Fraction                                  float64
	Closing                                   int32
	Picking                                   string
	ID, Class, X, Y, Z, Heading, Target, Auto int32
	XP                                        int64
	SP, Coins, Potions, MP                    int32
	HP, MPPart                                float64
	Sitting                                   bool
	Regen, Ready, Reuse, AutoNext             time.Time
	Skills                                    map[int32]time.Time
	Potion                                    potionEffect
	Next, Until, Drink                        time.Time
}

type huntMonster struct {
	ID, HP, MaxHP, X, Y, Z, Victim, Amount int32
	Revive, Regen, Ready, Hit              time.Time
	Fraction                               float64
	Damage, Hate                           map[int32]int64
}

type huntParty struct {
	Escape          *[3]int32
	Danger          [3]int32
	CheckRoute      time.Time
	LastRescuer     int32
	Anchor          int64
	Focus, Camp     int32
	Resting         bool
	Recover, Search time.Time
	Assembling      map[int64]bool
}

func packRoute(points []point) [][3]int32 {
	r := make([][3]int32, len(points))
	for i, v := range points {
		r[i] = [3]int32{v.x, v.y, v.z}
	}
	return r
}
func unpackRoute(route [][3]int32) []point {
	r := make([]point, len(route))
	for i, v := range route {
		r[i] = point{v[0], v[1], v[2]}
	}
	return r
}

func spawnID(n *npc) int32 {
	if n != nil {
		return n.id
	}
	return 0
}
func threatIDs(values map[*participant]int64) map[int32]int64 {
	result := make(map[int32]int64, len(values))
	for a, v := range values {
		result[a.id] = v
	}
	return result
}

var errCheckpoint = errors.New("stale or invalid local hunt checkpoint")

// Called between pulses, with no pending transaction. Outstanding player
// casts are interrupted rather than replaying a closure from a dead session.
func (w *localWorld) captureHunt(now time.Time) ([]byte, error) {
	ground := &w.game.ground
	ground.Lock()
	defer ground.Unlock()
	c := huntCheckpoint{Version: 1, Expired: w.expiredAdena, Uses: w.potionUses, At: now, First: w.first, Drops: make(map[string]visibleDrop)}
	for _, s := range w.owned {
		if !s.inside || s.selected == nil || s.actor == nil || s.writes != nil {
			return nil, errCheckpoint
		}
		a := s.selected
		xp, sp := a.Xp, a.Sp
		if v := s.actor.progress.Load(); v != nil && (v.Xp > xp || v.Sp > sp) {
			xp, sp = v.Xp, v.Sp
		}
		var picking string
		if d := ground.items[s.picking]; d != nil {
			picking = d.token
		}
		c.Players = append(c.Players, huntPlayer{
			Path: packRoute(s.move.path), Remaining: packRoute(s.move.remaining), Started: s.move.start, Fraction: s.move.fraction, Closing: spawnID(s.closingOn), Picking: picking,
			ID: a.ObjectID, Class: a.ClassID, X: a.PosX, Y: a.PosY, Z: a.PosZ, Heading: a.Heading,
			Target: s.target, Auto: spawnID(s.auto), XP: xp, SP: sp, Coins: s.count(57), Potions: s.count(1060), MP: s.mp, HP: s.health, MPPart: s.mpPart, Sitting: s.sitting, Regen: s.regen,
			Ready: s.ready, Reuse: s.reuse, AutoNext: s.autoNext, Skills: s.skillReuse, Potion: s.potion, Next: s.potion.next, Until: s.potion.until, Drink: s.potion.ready,
		})
	}
	for _, n := range w.game.mobiles {
		if n.resolving {
			return nil, errCheckpoint
		}
		at := n.location()
		m := huntMonster{ID: n.id, HP: n.hp, MaxHP: n.maxHP, X: at.x, Y: at.y, Z: at.z, Amount: n.amount, Revive: n.revive, Regen: n.regen, Ready: n.ready, Hit: n.hit, Fraction: n.fraction, Damage: threatIDs(n.damage), Hate: threatIDs(n.hate)}
		if n.victim != nil {
			m.Victim = n.victim.id
		}
		c.Monsters = append(c.Monsters, m)
	}
	for i := range w.parties {
		p := &w.parties[i]
		var escape *[3]int32
		if v := p.escape; v != nil {
			escape = &[3]int32{v.x, v.y, v.z}
		}
		c.Parties = append(c.Parties, huntParty{
			Escape: escape, Danger: [3]int32{p.danger.x, p.danger.y, p.danger.z}, CheckRoute: p.checkRoute, LastRescuer: p.lastRescuer,
			Anchor: p.anchor, Focus: spawnID(p.focus), Camp: spawnID(p.camp), Resting: p.resting, Recover: p.recoverUntil, Search: p.searchAfter, Assembling: p.assembling})
	}
	for _, d := range ground.items {
		if d.claimed || !d.saved || d.token == "" || d.item != 57 {
			return nil, errCheckpoint
		}
		c.Drops[d.token] = d.snapshot()
	}
	return json.Marshal(c)
}

// Check all identities, balances and references before changing any actor.
// Inventory and progress remain authoritative in PostgreSQL.
func (w *localWorld) restoreHunt(data []byte) (time.Time, error) {
	var c huntCheckpoint
	if err := json.Unmarshal(data, &c); err != nil {
		return time.Time{}, err
	}
	if c.Version != 1 || c.At.IsZero() || len(c.Players) != len(w.owned) || len(c.Monsters) != len(w.game.mobiles) || len(c.Parties) != len(w.parties) || c.First < 0 || c.First >= len(c.Parties) {
		return time.Time{}, errCheckpoint
	}
	mobs := make(map[int32]*npc, len(c.Monsters))
	for i, m := range c.Monsters {
		n := w.game.mobiles[i]
		if n.id != m.ID || n.maxHP != m.MaxHP || m.HP < 0 || m.HP > m.MaxHP || m.Victim != 0 && w.owners[m.Victim] == nil {
			return time.Time{}, errCheckpoint
		}
		for _, entries := range []map[int32]int64{m.Damage, m.Hate} {
			for id := range entries {
				if w.owners[id] == nil {
					return time.Time{}, errCheckpoint
				}
			}
		}
		mobs[n.id] = n
	}
	for i, v := range c.Players {
		s := w.owned[i]
		a := s.selected
		if a == nil || s.actor == nil || v.HP < 0 || v.MP < 0 || a.ObjectID != v.ID || a.ClassID != v.Class || a.Xp != v.XP || a.Sp != v.SP || s.count(57) != v.Coins || s.count(1060) != v.Potions || v.Closing != 0 && mobs[v.Closing] == nil || v.Auto != 0 && mobs[v.Auto] == nil {
			return time.Time{}, errCheckpoint
		}
	}
	for i, p := range c.Parties {
		if p.Anchor != 0 && w.parties[i].members[p.Anchor] == nil || p.Focus != 0 && mobs[p.Focus] == nil || p.Camp != 0 && mobs[p.Camp] == nil {
			return time.Time{}, errCheckpoint
		}
		for id := range p.Assembling {
			if w.parties[i].members[id] == nil {
				return time.Time{}, errCheckpoint
			}
		}
	}
	// The durable loot journal owns piles. Only reconcile its stable tokens
	// with new process-local IDs, never re-create an item from a snapshot.
	ids := make(map[string]int32, len(c.Drops))
	if len(w.game.ground.items) != len(c.Drops) {
		return time.Time{}, errCheckpoint
	}
	for id, d := range w.game.ground.items {
		v, ok := c.Drops[d.token]
		if !ok || !d.saved || d.claimed || v.Owner != d.owner || v.Count != d.count || v.Item != d.item || v.X != d.x || v.Y != d.y || v.Z != d.z || !v.At.Equal(d.at) || !v.Expires.Equal(d.at.Add(d.duration)) {
			return time.Time{}, errCheckpoint
		}
		if _, duplicate := ids[d.token]; duplicate {
			return time.Time{}, errCheckpoint
		}
		ids[d.token] = id
	}
	for _, v := range c.Players {
		if _, ok := ids[v.Picking]; v.Picking != "" && !ok {
			return time.Time{}, errCheckpoint
		}
	}
	for i, v := range c.Players {
		s := w.owned[i]
		a := s.selected
		a.PosX, a.PosY, a.PosZ, a.Heading = v.X, v.Y, v.Z, v.Heading
		s.move = motion{dirty: true, path: unpackRoute(v.Path), remaining: unpackRoute(v.Remaining), fraction: v.Fraction, start: v.Started}
		s.closingOn, s.picking = mobs[v.Closing], ids[v.Picking]
		if v.HP > 0 {
			s.actor.here.Store(&presence{position(a), s.base().level})
		} else {
			s.actor.here.Store(nil)
		}
		s.health, s.mp, s.mpPart, s.sitting = v.HP, v.MP, v.MPPart, v.Sitting
		s.regen, s.ready, s.reuse, s.autoNext = v.Regen, v.Ready, v.Reuse, v.AutoNext
		s.target, s.auto, s.skillReuse = v.Target, mobs[v.Auto], v.Skills
		s.potion = v.Potion
		s.potion.next, s.potion.until, s.potion.ready = v.Next, v.Until, v.Drink
	}
	links := func(v map[int32]int64) map[*participant]int64 {
		a := make(map[*participant]int64, len(v))
		for id, n := range v {
			a[w.owners[id].actor] = n
		}
		return a
	}
	for i, m := range c.Monsters {
		n := w.game.mobiles[i]
		at := point{m.X, m.Y, m.Z}
		if at != n.point {
			n.moved.Store(&at)
		}
		n.hp, n.revive, n.regen, n.ready, n.hit, n.fraction, n.amount = m.HP, m.Revive, m.Regen, m.Ready, m.Hit, m.Fraction, m.Amount
		n.hate, n.damage = links(m.Hate), links(m.Damage)
		if m.Victim != 0 {
			n.victim = w.owners[m.Victim].actor
		}
	}
	for i, v := range c.Parties {
		p := &w.parties[i]
		p.escape = nil
		if at := v.Escape; at != nil {
			p.escape = &point{at[0], at[1], at[2]}
		}
		p.danger = point{v.Danger[0], v.Danger[1], v.Danger[2]}
		p.checkRoute, p.lastRescuer = v.CheckRoute, v.LastRescuer
		p.anchor = v.Anchor
		p.focus, p.camp, p.resting, p.recoverUntil, p.searchAfter, p.assembling = mobs[v.Focus], mobs[v.Camp], v.Resting, v.Recover, v.Search, v.Assembling
	}
	w.first = c.First
	w.expiredAdena, w.potionUses = c.Expired, c.Uses
	return c.At, nil
}
