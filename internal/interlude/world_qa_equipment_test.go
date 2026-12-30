package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQAGearShop(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "")
	t.Setenv("L2SOLO_BARTZ_GEAR", "")
	s := stockHunter(t, 1000, 0)
	t.Cleanup(s.leave)
	now := time.Now()
	n := &npc{id: 71, data: &npcData{ID: 30101, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 89">`}}}
	s.game.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 11}, {ID: 12}, {ID: 13}, {ID: 14}}}}
	s.game.tax = map[int32]int32{71: 10}
	for i, grade := range []string{"NONE", "D", "C", "B"} {
		d := bartzTestWeapon("SWORD", int32(20+i))
		d.grade = grade
		s.game.defs[int32(i)+11] = d
	}
	s.game.npcs = cells{cellID(n.point): {n}}
	var legacy courseMap
	legacy.index(s.game)
	if len(legacy.outfits) != 0 || len(legacy.vendors) != 2 {
		t.Fatal("ordinary stock changed")
	}
	m := courseMap{qaEquipment: true}
	m.index(s.game)
	if vendors := m.byID[n.data.ID]; len(vendors) != 1 || vendors[0] != n {
		t.Fatal("missing indexed merchant")
	}
	if len(m.outfits) != 3 || s.qaSupplies(&m, now).restock != nil {
		t.Fatal("unscoped shop", m.outfits)
	}
	s.qaPilot = true
	plan := s.qaSupplies(&m, now)
	if plan.buy.id != 11 || plan.buy.price != 220 || plan.restock == nil || plan.restock.vendor != n || plan.restock.cart[0].count != 1 {
		t.Fatal(plan)
	}
	field := point{1000, -250, 32}
	s.errand = &storage.BotErrand{Actor: 1, Vendor: 30101, Shop: 89, FieldX: field.x, FieldY: field.y, FieldZ: field.z}
	party := huntingParty{members: []*play{s}, campus: &m}
	party.resumeErrand(now)
	trip := party.trip
	if trip == nil || trip.back || trip.target != n || trip.step.buy != plan.buy || trip.step.list != 89 || len(trip.step.commands) != 1 || trip.step.commands[0] != "npc_71_Buy 89" {
		t.Fatal("outbound requote")
	}
	if run := trip.step.restock; run == nil || run.vendor != n || run.field != field || run.cart != plan.restock.cart || run.budget != plan.restock.budget {
		t.Fatal("outbound cart", run)
	}
	// A committed return or a missing original merchant must not issue
	// another Buy, even with a suitable alternative in the index.
	for _, tc := range []struct {
		vendor int32
		back   bool
	}{{30101, true}, {30102, false}} {
		s.errand.Vendor, s.errand.HeadingBack = tc.vendor, tc.back
		party.trip = nil
		party.resumeErrand(now)
		trip := party.trip
		if trip == nil || !trip.back || trip.target != nil || trip.step.buy.id != 0 || len(trip.step.commands) != 0 {
			t.Fatal("unsafe return", tc, trip)
		}
		if run := trip.step.restock; run == nil || run.field != field || run.vendor != nil || run.cart != ([2]offer{}) {
			t.Fatal("unexpected return cart", tc, run)
		}
	}
	s.errand = nil
	s.bag()[0].Quantity = 439
	if s.qaSupplies(&m, now).restock != nil {
		t.Fatal("overspent")
	}
	s.bag()[0].Quantity = 1000
	s.journal[212] = 1
	if s.qaSupplies(&m, now).restock != nil {
		t.Fatal("quest weapon")
	}
	s.journal[212] = 0
	d := s.game.defs[11]
	d.weight = 1001
	s.game.defs[11] = d
	if s.qaSupplies(&m, now).restock != nil {
		t.Fatal("overweight")
	}
}

func TestQAHuntAfterQuestAndLogin(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX + 300, spawnY, spawnZ})
	s.qaPilot = true
	s.inside = true
	s.game.server.ID = 1
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	s.visible = map[int32]*npc{n.id: n}
	now := time.Now()
	old := point{x: 1}
	p := huntingParty{members: []*play{s}, home: old, origin: old, fieldLevel: 40, focus: n, campus: &courseMap{grounds: map[int32][]*npc{1: {n}}}}
	p.qaAnchor(s)
	if p.home != position(s.selected) || p.focus != nil || p.origin != old || p.fieldLevel != 0 {
		t.Fatal("stale camp")
	}
	p.chooseField(now)
	if !p.fieldFound || p.fieldLevel != 1 || !p.allowed(n, now) {
		t.Fatal("failed field survey")
	}
	n.data.Reward.XP = 0
	if p.allowed(n, now) {
		t.Fatal("unrewarded ambient target")
	}
	p.trip = &courseTrip{actor: s, back: true, until: now.Add(time.Minute), step: courseStep{trial: 212}}
	if busy, err := p.coursePulse(now); err != nil || busy || p.trip != nil || len(s.move.path) != 0 {
		t.Fatal("unnecessary return", err)
	}
}
