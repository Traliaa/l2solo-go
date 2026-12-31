package interlude

import (
	"testing"
	"time"
)

func TestAllyPenaltyRules(t *testing.T) {
	now := time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC)
	for kind, hours := range map[int32]int{allyLeft: 24, allyExpelled: 24, allyExpeller: 24, allyDissolved: 240} {
		if got := allyPenaltyEnd(now, kind).Sub(now); got != time.Duration(hours)*time.Hour {
			t.Errorf("kind %d: %s", kind, got)
		}
	}
	for _, tc := range []struct {
		creating       bool
		founder, guest int32
		want           allyRefusal
	}{
		{true, allyDissolved, 0, 505}, {true, allyLeft, 0, 0}, {true, allyExpelled, 0, 0},
		{false, 0, allyDissolved, 0}, {false, 0, allyLeft, 761}, {false, 0, allyExpelled, 468},
		{false, allyExpeller, allyLeft, 467}, {false, allyExpeller, 0, 467}, {false, 0, 0, 0},
	} {
		if got := allyPenaltyRestriction(tc.creating, tc.founder, tc.guest); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}

func TestAllyExitPermission(t *testing.T) {
	for _, tc := range []struct {
		op            byte
		clan, root    int32
		leader, siege bool
		want          allyRefusal
	}{
		{0x84, 0, 0, false, false, 212}, {0x84, 2, 1, false, false, 470}, {0x84, 1, 1, true, false, 471},
		{0x84, 2, 1, true, true, 0}, {0x85, 2, 1, true, false, 464}, {0x85, 1, 1, false, false, 464},
		{0x85, 1, 1, true, true, 0}, {0x86, 1, 0, true, false, 465}, {0x86, 2, 1, true, false, 464},
		{0x86, 1, 1, true, true, 722}, {0x86, 1, 1, true, false, 0},
	} {
		if got := allyExitPermission(tc.op, tc.clan, tc.root, tc.leader, tc.siege); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}

func TestAllianceCrestIdentity(t *testing.T) {
	var a allianceIdentity
	for _, pair := range [][2]int32{{0, 0}, {42, 0}, {42, 1}, {42, 2147483647}, {0, 0}, {2147483647, 22}} {
		a.store(pair[0], pair[1])
		id, crest := a.snapshot()
		if a.Load() != id || id != pair[0] || crest != pair[1] {
			t.Fatalf("invalid identity %d %d", id, crest)
		}
	}
	if !canSetAllyCrest(42, 42, 42, true) || canSetAllyCrest(42, 42, 42, false) ||
		canSetAllyCrest(42, 42, 0, true) || canSetAllyCrest(43, 43, 42, true) ||
		canSetAllyCrest(43, 42, 42, true) || canSetAllyCrest(0, 0, 0, true) {
		t.Fatal("founder privileges")
	}
}
