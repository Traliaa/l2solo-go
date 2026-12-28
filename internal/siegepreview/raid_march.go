package siegepreview

import (
	"cmp"
	"math"
	"slices"
)

// PartySupportMovement uses a 450 unit leash and 64 units of tolerance.
// Limit expensive independent walks, not followers or ongoing movement.
const (
	partyRadius     = 450
	routeTolerance  = 64
	walkSearchLimit = 4
)

type NavigationStats struct {
	Budget, CombatSearches, CombatDeferred                 int
	Searches, Shared, Deferred, Failed, Moving, Regrouping int
	ForgeSearches                                          int
}

type marchKey struct {
	goal   Point
	radius float64
	x, y   int
}
type marchRoute struct {
	start Point
	steps []Point
}
type marchPlanner struct {
	exact     map[questLeg][]Point
	corridors map[marchKey][]marchRoute
	waiting   map[*QuestPath]questLeg
	stats     NavigationStats
}

func corridorKey(key questLeg) marchKey {
	return marchKey{key.To, key.Radius, int(math.Floor(key.From.X / partyRadius)), int(math.Floor(key.From.Y / partyRadius))}
}
func (m *marchPlanner) remember(key questLeg, steps []Point) {
	if m.exact == nil {
		m.exact = map[questLeg][]Point{}
	}
	if m.corridors == nil {
		m.corridors = map[marchKey][]marchRoute{}
	}
	if _, ok := m.exact[key]; ok {
		return
	}
	m.exact[key] = steps
	if len(steps) == 0 {
		return
	}
	k := corridorKey(key)
	// Bound candidate scanning in crowded spawn areas.
	if len(m.corridors[k]) < 8 {
		m.corridors[k] = append(m.corridors[k], marchRoute{key.From, steps})
	}
}

