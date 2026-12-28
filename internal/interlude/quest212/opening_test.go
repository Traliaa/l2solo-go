package quest212

import (
	"testing"
	"time"
)

func TestEntry(t *testing.T) {
	for _, tc := range []struct {
		class, level int32
		offer        string
		amount       int
	}{
		{0, 34, "30109-02.htm", 0}, {5, 40, "30109-02.htm", 0},
		{4, 34, "30109-01.htm", 0}, {4, 35, "30109-03.htm", 45},
		{19, 35, "30109-03.htm", 61}, {32, 36, "30109-03.htm", 61},
	} {
		var s Opening
		if page := s.Offer(tc.class, tc.level); page != tc.offer {
			t.Fatalf("%+v: %s", tc, page)
		}
		next, out := s.Accept(30109, tc.class, tc.level)
		if tc.amount == 0 {
			if next != s || out != (Outcome{}) {
				t.Fatal(tc, next, out)
			}
			continue
		}
		if next != (Opening{Stage: MeetAron, SecondClassChange35: true}) || out != (Outcome{Page: "30109-04a.htm", Diamonds: tc.amount}) {
			t.Fatal(tc, next, out)
		}
		if again, o := next.Accept(30109, tc.class, tc.level); again != next || o != (Outcome{}) {
			t.Fatal("repeat", again, o)
		}
		s.SecondClassChange35 = true
		if again, o := s.Accept(30109, tc.class, tc.level); again != next || o != (Outcome{Page: "30109-04.htm"}) {
			t.Fatal("already paid", again, o)
		}
	}
}

func TestNoShortcuts(t *testing.T) {
	for _, s := range []Opening{{}, {Completed: true}, {Stage: MeetAron}, {Stage: ReturnToAron}, {Stage: MeetKiel}, {Stage: 99}} {
		if n, o := s.Accept(30653, 4, 35); n != s || o != (Outcome{}) {
			t.Fatal("wrong NPC", s)
		}
		if s != (Opening{}) {
			if n, o := s.Accept(30109, 4, 35); n != s || o != (Outcome{}) {
				t.Fatal("restart", s)
			}
		}
		for _, id := range []int32{20190, 27119} {
			if n, o := s.Kill(id, 3027, 0); n != s || o != (Outcome{}) {
				t.Fatal(s, id)
			}
		}
	}
}

func TestAron(t *testing.T) {
	s, _ := Opening{}.Accept(30109, 4, 35)
	if n, o := s.Talk(30654, 35); n != s || o != (Outcome{}) {
		t.Fatal("wrong NPC")
	}
	s, o := s.Talk(30653, 35)
	if s.Stage != HuntHerod || o != (Outcome{Page: "30653-01.htm", Swords: 1}) {
		t.Fatal(s, o)
	}
	if n, o := s.Talk(30653, 35); n != s || o != (Outcome{Page: "30653-02.htm"}) {
		t.Fatal("duplicate sword")
	}
	for _, id := range []int32{20190, 20191, 20192} {
		for roll := int32(-1); roll <= 10; roll++ {
			want := Outcome{}
			if id != 20192 && roll == 0 {
				want = Outcome{Spawn: 27119, Lifetime: 120 * time.Second}
			}
			if n, o := s.Kill(id, 0, roll); n != s || o != want {
				t.Fatal(id, roll, n, o)
			}
		}
	}
	for _, hand := range []int32{0, 1161, 3026} {
		if n, o := s.Kill(27119, hand, 0); n != s || o != (Outcome{}) {
			t.Fatal("wrong weapon", hand)
		}
	}
	s, o = s.Kill(27119, 3027, 9)
	if s.Stage != ReturnToAron || o != (Outcome{Tears: 1}) {
		t.Fatal(s, o)
	}
	if n, o := s.Kill(27119, 3027, 0); n != s || o != (Outcome{}) {
		t.Fatal("duplicate tear")
	}
	s, o = s.Talk(30653, 35)
	if s != (Opening{Stage: MeetKiel, SecondClassChange35: true}) || o != (Outcome{Page: "30653-03.htm", Tears: -1, Swords: -1}) {
		t.Fatal(s, o)
	}
	if n, o := s.Talk(30653, 35); n != s || o != (Outcome{Page: "30653-04.htm"}) {
		t.Fatal("duplicate exchange")
	}
}

func TestAronBeforeStart(t *testing.T) {
	for _, s := range []Opening{{}, {Completed: true}, {Stage: 99}} {
		if n, o := s.Talk(30653, 35); n != s || o != (Outcome{}) {
			t.Fatal("unexpected exchange", s, n, o)
		}
	}
}
