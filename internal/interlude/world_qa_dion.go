package interlude

import (
	"slices"
	"time"
)

// From Ponti's exit the eastern crossing avoids the impassable bank.
// Direction matters. This is not a departure route from Dion.
var qaDionHome = [...]point{{17256, 114232, -3440}, {16808, 114232, -3440}, {16584, 114456, -3576}, {16584, 114904, -3576}, {17032, 115352, -3576}, {17928, 116696, -3632}, {19048, 118040, -3720}, {19944, 119384, -3736}, {20168, 119608, -3728}, {20392, 120280, -3632}, {21064, 121848, -3744}, {21736, 123416, -3656}, {22184, 124088, -3656}, {22632, 125880, -3672}, {22856, 126104, -3680}, {23304, 127896, -3584}, {24424, 129240, -3424}, {23528, 129464, -3152}, {22184, 130584, -2712}, {21064, 131704, -2704}, {19944, 132824, -2472}, {18824, 133944, -2496}, {17928, 135288, -3112}, {17480, 136632, -3264}, {17928, 138424, -3296}, {17928, 140216, -3360}, {17928, 142008, -3088}, {17704, 142904, -3032}, {17032, 143576, -3016}, {15688, 142904, -2696}}

func (g *region) qaRoadOpen(road []point) bool {
	for i := 1; i < len(road); i++ {
		if !g.qaWalkSegment(road[i-1], road[i]) {
			return false
		}
	}
	return len(road) > 1
}

// Rejoin the current leg on the same floor. The rounded line after a
// disconnect can touch an obstacle even on a previously valid leg.
func (g *region) qaMaterialTurn(at point, road []point) (point, bool) {
	i := g.qaRoadIndex(at, road)
	if i < 1 {
		if distance3(at, road[0]) > 170 {
			return point{}, false
		}
		i = 0
	}
	if i >= len(road) {
		return point{}, false
	}
	to := road[i]
	if g.qaWalkSegment(at, to) {
		return to, true
	}
	for _, d := range []int32{16, -16, 32, -32} {
		for _, v := range []point{{d, 0, 0}, {0, d, 0}} {
			p := point{(at.x+to.x)/2 + v.x, (at.y+to.y)/2 + v.y, (at.z + to.z) / 2}
			h, ok := g.entrySurface(p)
			if !ok {
				continue
			}
			p.z = h.z
			if distance3(p, to)+8 < distance3(at, to) && g.qaRoadIndex(p, road) == i && g.qaWalkSegment(at, p) && g.qaWalkSegment(p, to) {
				return p, true
			}
		}
	}
	return point{}, false
}

// Match one actual NORMAL row, including its original fee. The handler
// still checks the displayed command and bills at execution time.
func (s *play) qaMaterialGate(id int32, at point, fee, reserve int32, now time.Time) int {
	level := s.base().level
	for i, d := range s.game.gates[id] {
		if (point{d.X, d.Y, d.Z}) != at || d.Fee != fee || !d.allowed(level) {
			continue
		}
		cost := d.normalCost(level, s.activeSlot > 0, now)
		if reserve < 0 || cost > s.qaBookBudget(now, reserve) || s.count(57) < reserve {
			return -1
		}
		if _, ok := s.game.geo.entrySurface(at); ok {
			return i
		}
	}
	return -1
}

func (s *play) qaMaterialMove(to point, now time.Time) (bool, error) {
	from := position(s.selected)
	if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
		return true, err
	}
	if len(s.move.path) == 0 {
		s.qaTravel.crumaRetry = now.Add(10 * time.Second)
		return false, nil
	}
	s.qaTravel.crumaMoving = true
	return true, nil
}

func (s *play) qaMaterialVisit(n *npc, index int, now time.Time) (bool, error) {
	from, at := position(s.selected), n.location()
	if index < 0 || n.data.Type != "Teleporter" || now.Before(s.qaTravel.gateRetry[n]) {
		return false, nil
	}
	if distance3(from, at) > 220 || !s.game.geo.canSeeTarget(from, at) {
		if near, ok := s.game.geo.qaTalkPoint(from, at); ok && s.game.geo.qaWalkSegment(from, near) {
			return s.qaMaterialMove(near, now)
		}
		return false, nil
	}
	if s.visible[n.id] != n {
		return false, nil
	}
	// The UI and the paid command are separate. A higher fare invalidates
	// this optional trip's reserve calculation. Replan on the next attempt.
	d := s.game.gates[n.data.ID][index]
	quote := d.normalCost(s.base().level, s.activeSlot > 0, now)
	s.qaTravel.materialQuote = &quote
	defer func() { s.qaTravel.materialQuote = nil }()
	err := s.visitGate(n, index, now)
	if position(s.selected) == from {
		s.qaTravel.crumaRetry = now.Add(10 * time.Second)
	}
	return true, err
}

func (t *huntingParty) qaDionPulse(s *play, now time.Time) (bool, error) {
	from, g, q := position(s.selected), s.game.geo, &s.qaTravel
	road := qaDionHome[:]
	if distance3(from, road[len(road)-1]) <= 180 && q.dionReturn {
		q.dionReturn = false
		q.crumaNext = now.Add(qaInterval)
		t.fieldLevel = 0
		return false, nil
	}
	// Even a failed hunt can be interrupted on the way back. Resume only
	// from a verified segment, never from a nearby parallel field.
	leg := g.qaRoadIndex(from, road)
	returning := leg > 0 && leg < len(road) && distance3(from, road[len(road)-1]) > 180 && s.qaShotScroll() == 1805
	if q.dionReturn || returning || s.count(1805) > 0 || slices.Contains(s.botBook, int32(21)) {
		if to, ok := g.qaMaterialTurn(from, road); ok {
			q.dionReturn = true
			return s.qaMaterialMove(to, now)
		}
		return false, nil
	}
	if now.Before(q.crumaNext) || s.qaHunting(now) || distance3(from, road[len(road)-1]) > 1200 || t.qaExcuro(s, now) == nil {
		return false, nil
	}
	landing := point{17225, 114173, -3440}
	index := s.qaMaterialGate(30059, landing, 2300, 0, now)
	if index < 0 {
		return false, nil
	}
	mozella := slices.ContainsFunc(t.campus.byID[30483], func(n *npc) bool {
		return n.data.cruma && distance3(landing, n.location()) <= 160 && g.canSeeTarget(landing, n.location())
	})
	if !mozella || !s.crumaReturnAvailable() || !g.qaCrumaOpen() || !g.qaRoadOpen(road) {
		return false, nil
	}
	for _, n := range t.campus.byID[30059] {
		if distance3(from, n.location()) > 1200 {
			continue
		}
		busy, err := s.qaMaterialVisit(n, index, now)
		if distance3(position(s.selected), landing) < 100 {
			q.dionPaid = true
			t.fieldLevel = 0
		}
		return busy, err
	}
	return false, nil
}
