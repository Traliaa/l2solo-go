package quest212

import "testing"

func TestSilvershadowAssignment(t *testing.T) {
	s := Opening{Stage: 10, SecondClassChange35: true}
	if n, o := s.Talk(30655, 34); n != s || o != (Outcome{Page: "30655-01.htm"}) {
		t.Fatal("level 34", n, o)
	}
	s, o := s.Talk(30655, 35)
	if s.Stage != 11 || o != (Outcome{Page: "30655-02.htm"}) {
		t.Fatal("level 35", s, o)
	}
	for i := 1; i <= 20; i++ {
		if n, o := s.Talk(30655, 34); n != s || o != (Outcome{Page: "30655-03.htm"}) {
			t.Fatal("early turn-in", i, n, o)
		}
		s, o = s.Kill(int32(20577+(i-1)%6), 0, 99)
		want := Stage(11)
		if i == 20 {
			want = 12
		}
		if s.Stage != want || s.Articles != i || o != (Outcome{Articles: 1}) {
			t.Fatal(i, s, o)
		}
	}
	if n, o := s.Kill(20577, 0, 0); n != s || o != (Outcome{}) {
		t.Fatal("extra trophy", n, o)
	}
	s, o = s.Talk(30655, 34)
	if s != (Opening{Stage: 13, SecondClassChange35: true}) || o != (Outcome{Page: "30655-04.htm", Articles: -20, LoyaltyTears: 1}) {
		t.Fatal("exchange", s, o)
	}
	for id, page := range map[int32]string{30655: "30655-05.htm", 30654: "30654-06.htm", 30653: "30653-04.htm", 30116: "30116-01.htm"} {
		if n, o := s.Talk(id, 35); n != s || o != (Outcome{Page: page}) {
			t.Fatal("repeat", id, n, o)
		}
	}
}

func TestSilvershadowBoundaries(t *testing.T) {
	for stage := Created; stage <= MeetDustin; stage++ {
		s := Opening{Stage: stage}
		for id := int32(20576); id <= 20583; id++ {
			if stage == 11 && id >= 20577 && id <= 20582 {
				continue
			}
			if n, o := s.Kill(id, 0, 0); n != s || o != (Outcome{}) {
				t.Fatal(stage, id, n, o)
			}
		}
		if stage < 10 || stage == 12 {
			if n, o := s.Talk(30655, 40); n != s || o != (Outcome{}) {
				t.Fatal("invalid state", n, o)
			}
		}
	}
	for _, s := range []Opening{{Stage: 11, Articles: -1}, {Stage: 11, Articles: 20}, {Stage: 11, Completed: true}} {
		if n, o := s.Kill(20582, 0, 0); n != s || o != (Outcome{}) {
			t.Fatal(s, n, o)
		}
	}
	s := Opening{Stage: 12, Articles: 21}
	if n, o := s.Talk(30655, 35); n.Stage != 13 || n.Articles != 0 || o.Articles != -21 || o.LoyaltyTears != 1 {
		t.Fatal("whole stack", n, o)
	}
}