// Only splice onto a visible, walkable prefix on the same layer. Never
// reverse a path or share a negative result with another starting point.
func (e *encounter) joinMarch(key questLeg) ([]Point, bool) {
	waiting := false
	center := corridorKey(key)
	for _, delta := range [...][2]int{{0, 0}, {1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
		k := center
		k.x += delta[0]
		k.y += delta[1]
		for _, candidate := range e.march.corridors[k] {
			if math.Abs(candidate.start.Z-key.From.Z) > routeTolerance || planar(candidate.start, key.From) > partyRadius {
				continue
			}
			if candidate.steps == nil {
				if !waiting && (candidate.start == key.From || e.geo.Straight(key.From, candidate.start)) {
					waiting = true
				}
				continue
			}
			for i := min(5, len(candidate.steps)-1); i >= 0; i-- {
				turn := candidate.steps[i]
				if math.Abs(turn.Z-key.From.Z) > routeTolerance || planar(key.From, turn) > partyRadius || !e.geo.Straight(key.From, turn) {
					continue
				}
				return candidate.steps[i:], false
			}
			// A turn may lie beyond the leash even though the departure is reachable.
			if _, async := e.geo.(asyncNavigator); async && candidate.start != key.From && e.geo.Straight(key.From, candidate.start) {
				return append([]Point{candidate.start}, candidate.steps...), false
			}
		}
	}
	return nil, waiting
}

func (e *encounter) marchBudget() int {
	if e.march.stats.Budget == 0 {
		e.march.stats.Budget = walkSearchLimit
		if nav, ok := e.geo.(interface{ MarchBudget() int }); ok {
			e.march.stats.Budget = nav.MarchBudget()
		}
	}
	return e.march.stats.Budget
}
func (e *encounter) planMarch(nav QuestNavigator, key questLeg, p *QuestPath) bool {
	m := &e.march
	if last, found := m.waiting[p]; found && last == key {
		return false
	}
	deferPath := func() bool {
		if p.WaitSince == 0 {
			p.WaitSince = e.at
		}
		if m.waiting == nil {
			m.waiting = map[*QuestPath]questLeg{}
		}
		m.waiting[p] = key
		m.stats.Deferred++
		return false
	}
	p.Leading = false
	steps, ok := m.exact[key]
	if !ok && len(m.corridors) > 0 {
		var waiting bool
		steps, waiting = e.joinMarch(key)
		if waiting {
			return deferPath()
		}
		ok = len(steps) > 0
	}
	if ok {
		m.stats.Shared++
	} else {
		if m.stats.Searches >= e.marchBudget() {
			return deferPath()
		}
		if async, yes := nav.(asyncNavigator); yes {
			var state RouteState
			priority := MarchRoute
			if p.Town {
				priority = TownRoute
			}
			steps, state = async.PollRoute(key.From, key.To, key.Radius, priority)
			switch state {
			case RouteSubmitted, RoutePending:
				p.Leading = true
				if state == RouteSubmitted {
					m.stats.Searches++
				}
				if m.corridors == nil {
					m.corridors = map[marchKey][]marchRoute{}
				}
				k := corridorKey(key)
				if len(m.corridors[k]) < 8 {
					m.corridors[k] = append(m.corridors[k], marchRoute{start: key.From})
				}
				return deferPath()
			case RouteBusy:
				return deferPath()
			case RouteReady, RouteClosed:
			}
		} else {
			m.stats.Searches++
			steps = nav.QuestRoute(key.From, key.To, key.Radius)
		}
	}
	m.remember(key, steps)
	p.WaitSince = 0
	if len(steps) == 0 {
		m.stats.Failed++
		p.Retry = e.at + 5000
		return false
	}
	p.Steps = steps
	return true
}

func (p *QuestPath) leg(from Point) questLeg {
	if len(p.Via) > 0 {
		return questLeg{from, p.Via[0], 96}
	}
	return questLeg{from, p.Goal, p.Radius}
}

// Rebuild the transient index from snapshots. Old requests are served
// before new ones, independent of squad iteration order.
func (e *encounter) prepareMarch() {
	nav, ok := e.geo.(QuestNavigator)
	if !ok {
		return
	}
	var pending []*combatant
	for _, c := range e.all {
		if c.Bag == nil || c.Bag.Route == nil || !c.present() || c.Actor.Busy || c.disabled() || e.used[c.id] || c.id > 0 && c.raid == nil {
			continue
		}
		p := c.Bag.Route
		if len(p.Steps) > 0 {
			e.march.remember(p.leg(c.Actor.Position), p.Steps)
		} else if p.WaitSince > 0 && p.Retry <= e.at {
			pending = append(pending, c)
		}
	}
	slices.SortFunc(pending, func(a, b *combatant) int {
		x, y := a.Bag.Route, b.Bag.Route
		if x.WaitSince == y.WaitSince && x.Leading != y.Leading {
			if x.Leading {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(x.WaitSince, y.WaitSince), cmp.Compare(a.id, b.id))
	})
	for _, c := range pending {
		if e.march.stats.Searches >= e.marchBudget() {
			break
		}
		p := c.Bag.Route
		e.planMarch(nav, p.leg(c.Actor.Position), p)
	}
}

// Keep an assembled party together during a march. A dispersed party
// travelling from different towns must first reach the same local leg.
func (e *encounter) marchSpeed(c *combatant, p *QuestPath, speed float64) float64 {
	if c.raid == nil || c.id <= 0 || c.access != nil || c.raid.Stage == "fight" {
		return speed
	}
	start := c.raidGroup * raidPartySize
	if start >= len(c.raid.Members) {
		return speed
	}
	origin := c.Actor.Position
	for _, id := range c.raid.Members[start:min(start+raidPartySize, len(c.raid.Members))] {
		other := e.byID[id]
		if other == nil || other == c || !other.present() || other.raid != c.raid || other.Bag == nil || other.Bag.Route == nil {
			continue
		}
		path := other.Bag.Route
		if path.Goal != p.Goal || path.Retry > e.at || other.disabled() || other.Actor.Busy {
			continue
		}
		pos := other.Actor.Position
		gap := distance(origin, pos)
		if gap > 2*partyRadius || math.Abs(origin.Z-pos.Z) > routeTolerance {
			continue
		}
		_, pace := other.rideStats(other.member.Level)
		pace *= other.factor("slow")
		if pace <= 0 || path.WaitSince > 0 || len(path.Steps) == 0 || path.leg(pos).To != p.leg(origin).To {
			continue
		}
		// Remaining turns, rather than distance to the final NPC, distinguish
		// the front from the rear when the path doubles back on itself.
		if len(path.Steps) < len(p.Steps) || len(path.Steps) == len(p.Steps) && distance(pos, path.Steps[0]) <= distance(origin, p.Steps[0]) {
			continue
		}
		if gap <= partyRadius+routeTolerance && pace >= speed {
			continue
		}
		if !e.geo.Straight(origin, pos) {
			continue
		}
		if gap > partyRadius+routeTolerance {
			e.march.stats.Regrouping++
			return 0
		}
		speed = min(speed, pace)
	}
	return speed
}
