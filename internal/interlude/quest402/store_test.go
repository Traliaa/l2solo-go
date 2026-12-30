package quest402

import (
	"testing"

	"l2solo/internal/storage"
)

func TestRestoreKnightInventory(t *testing.T) {
	item := func(n int32) storage.InterludeItem { return storage.InterludeItem{Quantity: n, EquippedSlot: -1} }
	one := item(1)
	for _, tc := range []struct {
		stage int32
		items stacks
	}{
		{-1, nil}, {2, nil}, {1, nil}, {0, stacks{Esquire: one}}, {1, stacks{Esquire: one, Proof: one}},
		{1, stacks{Esquire: one, 1162: one, 1168: one}}, {1, stacks{Esquire: one, 1169: one}},
		{1, stacks{Esquire: one, 1168: one, 1169: item(11)}}, {0, stacks{Proof: item(2)}},
		{1, stacks{Esquire: one, 1162: item(2)}}, {1, stacks{Esquire: one, 1162: {Quantity: 1, EquippedSlot: 7}}},
	} {
		if _, err := restore(tc.stage, tc.items); err == nil {
			t.Fatalf("accepted inconsistent state %+v", tc)
		}
	}
	s, err := restore(1, stacks{Esquire: one, 1162: one, 1170: one, 1171: item(11)})
	if err != nil || s.Count(1162) != 1 || s.Count(1171) != 11 {
		t.Fatalf("partial progress %v %v", s, err)
	}
	if got, _ := s.Talk(30289); got != s {
		t.Fatal("premature exchange after reload")
	}
}

func TestBathisOneNecklaceAtLevel20(t *testing.T) {
	one := storage.InterludeItem{Quantity: 1, EquippedSlot: -1}
	s, err := restore(1, stacks{Esquire: one, 1168: one, 1169: one})
	if err != nil {
		t.Fatal(err)
	}
	for count := 1; count < 10; count++ {
		id, _, mobs := s.Objective()
		if id != 0 || len(mobs) != 1 || mobs[0] != 20775 || s.Count(1169) != count {
			t.Fatal("hunt", count, id, mobs, s)
		}
		if next, _ := s.Talk(30332); next != s {
			t.Fatal("early exchange")
		}
		s = s.Kill(20775, 9)
	}
	if id, _, mobs := s.Objective(); id != 30332 || len(mobs) != 0 || s.Count(1169) != 10 || s.Kill(20775, 0) != s {
		t.Fatal("quota", s)
	}
	paid, _ := s.Talk(30332)
	if paid.Count(1162) != 1 || paid.Count(1168) != 0 || paid.Count(1169) != 0 || paid.Kill(20775, 0) != paid {
		t.Fatal("exchange", paid)
	}
	if next, _ := paid.Talk(30332); next != paid {
		t.Fatal("duplicate coin")
	}
	s, err = restore(1, stacks{Esquire: one, 1162: one, 1163: one, 1164: one})
	if err != nil {
		t.Fatal(err)
	}
	done, reward := s.Choose(Vasper, 14, 0, 20)
	if done.Count(Proof) != 1 || reward != (Reward{XP: 3200, SP: 1500}) {
		t.Fatal(done, reward)
	}
	if repeat, r := done.Choose(Vasper, 14, 0, 20); repeat != done || r != (Reward{}) {
		t.Fatal("repeat payout")
	}
}
