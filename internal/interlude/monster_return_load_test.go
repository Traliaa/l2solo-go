package interlude

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
)

// All observers drive the same monsters through respond. Advance simulation
// time only after every observer finishes the tick. No sockets or real sleeps.
func TestMonsterReturnLoad(t *testing.T) {
	r := returnTerrain(t)
	for _, count := range []int{1, 8} {
		t.Run(fmt.Sprintf("observers%d", count), func(t *testing.T) {
			const group = 24
			const ticks = 200
			const measured = 100 // Exclude the idle tail after most NPCs arrive.
			const interval = 100 * time.Millisecond
			g := &Game{gamePack: gamePack{geo: r}}
			observers := make([]*play, count)
			for i := range observers {
				a := &participant{id: int32(i + 1)}
				a.here.Store(&presence{point: point{regionX + 424, regionY + 56, 0}})
				observers[i] = &play{game: g, life: life{actor: a, health: 100}}
			}
			lost := &participant{id: 100}
			var mobs [group]*npc
			var starts, ends [group]point
			var paths [group][]point
			for i := range mobs {
				home := point{regionX + 24, regionY + []int32{360, 120, 56}[i%3], 0}
				from := point{home.x + 400, home.y, 0}
				starts[i], ends[i] = from, home
				if i%3 == 2 {
					ends[i] = point{home.x + 100, home.y + 100, 0}
				}
				d := &npcData{Type: "Monster", Level: 1}
				d.Stats.Walk.Speed = 40
				n := &npc{point: home, data: d, hp: 50, maxHP: 50, id: int32(200 + i)}
				n.moved.Store(&from)
				n.hate = map[*participant]int64{lost: 5}
				n.damage = map[*participant]int64{lost: 4}
				mobs[i] = n
			}
			var samples []time.Duration
			var planning time.Duration
			now := time.Now()
			for tick := 0; tick <= ticks; tick++ {
				at := now.Add(time.Duration(tick) * interval)
				var wg sync.WaitGroup
				start := time.Now()
				for j, s := range observers {
					wg.Go(func() {
						// Different starting indices exercise concurrent searches and shared routes.
						for k := range group {
							n := mobs[(k+j*group/count)%group]
							if err := s.respond(n, at); err != nil {
								t.Error(err)
								return
							}
						}
					})
				}
				wg.Wait()
				elapsed := time.Since(start)
				if tick == 0 {
					planning = elapsed
				} else if tick <= measured {
					samples = append(samples, elapsed)
				}
				for i, n := range mobs {
					if tick == 0 {
						path := n.homePath
						if len(path) < 2 || path[0] != starts[i] || path[len(path)-1] != ends[i] || len(path) > ticks*4+1 {
							t.Fatalf("mob %d invalid route, length %d", i, len(path))
						}
						if (i%3 == 0 && len(path) != 401) || (i%3 == 1 && len(path) <= 401) {
							t.Fatalf("mob %d wrong route type, length %d", i, len(path))
						}
						paths[i] = slices.Clone(path)
					}
					// At 40 units/s each tick must consume four steps regardless of contention.
					index := min(tick*4, len(paths[i])-1)
					if n.location() != paths[i][index] || len(n.hate) != 0 || len(n.damage) != 0 {
						t.Fatalf("mob %d tick %d wrong progress", i, tick)
					}
					if index == len(paths[i])-1 && (n.homePath != nil || !n.step.IsZero() || n.travel != 0) {
						t.Fatalf("mob %d stuck returning", i)
					}
				}
			}
			slices.Sort(samples)
			t.Logf("observers=%d mobs=%d planning=%s following ticks=%d p50=%s p95=%s max=%s", count, group, planning, measured, samples[measured/2-1], samples[measured*95/100-1], samples[measured-1])
		})
	}
}
