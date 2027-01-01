package interlude

import (
	"testing"
	"time"
)

// Continue with the same two XML spawns. No inventory or position writes.
func knightRenewal(t *testing.T, p *huntingParty, logout time.Time) time.Time {
	s := p.members[0]
	g := s.game
	p.campus = &courseMap{racial: true, knight: true, populationSecond: true, errands: true}
	p.campus.index(g)
	n := p.campus.byID[20359][0]
	old := p.campus.byID[20775][0]
	master := p.campus.byID[30288][0]
	start := position(s.selected)
	if distance3(start, master.location()) <= 900 || distance3(start, n.point) > 240 {
		t.Fatal("camp", start, n.point, master.location())
	}
	s.combatRoll = func(k int32) int32 { return k / 2 }
	xp, sp, cash := s.selected.Xp, s.selected.Sp, s.count(57)
	sword, coupons := s.itemObject(8821), s.count(8869)
	now := logout.Add(time.Minute)
	var kills int32
	departed, paid, returned := false, false, false
	for i := 0; i < 32000; i++ {
		now = now.Add(500 * time.Millisecond)
		alive := n.health(now, 0) > 0
		before := s.count(57)
		if err := p.pulse(now); err != nil {
			t.Fatal("renewal pulse", i, err)
		}
		at := position(s.selected)
		if s.health <= 0 || s.count(57) < before || old.hp != old.maxHP || s.count(1097) != 0 {
			t.Fatal("renewal interrupted", kills, s.health, s.dutyHand(), old.hp, before, s.count(57), at)
		}
		if alive && n.hp == 0 {
			kills++
		}
		if p.trip != nil && p.trip.step.shadowField != nil && !p.trip.back && distance3(at, master.location()) > 220 {
			departed = true
		}
		next := s.itemObject(8821)
		if next != 0 && next != sword {
			if !departed || s.count(8869) != coupons-1 || distance3(at, master.location()) > 220 || s.dutyHand() != 8821 {
				t.Fatal("renewal payment", departed, coupons, s.count(8869), s.dutyHand(), at)
			}
			coupons--
			paid = true
			returned = false
		} else if s.count(8869) != coupons {
			t.Fatal("unmatched coupon")
		}
		sword = next
		if paid && distance3(at, n.point) < 240 && p.focus == n {
			returned = true
		}
		if s.base().level == 22 && returned && s.dutyHand() == 8821 && s.auto == nil && len(s.pending) == 0 {
			break
		}
	}
	if !returned || s.base().level != 22 || s.selected.Xp < 1242536 || s.selected.Xp != xp+int64(kills)*678 || s.selected.Sp != sp+kills*30 || s.count(57) <= cash || coupons >= 13 || sword == 0 {
		t.Fatal("renewal field", departed, paid, returned, kills, s.selected.Xp-xp, s.selected.Sp-sp, s.count(57)-cash, coupons, s.dutyHand(), position(s.selected), p.trip != nil)
	}
	t.Log("renewal", s.selected.ObjectID, "level", s.base().level, "kills", kills, "XP", s.selected.Xp, "SP", s.selected.Sp, "adena", s.count(57), "coupons", coupons, "elapsed", now.Sub(logout))
	return now
}
