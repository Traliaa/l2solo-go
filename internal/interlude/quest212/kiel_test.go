package quest212

import (
	"testing"
	"time"
)

func TestKielFromAron(t *testing.T) {
	s, _ := Opening{}.Accept(30109, 4, 35)
	s, _ = s.Talk(30653, 35)
	s, _ = s.Kill(27119, 3027, 0)
	s, _ = s.Talk(30653, 35)
	check := func(next Opening, out Outcome, stage Stage, pieces int, want Outcome) {
		t.Helper()
		expected := Opening{Stage: stage, Fragments: pieces, SecondClassChange35: true}
		if next != expected || out != want {
			t.Fatalf("from %+v: got %+v %+v, want %+v %+v", s, next, out, expected, want)
		}
		s = next
	}
	talk := func(id int32, stage Stage, want Outcome) {
		t.Helper()
		next, out := s.Talk(id, 35)
		check(next, out, stage, 0, want)
	}
	talk(30654, 5, Outcome{Page: "30654-01.htm"})
	talk(30654, 5, Outcome{Page: "30654-02.htm"})
	for i := 1; i <= 9; i++ {
		n, o := s.Kill(int32(20200+i%2), 0, 99)
		check(n, o, 5, i, Outcome{Fragments: 1})
	}
	n, o := s.Talk(30654, 35)
	check(n, o, 5, 9, Outcome{Page: "30654-02.htm"})
	n, o = s.Kill(20200, 0, 99)
	check(n, o, 6, 0, Outcome{Fragments: -9, Reports: 1})
	n, o = s.Kill(20201, 0, 0)
	check(n, o, 6, 0, Outcome{})
	talk(30654, 7, Outcome{Page: "30654-03.htm", Mirrors: 1})
	talk(30654, 7, Outcome{Page: "30654-04.htm"})
	talk(30656, 7, Outcome{})
	for _, roll := range []int32{32, 0} {
		n, o = s.Kill(20144, 0, roll)
		check(n, o, 8, 0, Outcome{Spawn: 30656, Lifetime: 5 * time.Minute})
		talk(30654, 8, Outcome{})
	}
	talk(30656, 9, Outcome{Page: "30656-01.htm", Mirrors: -1, Reports: -1, Confessions: 1, DespawnSpeaker: true})
	talk(30656, 9, Outcome{})
	talk(30654, 10, Outcome{Page: "30654-05.htm", Confessions: -1})
	talk(30654, 10, Outcome{Page: "30654-06.htm"})
	talk(30655, 11, Outcome{Page: "30655-02.htm"})
}

func TestKielKillBoundaries(t *testing.T) {
	for stage := Created; stage <= MeetSilvershadow; stage++ {
		s := Opening{Stage: stage}
		for roll := int32(-1); roll <= 100; roll++ {
			n, o := s.Kill(20144, 0, roll)
			if (stage == 7 || stage == 8) && roll >= 0 && roll <= 32 {
				if n.Stage != 8 || o != (Outcome{Spawn: 30656, Lifetime: 300 * time.Second}) {
					t.Fatal(stage, roll, n, o)
				}
			} else if n != s || o != (Outcome{}) {
				t.Fatal(stage, roll, n, o)
			}
		}
		for _, id := range []int32{20200, 20201, 20202} {
			if stage == 5 && id != 20202 {
				continue
			}
			if n, o := s.Kill(id, 0, 0); n != s || o != (Outcome{}) {
				t.Fatal(stage, id, n, o)
			}
		}
		if stage != 8 {
			if n, o := s.Talk(30656, 35); n != s || o != (Outcome{}) {
				t.Fatal(stage, n, o)
			}
		}
		if stage >= 4 && s.Offer(4, 35) != "30109-04a.htm" {
			t.Fatal(stage)
		}
	}
	for _, s := range []Opening{{Stage: CollectReport, Fragments: -1}, {Stage: CollectReport, Fragments: 10}, {Stage: CollectReport, Completed: true}} {
		if n, o := s.Kill(20201, 0, 0); n != s || o != (Outcome{}) {
			t.Fatal(s, n, o)
		}
	}
}
