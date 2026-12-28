package interlude

import (
	"testing"
	"time"
)

func TestFishingSelection(t *testing.T) {
	for _, tc := range []struct {
		id, rank int32
		roll     int
		want     fishKey
	}{
		{6519, 2, 50, fishKey{2, 1, 1}}, {6520, 2, 51, fishKey{1, 1, 1}},
		{6520, 2, 55, fishKey{1, 0, 1}}, {6525, 2, 55, fishKey{1, 2, 1}},
		{6523, 2, 85, fishKey{1, 2, 1}}, {6524, 2, 86, fishKey{3, 2, 1}},
		{6527, 27, 95, fishKey{27, 3, 1}}, {7610, 0, 0, fishKey{1, 3, 1}},
		{7807, 0, 77, fishKey{1, 4, 0}}, {7809, 0, 78, fishKey{1, 4, 0}},
		{8509, 1, 78, fishKey{1, 8, 2}}, {8485, 1, 66, fishKey{1, 8, 2}},
		{8486, 0, 67, fishKey{1, 6, 0}}, {8484, 0, 33, fishKey{1, 0, 1}},
	} {
		got := chooseFish(tc.id, tc.rank, func(int) int { return tc.roll })
		if got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
	if lureDelay(8507) != 100*time.Millisecond || lureDelay(6521) != 66*time.Millisecond || lureDelay(8505) != 133*time.Millisecond || lureDelay(0) != 0 {
		t.Fatal("check intervals")
	}
}

func TestFishingActions(t *testing.T) {
	for _, tc := range []struct {
		id              int32
		mode, deception byte
		shot            bool
		roll            int
		good            byte
		hp, pen         int32
	}{
		{1313, 0, 0, false, 90, 1, 58, 2},
		{1313, 0, 0, false, 91, 0, 100, 2},
		{1314, 0, 0, false, 0, 2, 142, 2},
		{1314, 1, 0, true, 0, 1, 16, 4},
		{1314, 0, 1, true, 0, 1, 16, 4},
		{1313, 1, 1, false, 0, 1, 58, 2},
	} {
		a := angling{hp: 100, rod: fishRod{Level: 20, Damage: 20}, mode: tc.mode, deceptive: tc.deception}
		good, pen, _ := a.pull(skillDefinition{ID: tc.id, DisplayLevel: 3, Bonus: 1}, 1, 1, tc.shot, tc.roll)
		if a.hp != tc.hp || good != tc.good || pen != tc.pen || a.anim != byte(tc.id-1312) {
			t.Errorf("%+v: hp %d use %d penalty %d", tc, a.hp, good, pen)
		}
		msg := a.status(1, good, pen)
		if len(msg) != 23 || msg[0] != 0xfe || le.Uint16(msg[1:]) != 0x16 || msg[16] != good || msg[17] != a.anim || msg[22] != tc.deception {
			t.Fatal("regen packet", msg)
		}
	}
}

func TestFishingProducts(t *testing.T) {
	rows := []fishReward{{Chance: 25, Items: []craftItem{{ID: 1, Count: 2}}}, {Chance: 50, Items: []craftItem{{ID: 2, Count: 3}}}}
	for _, tc := range []struct {
		roll float64
		id   int32
	}{{0, 1}, {25, 1}, {25.001, 2}, {75, 2}, {75.001, 0}} {
		items := fishProducts(rows, tc.roll)
		if tc.id == 0 && len(items) != 0 || tc.id != 0 && (len(items) != 1 || items[0].ID != tc.id) {
			t.Fatal(tc, items)
		}
	}
}
