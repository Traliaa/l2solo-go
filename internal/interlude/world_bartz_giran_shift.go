package interlude

import (
	"os"
	"time"
)

func (t *worldTrio) giranShiftEnabled() bool {
	return !t.qa && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_GIRAN_SHIFT") == "1"
}

// GiranShift.shift. The live CT0 roster has no Rhythm profile; a trained
// smith with a recipe book or an actual broker cargo identifies a specialist.
// The inbox survives partial fills and repricing but not a new store.
func (t *worldTrio) giranShiftEnd(s *play, now time.Time) time.Time {
	m := &t.giranStalls
	delete(m.shifts, s)
	if !t.giranShiftEnabled() || !t.giranQuoter(s) || s.store == nil || s.store.requests == nil {
		return now.Add(5 * time.Minute)
	}
	base := 9 * time.Minute
	trip := m.travel.trips[s]
	if giranSmith(s) || trip != nil && trip.cargo.item != 0 {
		base = 14 * time.Minute
	}
	if m.shifts == nil {
		m.shifts = map[*play]chan goodsRequest{}
	}
	m.shifts[s] = s.store.requests
	return now.Add(base + time.Duration(s.pathRoll(300001))*time.Millisecond)
}

func (s *play) giranShiftThreat() bool {
	for _, n := range s.visible {
		if n != nil && n.monster() && botEnemy(n) == s.actor {
			return true
		}
	}
	return false
}

// GiranShift.finish. The normal CT0 channel is unbuffered. Never receive
// an order just to test readiness: either dispatch it immediately or let
// submitGoods keep ownership until the shared worker becomes available.
func (t *worldTrio) waitGiranShift(s *play, until, now time.Time) bool {
	if !now.Before(until.Add(time.Minute)) {
		return false
	}
	if t.peerTrade.pending == nil {
		select {
		case r := <-s.store.requests:
			t.acceptStallOrder(s, r)
			return true
		default:
		}
	}
	// A foreign transaction alone does not extend an empty shift. An
	// eligible submitGoods sender is within 150 units of this store.
	from := position(s.selected)
	for _, p := range s.nearbyPeers() {
		if p.actor == nil || p.actor.mapBot || p.actor.here.Load() == nil {
			continue
		}
		v := p.actor.view.Load()
		if v.selectable(from) && distance3(from, v.point) <= 320 {
			return true
		}
	}
	return false
}

// GiranShift.leave applies to a completed timed shift. An earlier sellout
// keeps its own AFTER delay. There is no separate CT0 craft shift here.
func (s *play) leaveGiranShift(now time.Time) {
	until := now.Add(12*time.Minute + time.Duration(s.pathRoll(360001))*time.Millisecond)
	if until.After(s.bazaar.reopen) {
		s.bazaar.reopen = until
	}
}
