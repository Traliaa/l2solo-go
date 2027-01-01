package interlude

import (
	"path/filepath"
	"testing"
	"time"
)

// Continue with the same two XML spawns. No inventory or position writes.
func knightRenewal(t *testing.T, p *huntingParty, root string, logout time.Time, goal int32) time.Time {
	s := p.members[0]
	g := s.game
	var guard *npc
	if goal == 24 {
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20000-20099.xml"))
		if err != nil {
			t.Fatal(err)
		}
		start := position(s.selected)
		for _, d := range rows {
			if d.ID == 20058 {
				hp := int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
				guard = &npc{id: 992058, data: d, point: point{start.x, start.y + 1200, start.z}, hp: hp, maxHP: hp}
				break
			}
		}
		if guard == nil || guard.data.Level != 22 || guard.maxHP < 387 || guard.data.Reward.XP != 821 {
			t.Fatal("Ol Mahum Guard template")
		}
		loadKnightSpawn(t, g, root, guard)
		if guard.respawn != 20*time.Second {
			t.Fatal("guard spawn", guard.respawn)
		}
		cell := cellID(guard.point)
		g.npcs[cell] = append(g.npcs[cell], guard)
		g.mobiles = append(g.mobiles, guard)
	}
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
	var kills, guards int32
	rank := int32(2)
	seen23 := false
	castIV := false
	departed, paid, returned := false, false, false
	for i := 0; i < int(goal-20)*18000; i++ {
		now = now.Add(500 * time.Millisecond)
		alive := n.health(now, 0) > 0
		guardAlive := guard != nil && guard.health(now, 0) > 0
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
		if guardAlive && guard.hp == 0 {
			guards++
		}
		if s.base().level == 23 {
			seen23 = true
		}
		for _, v := range s.learned {
			if v.ID != 70 || v.DisplayLevel <= rank {
				continue
			}
			if s.base().level != 24 || v.DisplayLevel != rank+1 || s.target != p.campus.byID[30691][0].id {
				t.Fatal("renewal lesson", rank, v.DisplayLevel, s.base().level, s.target)
			}
			rank = v.DisplayLevel
		}
		for _, hit := range s.pending {
			if hit.spell != nil && hit.spell.id == 70 && hit.spell.rank == 4 {
				castIV = true
			}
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
		if paid && (distance3(at, n.point) < 240 && p.focus == n || guard != nil && distance3(at, guard.point) < 240 && p.focus == guard) {
			returned = true
		}
		if s.base().level == goal && (goal == 22 || rank == 4 && castIV && p.trip == nil) && returned && s.dutyHand() == 8821 && s.auto == nil && len(s.pending) == 0 {
			break
		}
	}
	if goal == 24 && (!seen23 || guards == 0 || !castIV || rank != 4 || s.selected.Xp < 1786365) {
		t.Fatal("renewal training", seen23, guards, kills, castIV, rank, s.base().level, s.selected.Xp, s.selected.Sp, s.count(8869), s.dutyHand(), position(s.selected), p.trip != nil)
	}
	if !returned || s.base().level != goal || s.selected.Xp < 1242536 || s.selected.Xp != xp+int64(kills)*678+int64(guards)*821 || s.selected.Sp != sp+kills*30+guards*39-(rank-2)*5000 || s.count(57) <= cash || coupons >= 13 || sword == 0 {
		t.Fatal("renewal field", departed, paid, returned, kills, s.selected.Xp-xp, s.selected.Sp-sp, s.count(57)-cash, coupons, s.dutyHand(), position(s.selected), p.trip != nil)
	}
	t.Log("renewal", s.selected.ObjectID, "level", s.base().level, "rats", kills, "guards", guards, "Drain", rank, "XP", s.selected.Xp, "SP", s.selected.Sp, "adena", s.count(57), "coupons", coupons, "elapsed", now.Sub(logout))
	return now
}

// Probe planning only, before the first exchange. Keep inventory and actor
// coordinates untouched and restore the original visibility for the pulse.
func checkShadowWalk(t *testing.T, s *play, master *npc, now time.Time) {
	visible := s.visible
	s.visible = nil
	defer func() { s.visible = visible }()
	from := position(s.selected)
	vendor := &npc{id: master.id, data: master.data, point: from}
	m := &courseMap{racial: true, byID: map[int32][]*npc{30288: {vendor}}}
	for _, offset := range []int32{0, 4001, 1200} {
		vendor.point.x = from.x + offset
		trip := s.shadowTrip(m, now)
		if offset == 1200 {
			if trip == nil || trip.target != vendor || trip.step.shadowField == nil || *trip.step.shadowField != from {
				t.Fatal("missing walking exchange")
			}
		} else if trip != nil {
			t.Fatal("invisible or distant exchange", offset)
		}
	}
	m.byID = nil
	if s.shadowTrip(m, now) != nil || s.count(8869) != 15 || s.itemObject(8821) != 0 || position(s.selected) != from {
		t.Fatal("planning changed inventory or position")
	}
}
