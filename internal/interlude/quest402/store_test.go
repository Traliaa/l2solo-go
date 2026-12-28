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
