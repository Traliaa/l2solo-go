package interlude

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// HuntCluster uses adjacent 1024-unit cells. Build only the current level
// band from live positions: CT0 spawns move and can be claimed or die
// between two field surveys. No ownership survives this decision.
type bartzFieldSpot struct {
	n       *npc
	at      point
	cost    float64
	current bool
}

type bartzFieldCell struct {
	free, busy []point
}

type bartzFieldGrid map[bartzFieldSector]*bartzFieldCell

func (grid bartzFieldGrid) add(at point, busy bool) {
	key := bartzSector(at)
	cell := grid[key]
	if cell == nil {
		cell = &bartzFieldCell{}
		grid[key] = cell
	}
	if busy {
		cell.busy = append(cell.busy, at)
	} else {
		cell.free = append(cell.free, at)
	}
}

func (grid bartzFieldGrid) supply(at point) int {
	key := bartzSector(at)
	weight, crowd := 0, 0
	for x := key.x - 1; x <= key.x+1; x++ {
		for y := key.y - 1; y <= key.y+1; y++ {
			c := grid[bartzFieldSector{x, y}]
			if c == nil {
				continue
			}
			for _, p := range c.free {
				if absDelta(p.z, at.z) > 190 {
					continue
				}
				d := distance2(at, p)
				if d <= 550 {
					weight += 2
				} else if d <= 1000 {
					weight++
				}
			}
			for _, p := range c.busy {
				if absDelta(p.z, at.z) <= 190 && distance2(at, p) <= 1000 {
					crowd++
				}
			}
		}
	}
	return max(0, weight-min(16, 2*crowd))
}

func (g *Game) bartzDamageAt(at point) bool {
	a := g.damageArea
	return a != nil && at.z >= a.Min && at.z <= a.Max && a.contains(at.x, at.y)
}

// FarmChoice values XP per HP and relevant defence. Limit the reward in
// walking units so that one unusually lucrative spawn cannot dominate.
func bartzFieldReward(n *npc, magic bool) float64 {
	def := n.data.Stats.Defence.Physical
	if magic {
		def = n.data.Stats.Defence.Magic
	}
	hp := max(1, float64(n.maxHP))
	return min(1800, 400*math.Log1p(100*float64(n.data.Reward.XP)/(hp*max(1, def))))
}

// HuntBand uses highest-3 as its floor. CT0 priorityWithin only permits
// voluntary pulls up to lowest+1. Leave a non-overlapping band, or no
// accessible destination, to the ordinary CT0 field search.
func (t *huntingParty) chooseBartzField(now time.Time, low, high int32, known, blocked bool) bool {
	lead := t.members[0]
	g := lead.game
	from := position(lead.selected)
	grid := bartzFieldGrid{}
	var spots []bartzFieldSpot
	magic := bartzMage(classFamily(lead.selected.ClassID))
	for l := max(1, high-3); l <= low+1; l++ {
		for _, n := range t.campus.grounds[l] {
			if n == nil || n.data == nil || !huntSpawn(n) || n.data.Level != l || t.response.avoid(n, now) {
				continue
			}
			// A CT0 respawn can restore the original spawn position. Read
			// coordinates only after applying a due respawn under the lock.
			n.mu.Lock()
			if n.hp == 0 && !n.revive.IsZero() && !now.Before(n.revive) {
				n.healthLocked(now, 0)
			}
			at := n.location()
			alive := n.hp > 0 && !n.stone(now)
			busy := alive && (t.claims[n] != nil && t.claims[n] != t || t.threatRank(n.enemy()) == 0)
			n.mu.Unlock()
			if !alive {
				continue
			}
			d := distance3(from, at)
			if d > 40000 || absDelta(from.z, at.z) > 3800 || low < 20 && d > 20000 && distance3(t.origin, at) > 20000 {
				continue
			}
			if g.bartzDamageAt(at) || t.bartzFailedField(at, now) || now.Before(t.survey.until) && distance3(at, t.survey.avoid) < 900 && absDelta(at.z, t.survey.avoid.z) <= 64 {
				continue
			}
			current := distance3(t.home, at) <= 850 && absDelta(t.home.z, at.z) <= 64
			if current && blocked {
				continue
			}
			surface, ok := g.geo.entrySurface(at)
			if !ok || absDelta(at.z, surface.z) > 64 {
				continue
			}
			grid.add(at, busy)
			if busy {
				continue
			}
			cost := d + float64(absDelta(l, low))*1300 - bartzFieldReward(n, magic)
			if n.data.AI.Aggressive {
				cost += 800
			}
			if known && current {
				cost -= 700
			}
			spots = append(spots, bartzFieldSpot{n, at, cost, current})
		}
	}
	need := max(5, 2*len(t.members)+2)
	for i := range spots {
		s := &spots[i]
		weight := grid.supply(s.at)
		s.cost += float64(650*max(0, need-weight) - 150*min(need+10, weight))
	}
	spot, ok := t.bartzReachableField(spots, now)
	if !ok {
		return false
	}
	// Keep a working camp anchored rather than shifting it by a few
	// steps every evaluation.
	if !known || !spot.current || g.bartzDamageAt(t.home) || t.bartzFailedField(t.home, now) || !g.geo.canMoveToTarget(t.home, spot.at, geoPolicy{}) || !t.bartzFieldRoute(t.home, now) {
		t.home = spot.at
	}
	t.fieldFound = true
	return true
}

// Bound expensive gate/path checks per survey. Sort before applying the
// budget, as the initial spawn index may come from unordered map iteration.
func (t *huntingParty) bartzReachableField(spots []bartzFieldSpot, now time.Time) (bartzFieldSpot, bool) {
	slices.SortFunc(spots, func(a, b bartzFieldSpot) int {
		if d := cmp.Compare(a.cost, b.cost); d != 0 {
			return d
		}
		return cmp.Compare(a.n.id, b.n.id)
	})
	for _, spot := range spots[:min(8, len(spots))] {
		if t.bartzFieldRoute(spot.at, now) {
			return spot, true
		}
	}
	return bartzFieldSpot{}, false
}

// Use the same gate menu, budget and layers as the subsequent world walk.
// Only accept a direct trace or a verified local staircase/detour. No
// teleports, gate payments or movement are issued while ranking fields.
func (t *huntingParty) bartzFieldRoute(to point, now time.Time) bool {
	lead := t.members[0]
	g := lead.game
	from := position(lead.selected)
	if surface, ok := g.geo.entrySurface(to); !ok || absDelta(surface.z, to.z) > 64 {
		return false
	}
	walk := func(a, b point) bool {
		if g.geo.canMoveToTarget(a, b, geoPolicy{}) {
			return true
		}
		if distance2(a, b) > 2400 {
			return false
		}
		path := g.geo.huntPath(a, b)
		return g.geo.validHuntRoute(a, b, path, 64)
	}
	if gate, index := t.campus.gate(lead, to, now); gate != nil {
		d := g.gates[gate.data.ID][index]
		dest := point{d.X, d.Y, d.Z}
		return !g.bartzDamageAt(dest) && walk(from, gate.location()) && walk(dest, to)
	}
	return walk(from, to)
}
