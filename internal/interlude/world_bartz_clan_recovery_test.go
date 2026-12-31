package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBartzClanRecoveryGrades(t *testing.T) {
	for level, want := range map[int32]int32{-1: 0, 0: 0, 1: 8594, 19: 8594, 20: 8595, 39: 8595, 40: 8596, 51: 8596, 52: 8597, 60: 8597, 61: 8598, 75: 8598, 76: 8599, 80: 8599, 81: 0, 85: 0} {
		if got := clanRecoveryItem(level); got != want {
			t.Errorf("level %d: got %d want %d", level, got, want)
		}
	}
}

func TestBartzClanRecoveryEligibility(t *testing.T) {
	w, p, l := clanPlanFixture(t)
	now := time.Now()
	t.Setenv(clanRecoveryFlag, "")
	if w.bartzClanWorkEnabled(clanRecoveryFlag) {
		t.Fatal("enabled by default")
	}
	t.Setenv(clanRecoveryFlag, "1")
	if !w.bartzClanWorkEnabled(clanRecoveryFlag) {
		t.Fatal("disabled")
	}
	w.g.server.ID = 2
	if w.bartzClanWorkEnabled(clanRecoveryFlag) {
		t.Fatal("other world")
	}
	w.g.server.ID = 1
	s := p.members[1]
	id := s.actor.id
	v := storage.InterludeItem{CharacterID: id, ObjectID: 124, ItemID: clanRecoveryItem(s.base().level), EquippedSlot: -1, Quantity: 1}
	s.bags[id] = bag{{InterludeItem: v}}
	for _, rank := range []int32{-1, 0, 1, 15, 16} {
		s.raidPenalty = rank
		if (w.clanRecoveryScroll(s, now) != nil) != (rank >= 1 && rank <= 15) {
			t.Fatal("rank", rank)
		}
	}
	s.raidPenalty = 1
	for _, reason := range []string{"wrong grade", "missing", "empty", "foreign", "equipped", "issued", "cooldown", "combat", "movement"} {
		s.bag()[0].InterludeItem = v
		switch reason {
		case "wrong grade":
			s.bag()[0].ItemID++
		case "missing":
			s.bag()[0].ObjectID = 0
		case "empty":
			s.bag()[0].Quantity = 0
		case "foreign":
			s.bag()[0].CharacterID = l.actor.id
		case "equipped":
			s.bag()[0].EquippedSlot = 0
		case "issued":
			w.clanPlans.issued = map[int32]bartzClanIssue{id: {object: v.ObjectID}}
		case "cooldown":
			s.recoveryReady = now.Add(time.Second)
		case "combat":
			s.actor.offenseUntil.Store(now.Add(time.Second).UnixNano())
		case "movement":
			s.approaching = 123
		}
		if w.clanRecoveryScroll(s, now) != nil {
			t.Fatal(reason)
		}
		w.clanPlans.issued = nil
		s.recoveryReady = time.Time{}
		s.actor.offenseUntil.Store(0)
		s.approaching = 0
	}
	w.clanPlans.run = &bartzClanRun{party: p}
	if ok, err := w.recoverClanMember(p, l, now); ok || err != nil {
		t.Fatal("expedition", err)
	}
}

func testClanRecoveryStorage(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	t.Setenv(clanRecoveryFlag, "1")
	for _, flag := range []string{clanTreasuryFlag, clanGearFlag, clanExpeditionFlag} {
		t.Setenv(flag, "")
	}
	p := w.parties[0]
	s := p.members[1]
	for _, id := range []int32{8594, 8595} {
		w.g.defs[id] = itemDef{slot: -1, stackable: true}
	}
	exec := logisticsSQL(t, w)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8594,1),($2,8595,3)", s.actor.id, p.members[2].actor.id)
	reload := func() {
		t.Helper()
		for _, m := range p.members {
			if err := m.loadBags(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	reload()
	s.damageFrom(&npc{raid: &raidParty{}}, s.health, now, func(int32) int32 { return 0 })
	if s.health != 0 || s.raidPenalty != 1 || s.base().level != 20 {
		t.Fatal("raid death", s.health, s.raidPenalty, s.base().level)
	}
	s.restoreLife(s.base().hp, s.base().level)
	s.publishPeer()
	now = now.Add(20 * time.Second)
	if got, err := w.tryBartzClanPlans(now); err != nil || got != nil || s.raidPenalty != 1 {
		t.Fatal("no matching scroll", err)
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8595,2)", s.actor.id)
	reload()
	now = now.Add(6 * time.Second)
	if got, err := w.tryBartzClanPlans(now); err != nil || got != p || s.raidPenalty != 0 || s.recoveryReady.IsZero() {
		t.Fatal("use recovery", err, s.raidPenalty, w.bartzClanParty(p, now, false) != nil)
	}
	if got, err := w.tryBartzClanPlans(now.Add(61 * time.Second)); err != nil || got != nil {
		t.Fatal("repeat", err)
	}
	reload()
	if s.count(8594) != 1 || s.count(8595) != 1 || p.members[2].count(8595) != 3 || p.members[0].count(8595) != 0 || s.raidPenalty != 0 {
		t.Fatal("recovery inventory")
	}
	t.Log("raid penalty cleared, owner spent one D scroll, wrong grade and teammate stocks intact")
}
