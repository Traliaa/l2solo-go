package quest404

import (
	"math"
	"testing"
)

func snapshot(stage int32, ids ...int) State {
	s := State{Stage: stage}
	for _, id := range ids {
		s.Items[id-FirstItem]++
	}
	return s
}

func unchanged(t *testing.T, s State, e Event) {
	t.Helper()
	if next, reward := s.Advance(e); next != s || reward != (Reward{}) {
		t.Fatalf("unexpected change from %+v on %+v: %+v %+v", s, e, next, reward)
	}
}

func TestPathAndRepeatableExit(t *testing.T) {
	start := Event{Kind: Confirm, NPC: 30391, Class: 10, Level: 19}
	finish := Event{Kind: Talk, NPC: 30391}
	s := State{}
	for i, tc := range []struct {
		event Event
		want  State
	}{
		{start, snapshot(1)},
		{Event{Kind: Talk, NPC: 30411}, snapshot(2, 1280)},
		{Event{Kind: Kill, NPC: 20359, Roll: 7}, snapshot(3, 1280, 1281)},
		{Event{Kind: Talk, NPC: 30411}, snapshot(4, 1282)},
		{Event{Kind: Talk, NPC: 30412}, snapshot(5, 1282, 1283)},
		{Event{Kind: Confirm, NPC: 30410}, snapshot(6, 1282, 1284)},
		{Event{Kind: Talk, NPC: 30412}, snapshot(7, 1282, 1285)},
		{Event{Kind: Talk, NPC: 30413}, snapshot(8, 1282, 1285, 1286)},
		{Event{Kind: Kill, NPC: 27030, Roll: 7}, snapshot(8, 1282, 1285, 1286, 1287)},
		{Event{Kind: Kill, NPC: 27030, Roll: 0}, snapshot(9, 1282, 1285, 1286, 1287, 1287)},
		{Event{Kind: Talk, NPC: 30413}, snapshot(10, 1282, 1285, 1288)},
		{Event{Kind: Talk, NPC: 30409}, snapshot(11, 1282, 1285, 1288, 1289)},
		{Event{Kind: Kill, NPC: 20021, Roll: 1}, snapshot(12, 1282, 1285, 1288, 1289, 1290)},
		{Event{Kind: Talk, NPC: 30409}, snapshot(13, 1282, 1285, 1288, 1291)},
	} {
		unchanged(t, s, finish)
		next, reward := s.Advance(tc.event)
		if next != tc.want || reward != (Reward{}) {
			t.Fatalf("step %d: got %+v %+v, want %+v", i, next, reward, tc.want)
		}
		s = next
	}
	for _, id := range []int{1282, 1285, 1288, 1291} {
		missing := s
		missing.Items[id-FirstItem] = 0
		unchanged(t, missing, finish)
	}
	s.Items[1280-FirstItem] = 1 // extra registered item is cleaned up on exit
	done, reward := s.Advance(finish)
	if done != snapshot(0, 1292) || reward != (Reward{XP: 3200, SP: 2020}) {
		t.Fatal(done, reward)
	}
	unchanged(t, done, finish)
	unchanged(t, done, start)
	done.Items[Proof-FirstItem] = 0
	if next, r := done.Advance(start); next != snapshot(1) || r != (Reward{}) {
		t.Fatal("repeatable exit")
	}
}

func TestInvalidEventsAndCounts(t *testing.T) {
	for _, e := range []Event{
		{Kind: Confirm, NPC: 30391, Class: 10, Level: 18},
		{Kind: Confirm, NPC: 30391, Class: 11, Level: 20},
		{Kind: Talk, NPC: 30391, Class: 10, Level: 19},
		{Kind: Confirm, NPC: 30410, Class: 10, Level: 19},
	} {
		unchanged(t, State{}, e)
	}
	talk := Event{Kind: Talk, NPC: 30411}
	unchanged(t, snapshot(-1), talk)
	unchanged(t, snapshot(14), talk)
	unchanged(t, snapshot(3, 1280), talk)
	unchanged(t, snapshot(5, 1283), Event{Kind: Talk, NPC: 30410})
	unchanged(t, snapshot(9, 1286, 1287), Event{Kind: Talk, NPC: 30413})
	unchanged(t, snapshot(8, 1287, 1287), Event{Kind: Kill, NPC: 27030})
	for _, n := range []int32{-1, math.MaxInt32} {
		s := snapshot(1)
		s.Items[0] = n
		unchanged(t, s, talk)
	}
}

func TestKillThresholds(t *testing.T) {
	for _, tc := range []struct {
		stage, npc int32
		hits       int
	}{
		{2, 20359, 8}, {8, 27030, 8}, {11, 20021, 2},
	} {
		s := snapshot(tc.stage)
		for roll := -1; roll <= 10; roll++ {
			e := Event{Kind: Kill, NPC: tc.npc, Roll: roll}
			if roll < 0 || roll >= tc.hits {
				unchanged(t, s, e)
				continue
			}
			if next, r := s.Advance(e); next == s || r != (Reward{}) {
				t.Fatalf("miss on %+v", e)
			}
		}
		unchanged(t, s, Event{Kind: Kill, NPC: 30391})
	}
}

func TestHuntAndAbandon(t *testing.T) {
	for _, stage := range []int32{-1, 0, 2, 8, 11, 13, 14} {
		if Hunt(stage, 27030) != (stage == 8) {
			t.Fatal(stage)
		}
	}
	e := Event{Kind: Abandon}
	unchanged(t, snapshot(0, Proof), e)
	unchanged(t, snapshot(0), e)
	if next, reward := snapshot(8, 1282, 1285, 1286, 1287).Advance(e); next != (State{}) || reward != (Reward{}) {
		t.Fatal(next, reward)
	}
}
