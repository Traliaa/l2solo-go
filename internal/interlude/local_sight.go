//go:build localdev && botworldtest

package interlude

import "time"

// Local bot sinks have no client HP or movement packets to deliver. Publish
// shared visibility maps per occupied cell, while keeping target state,
// delayed hits and NPC reactions private to the appropriate actor.
type localSight struct {
	settling   map[*npc]bool
	mobile     cells
	slots      map[*npc]int
	present    map[*npc]bool
	actors     map[point][]*play
	pursuing   map[*npc]*play
	aggressive int
	temporary  map[*npc]bool
	positions  map[*npc]point
	views      map[point]*localView
	targets    huntCells
	contacts   map[*npc]*localContact
	seen       []*localContact
	reactions  map[*participant][]*npc
	states     map[*npc]huntTarget
	threats    map[*participant][]*npc
}

// Each mobile has one contact shared by all neighboring cell views.
// The observer and combat state are valid for one pulse only.
type localContact struct {
	n        *npc
	observer *play
	state    huntTarget
}

type localView struct {
	// Membership changes invalidate the view in changed(). Only cache
	// identities here. Health, position and hate are read each pulse.
	monsters    []*localContact
	visible     map[int32]*npc
	observed    map[int32]point
	observer    *play
	spiritCount int
}

func (x *localSight) begin(g *Game) {
	if x.views == nil {
		x.views = make(map[point]*localView)
		x.mobile = make(cells)
		x.slots = make(map[*npc]int)
		x.present = make(map[*npc]bool)
		x.temporary = make(map[*npc]bool)
		x.actors = make(map[point][]*play)
		x.pursuing = make(map[*npc]*play)
		x.targets = make(huntCells)
		x.positions = make(map[*npc]point)
		x.contacts = make(map[*npc]*localContact)
		x.states = make(map[*npc]huntTarget)
		x.threats = make(map[*participant][]*npc)
		x.reactions = make(map[*participant][]*npc)
	}
	for _, c := range x.seen {
		c.observer = nil
		c.state = huntTarget{}
	}
	clear(x.seen)
	x.seen = x.seen[:0]
	clear(x.states)
	clear(x.threats)
	clear(x.reactions)
	for _, v := range x.views {
		v.observer = nil
	}
	for k, list := range x.actors {
		if len(list) == 0 {
			delete(x.actors, k)
		} else {
			clear(list)
			x.actors[k] = list[:0]
		}
	}
	mobiles := g.mobiles
	var ghosts []*npc
	if g.careers != nil || g.duty != nil || g.report.ElvenMystics || g.report.OrcPaths {
		ghosts = g.temporaryNPCs(time.Now())
		mobiles = append(mobiles[:len(mobiles):len(mobiles)], ghosts...)
	}
	x.update(mobiles, len(g.mobiles))
}

func (x *localSight) attach(s *play) {
	if x.aggressive > 0 && s.health > 0 && s.actor != nil && s.actor.here.Load() != nil {
		tile := aggroTile(position(s.selected))
		x.actors[tile] = append(x.actors[tile], s)
	}
	x.bind(s)
}

func (x *localSight) bind(s *play) {
	k := cellID(position(s.selected))
	v := x.views[k]
	if v == nil {
		v = &localView{visible: make(map[int32]*npc), observed: make(map[int32]point)}
		s.game.npcs.near(k, func(n *npc) {
			if !n.monster() {
				v.visible[n.id] = n
			}
		})
		x.mobile.near(k, func(n *npc) {
			v.visible[n.id] = n
			v.observed[n.id] = x.positions[n]
			if n.monster() {
				v.monsters = append(v.monsters, x.contacts[n])
			}
			if x.temporary[n] {
				v.spiritCount++
			}
		})
		x.views[k] = v
	}
	if v.observer == nil {
		v.observer = s
		for _, c := range v.monsters {
			if c.observer == nil {
				x.seen = append(x.seen, c)
			}
			c.observer = s
		}
	}
	if s.visible[s.target] != nil && s.visible[s.target] != v.visible[s.target] {
		s.target = 0
		s.pending = nil
	}
	s.cell, s.visible, s.observed = k, v.visible, v.observed
	s.hp = nil
	s.spiritCount = v.spiritCount
}

// Dispatch only to possible recipients, including a previous victim of
// a launched attack after aggro changes. Home movement runs once per tick.
func (x *localSight) prepare(now time.Time) {
	for n, s := range x.pursuing {
		if c := x.contacts[n]; c != nil && c.observer == nil {
			c.observer = s
			x.seen = append(x.seen, c)
		}
	}
	for _, c := range x.seen {
		n, s := c.n, c.observer
		if n.health(now, 0) == 0 {
			delete(x.pursuing, n)
			continue
		}
		n.mu.Lock()
		hadHate := len(n.hate) > 0 || x.pursuing[n] != nil && n.homePath == nil
		if hadHate {
			n.enemy()
		}
		// Static melee spawns cannot pursue a retreat. Expire distant
		// contacts instead of keeping the survivors in combat forever.
		if hadHate && !n.resolving && !n.data.AI.Aggressive && n.data.Stats.Run.Speed == 0 {
			for a := range n.hate {
				if pos := a.here.Load(); pos != nil && distance3(pos.point, n.location()) > max(1000, float64(n.data.Stats.Attack.Reach)+100) {
					delete(n.hate, a)
					delete(n.damage, a)
				}
			}
		}
		if n.data.AI.Aggressive && !n.resolving && (hadHate || !now.Before(n.curses["TURN_PASSIVE"].until)) {
			x.aggro(n, s, hadHate)
		}
		home := len(n.hate) == 0 && (hadHate || n.homePath != nil)
		if home && !n.resolving {
			s.walkHome(n, now)
		}
		if n.data.AI.Aggressive {
			if len(n.hate) > 0 || n.homePath != nil {
				x.pursuing[n] = s
			} else {
				delete(x.pursuing, n)
			}
		}
		for a := range n.hate {
			x.reactions[a] = append(x.reactions[a], n)
		}
		if a := n.victim; a != nil {
			if _, ok := n.hate[a]; !ok {
				x.reactions[a] = append(x.reactions[a], n)
			}
		}
		n.mu.Unlock()
	}
}

func (x *localSight) respond(s *play, now time.Time) error {
	// A first hit can add this actor to hate during tickWithNPCs.
	current := s.visible[s.target]
	for _, n := range x.reactions[s.actor] {
		if s.visible[n.id] != n {
			continue
		}
		if current == n {
			current = nil
		}
		if err := s.respond(n, now); err != nil {
			return err
		}
	}
	if current != nil {
		return s.respond(current, now)
	}
	return nil
}

func (x *localSight) snapshot(now time.Time) {
	for _, c := range x.seen {
		n := c.n
		if !x.settling[n] && n.health(now, 0) > 0 {
			enemy := botEnemy(n)
			if enemy != nil {
				x.threats[enemy] = append(x.threats[enemy], n)
			}
			c.state = huntTarget{n, n.location(), enemy}
			x.states[n] = c.state
		}
	}
	for k := range x.targets {
		if x.views[k] == nil {
			delete(x.targets, k)
		}
	}
	for k, v := range x.views {
		if v.observer == nil {
			delete(x.views, k)
			delete(x.targets, k)
			continue
		}
		candidates := x.targets[k]
		clear(candidates)
		candidates = candidates[:0]
		for _, c := range v.monsters {
			if st := c.state; st.n != nil {
				candidates = append(candidates, st)
			}
		}
		x.targets[k] = candidates
	}
}
