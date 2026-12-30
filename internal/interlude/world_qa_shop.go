package interlude

import "time"

type qaShopRun struct {
	npc, list       int32
	trips, failures int
	result          string
	xp              int64
	until           time.Time
}

func (q *qaShopRun) begin(step courseStep) {
	q.trips++
	q.npc, q.list, q.result = step.npc, step.list, "outbound"
}

func (s *play) shopCounts(step courseStep) [2]int32 {
	var counts [2]int32
	for i, v := range step.restock.cart {
		if v.count > 0 {
			counts[i] = s.count(v.id)
		}
	}
	return counts
}

// A nil command error also covers a declined purchase or stale store menu.
func (q *qaShopRun) finishVisit(s *play, step courseStep, before [2]int32) {
	q.result = "no_gain"
	if s.selected == nil {
		return
	}
	after := s.shopCounts(step)
	for i, v := range step.restock.cart {
		if v.count > 0 && after[i] > before[i] {
			q.result = "received"
			return
		}
	}
	if s.qaMiss != nil {
		q.result = "missing_bypass"
	} else if s.merchant != step.restock.vendor.id || s.selling || s.shop != step.list {
		q.result = "menu_unavailable"
	}
}

func (q *qaShopRun) returned(now time.Time, xp int64, back bool) {
	if !back {
		q.result = "interrupted"
	}
	if q.result == "received" {
		return
	}
	q.failures++
	q.xp, q.until = xp, now.Add(5*time.Minute)
}
func (q qaShopRun) blocked(now time.Time, xp int64) bool { return xp == q.xp && now.Before(q.until) }
