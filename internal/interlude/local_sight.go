//go:build localdev && botworldtest

package interlude

import "time"

// Local bot sinks have no client HP or movement packets to deliver. Publish
// immutable visibility maps per occupied cell, while keeping target state,
// delayed hits and NPC reactions private to the appropriate actor.
type localSight struct {
	mobile    cells
	temporary map[*npc]bool
	positions map[*npc]point
	views     map[point]*localView
	targets   huntCells
	seen      map[*npc]*play
	reactions map[*participant][]*npc
	states    map[*npc]huntTarget
}

type localView struct {
	visible     map[int32]*npc
	observed    map[int32]point
	observer    *play
	spiritCount int
}

func (x *localSight) begin(g *Game) {
	if x.views == nil {
		x.views = make(map[point]*localView)
		x.targets = make(huntCells)
		x.positions = make(map[*npc]point)
		x.seen = make(map[*npc]*play)
		x.states = make(map[*npc]huntTarget)
		x.reactions = make(map[*participant][]*npc)
	}
	clear(x.seen)
	clear(x.states)
	clear(x.reactions)
	for _, v := range x.views {
		v.observer = nil
	}
	mobiles := g.mobiles
	var ghosts []*npc
	if g.duty != nil {
		ghosts = g.spirits.snapshot(time.Now())
		mobiles = append(mobiles[:len(mobiles):len(mobiles)], ghosts...)
	}
	dirty := x.mobile == nil || len(x.positions) != len(mobiles)
	for _, n := range mobiles {
		if at, ok := x.positions[n]; !ok || at != n.location() {
			dirty = true
			break
		}
	}
	if dirty {
		clear(x.positions)
		x.mobile = make(cells)
		x.temporary = make(map[*npc]bool, len(ghosts))
		for _, n := range ghosts {
			x.temporary[n] = true
		}
		for _, n := range mobiles {
			at := n.location()
			x.positions[n] = at
			k := cellID(at)
			x.mobile[k] = append(x.mobile[k], n)
		}
		clear(x.views)
	}
}

func (x *localSight) attach(s *play) {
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
			if x.temporary[n] {
				v.spiritCount++
			}
		})
		x.views[k] = v
	}
	if v.observer == nil {
		v.observer = s
		for id := range v.observed {
			if n := v.visible[id]; n.monster() {
				x.seen[n] = s
			}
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
	for n, s := range x.seen {
		if n.health(now, 0) == 0 {
			continue
		}
		n.mu.Lock()
		hadHate := len(n.hate) > 0
		if hadHate {
			n.enemy()
		}
		home := len(n.hate) == 0 && (hadHate || n.homePath != nil)
		if home && !n.resolving {
			s.walkHome(n, now)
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
	for n := range x.seen {
		if n.health(now, 0) > 0 {
			x.states[n] = huntTarget{n, n.location(), botEnemy(n)}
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
		for id := range v.observed {
			if st, ok := x.states[v.visible[id]]; ok {
				candidates = append(candidates, st)
			}
		}
		x.targets[k] = candidates
	}
}
