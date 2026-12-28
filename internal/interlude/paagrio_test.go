package interlude

import (
	"errors"
	"testing"
)

func TestPaagrio(t *testing.T) {
	s := &play{selected: &character{ObjectID: 10}, bags: map[int32]bag{}}
	for _, tc := range []struct {
		race, level int32
		page        string
	}{{0, 2, "30578-00"}, {3, 1, "30578-01"}, {3, 2, "30578-03"}} {
		step := s.paagrioTalk(nakusin, tc.level, tc.race, "30578-03")
		if step.page != tc.page || (step.next == 1) != (tc.page == "30578-03") {
			t.Fatal(step)
		}
	}
	if s.paagrioTalk(30585, 2, 3, "30578-03").next != 0 {
		t.Fatal("wrong starter")
	}
	s.journal[4] = 1
	for i, n := range []int32{30566, 30585, 30562, 30560, 30559, 30587} {
		if s.paagrioTalk(nakusin, 2, 3, "").next != 0 {
			t.Fatal("early reward")
		}
		step := s.paagrioTalk(n, 2, 3, "")
		if step.give != int32(1541+i) || step.amount != 1 || step.page != "30585-01" || step.next != int32(1+i/5) {
			t.Fatal(step)
		}
		var v held
		v.ItemID, v.Quantity, v.EquippedSlot = step.give, 1, -1
		s.bags[10] = append(s.bags[10], v)
		s.journal[4] = step.next
		if s.paagrioTalk(n, 2, 3, "") != storyPage("30585-02") {
			t.Fatal("duplicate gift")
		}
	}
	if step := s.paagrioTalk(nakusin, 2, 3, ""); step.next != -1 || step.give != 4 || step.amount != 1 {
		t.Fatal(step)
	}
	s.bags[10] = nil
	if s.paagrioTalk(nakusin, 2, 3, "").next != 0 {
		t.Fatal("missing gifts")
	}
	s.journal[4] = -1
	if s.paagrioTalk(nakusin, 2, 3, "30578-03") != storyPage("alreadycompleted") {
		t.Fatal("restart")
	}
}

func checkPaagrio(t *testing.T, s *play, talk func(int32), login func()) {
	t.Helper()
	send := func(p packet) {
		t.Helper()
		if err := s.process(s.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	visit := func(id int32) { talk(id); send(packet{0x21}.text("Script")) }
	start := func() {
		visit(nakusin)
		send(packet{0x21}.text("Script " + paagrio + " 30578-03.htm"))
		if s.journal[4] != 1 {
			t.Fatal("start", s.journal)
		}
	}
	clubs := func() int {
		n := 0
		for _, v := range s.bag() {
			if v.ItemID == 4 {
				n += int(v.Quantity)
			}
		}
		return n
	}
	before := clubs()
	talk(nakusin)
	s.selected.PosX += 251
	send(packet{0x21}.text("Script"))
	send(packet{0x21}.text("Script " + paagrio + " 30578-03.htm"))
	if s.journal[4] != 0 {
		t.Fatal("remote acceptance")
	}
	start()
	visit(30585)
	send(packet{0x64}.ints(4))
	login()
	if s.count(1542) != 0 || s.journal[4] != 0 {
		t.Fatal("abandon")
	}
	start()
	stale := &play{ctx: s.ctx, game: s.game, user: s.user, selected: s.selected, bags: s.bags}
	stale.journal[4] = 1
	visit(30587)
	if err := stale.advanceStory(4, stale.paagrioTalk(30587, 7, 3, "")); !errors.Is(err, errRefused) {
		t.Fatal("stale gift", err)
	}
	visit(30587)
	visit(30560)
	login()
	if s.journal[4] != 1 || s.count(1546) != 1 || s.count(1544) != 1 {
		t.Fatal("resume", s.journal)
	}
	visit(30562)
	visit(30566)
	visit(30585)
	visit(nakusin)
	if clubs() != before || s.journal[4] != 1 {
		t.Fatal("early finish")
	}
	visit(30559)
	login()
	if s.journal[4] != 2 {
		t.Fatal("missing final stage")
	}
	// Fail after debiting gifts and check the whole transaction rolls back.
	broken := s.paagrioTalk(nakusin, 7, 3, "")
	broken.amount = 0
	if err := s.advanceStory(4, broken); !errors.Is(err, errRefused) {
		t.Fatal("invalid reward", err)
	}
	login()
	if s.journal[4] != 2 || clubs() != before {
		t.Fatal("rollback")
	}
	for id := int32(1541); id <= 1546; id++ {
		if s.count(id) != 1 {
			t.Fatal("lost gift", id)
		}
	}
	stale.journal[4], stale.bags = 2, s.bags
	visit(nakusin)
	if err := stale.advanceStory(4, stale.paagrioTalk(nakusin, 7, 3, "")); !errors.Is(err, errRefused) {
		t.Fatal("stale reward", err)
	}
	login()
	visit(nakusin)
	login()
	if s.journal[4] != -1 || clubs() != before+1 || len(s.journal.list()) != 3 {
		t.Fatal("reward", s.journal, clubs())
	}
	for id := int32(1541); id <= 1546; id++ {
		if s.count(id) != 0 {
			t.Fatal("retained gift", id)
		}
	}
}
