//go:build localdev && botworldtest

package interlude

import (
	"runtime"
	"sync"
)

type exitPlan struct {
	leader *play
	threat *npc
	dest   point
	paths  [3][]point
}

// The world owner pauses between the sight snapshot and decisions. Read
// only immutable terrain here, never a live tile loader. Each worker writes
// separate result slots. Packet processing stays on the owner goroutine.
func (w *localWorld) prepareExits(requests []relief) {
	workers := min(4, runtime.GOMAXPROCS(0))
	if len(requests) < 32 || workers < 2 || w.game.geo == nil || w.game.geo.lookup != nil {
		return
	}
	plans := make([]exitPlan, len(requests))
	var wg sync.WaitGroup
	for k := range workers {
		wg.Go(func() {
			for i := k; i < len(requests); i += workers {
				r := requests[i]
				p := r.party
				var leader *play
				for _, b := range p.roster {
					if s := p.members[b.ID]; s != nil && s.inside && s.health > 0 {
						leader = s
						break
					}
				}
				if leader == nil {
					continue
				}
				dest, ok := p.safeExit(leader, r.enemy, w.sight.targets[leader.cell])
				if !ok {
					continue
				}
				plan := &plans[i]
				plan.leader, plan.threat, plan.dest = leader, r.enemy, dest
				// Bound speculative storage to three short segments per party.
				for j, b := range p.roster {
					if j >= len(plan.paths) {
						break
					}
					s := p.members[b.ID]
					if s == nil || !s.inside || s.health <= 0 {
						continue
					}
					at := position(s.selected)
					if distance3(at, dest) > 1500 {
						continue
					}
					if j > 0 {
						prev := plan.paths[j-1]
						if len(prev) > 0 && prev[0] == at {
							plan.paths[j] = prev
							continue
						}
					}
					plan.paths[j] = w.game.geo.segment(at, dest)
				}
			}
		})
	}
	wg.Wait()
	w.exits = make(map[*botParty]*exitPlan, len(plans))
	for i := range plans {
		if plans[i].leader != nil {
			w.exits[requests[i].party] = &plans[i]
		}
	}
}
