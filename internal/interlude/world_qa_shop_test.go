package interlude

import (
	"testing"
	"time"
)

func TestQAShopNoGain(t *testing.T) {
	s, _ := peerPair(t)
	now := time.Now()
	step := courseStep{npc: 30561, list: 42, restock: &supplyRun{vendor: &npc{id: 123}, cart: [2]offer{{id: 1060, count: 1}}}}
	s.merchant, s.shop = 123, 42
	q := &s.qaShop
	q.begin(step)
	before := s.shopCounts(step)
	q.finishVisit(s, step, before)
	q.returned(now, 3500, true)
	if q.result != "no_gain" || !q.blocked(now, 3500) || q.blocked(now, 3501) || q.blocked(now.Add(5*time.Minute), 3500) {
		t.Fatal(q)
	}
	q.begin(step)
	var item held
	item.ItemID, item.Quantity, item.EquippedSlot = 1060, 1, -1
	s.bags = map[int32]bag{s.selected.ObjectID: {item}}
	q.finishVisit(s, step, before)
	q.returned(now.Add(6*time.Minute), 3500, true)
	if q.result != "received" || q.failures != 1 || q.trips != 2 {
		t.Fatal(q)
	}
}
