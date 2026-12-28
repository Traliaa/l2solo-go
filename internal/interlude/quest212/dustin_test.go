package quest212

import "testing"

func TestDustinRoute(t *testing.T) {
	s, o := (Opening{Stage: 12, Articles: 20, SecondClassChange35: true}).Talk(30655, 35)
	if o.LoyaltyTears != 1 || s.Stage != 13 {
		t.Fatal(s, o)
	}
	talk := func(id int32, stage Stage, want Outcome) {
		t.Helper()
		next, out := s.Talk(id, 34)
		if next.Stage != stage || out != want || !next.SecondClassChange35 {
			t.Fatal(s, id, next, out, want)
		}
		s = next
	}
	talk(30116, 13, Outcome{Page: "30116-01.htm"})
	page := "30116-01.htm"
	for _, to := range []string{"30116-02.htm", "30116-03.htm", "30116-04.htm"} {
		n, o := s.DustinChoice(30116, page, to)
		if n != s || o != (Outcome{Page: to}) {
			t.Fatal(page, n, o)
		}
		page = o.Page
	}
	s, o = s.DustinChoice(30116, page, "30116-05.htm")
	if s.Stage != 14 || o != (Outcome{Page: "30116-05.htm", LoyaltyTears: -1}) {
		t.Fatal(s, o)
	}
	for i, want := range []Outcome{{Skulls: 1}, {Ribs: 1}, {Shins: 1}} {
		talk(30116, 14, Outcome{Page: "30116-06.htm"})
		talk(30311, 14, Outcome{})
		for _, k := range [][2]int32{{20270, 0}, {20269, 1}, {20271, 1}, {20270, -1}, {20270, 2}} {
			if n, o := s.Kill(k[0], 0, k[1]); n != s || o != (Outcome{}) {
				t.Fatal(i, k, n, o)
			}
		}
		s, o = s.Kill(20270, 0, 1)
		if o != want || s.Remains != (Remains{Skull: true, Ribs: i >= 1, Shin: i == 2}) {
			t.Fatal(i, s, o)
		}
	}
	if s.Stage != 15 {
		t.Fatal(s)
	}
	if n, o := s.Kill(20270, 0, 1); n != s || o != (Outcome{}) {
		t.Fatal(n, o)
	}
	talk(30116, 16, Outcome{Page: "30116-07.htm", Skulls: -1, Ribs: -1, Shins: -1, Urns: 1})
	if s.Remains != (Remains{}) {
		t.Fatal(s)
	}
	talk(30116, 16, Outcome{Page: "30116-09.htm"})
	talk(30311, 17, Outcome{Page: "30311-01.htm", Urns: -1, WindawoodLetters: 1})
	talk(30311, 17, Outcome{Page: "30311-02.htm"})
	talk(30116, 18, Outcome{Page: "30116-08.htm", WindawoodLetters: -1, DustinLetters: 1})
	talk(30116, 18, Outcome{Page: "30116-10.htm"})
	talk(30311, 18, Outcome{Page: "30311-02.htm"})
	talk(30109, 18, Outcome{})
	if s.Offer(4, 40) != "" {
		t.Fatal("final exchange unavailable")
	}
}

func TestDustinRefusals(t *testing.T) {
	for stage := Created; stage <= ReturnToHannavalt; stage++ {
		s := Opening{Stage: stage}
		if stage != 13 {
			if n, o := s.DustinChoice(30116, "30116-04.htm", "30116-05.htm"); n != s || o != (Outcome{}) {
				t.Fatal("stale", s, n, o)
			}
		}
		if stage != 14 {
			if n, o := s.Kill(20270, 0, 1); n != s || o != (Outcome{}) {
				t.Fatal(s, n, o)
			}
		}
		if stage < 13 || stage == 15 {
			if n, o := s.Talk(30116, 35); n != s || o != (Outcome{}) {
				t.Fatal("missing items", s, n, o)
			}
		}
	}
	s := Opening{Stage: 13}
	for _, page := range []string{"", "30116-01.htm", "30116-02.htm", "30116-03.htm", "30116-05.htm"} {
		if n, o := s.DustinChoice(30116, page, "30116-05.htm"); n != s || o != (Outcome{}) {
			t.Fatal(page, n, o)
		}
	}
	if n, o := s.DustinChoice(30311, "30116-04.htm", "30116-05.htm"); n != s || o != (Outcome{}) {
		t.Fatal(n, o)
	}
	if n, o := s.DustinChoice(30116, "30116-04.htm", "30116-01.htm"); n != s || o != (Outcome{}) {
		t.Fatal(n, o)
	}
	s = Opening{Stage: 14, Remains: Remains{Ribs: true}}
	s, o := s.Kill(20270, 0, 1)
	if o != (Outcome{Skulls: 1}) || !s.Remains.Ribs {
		t.Fatal(s, o)
	}
	s.Remains.Shin = true
	if n, o := s.Kill(20270, 0, 1); n != s || o != (Outcome{}) {
		t.Fatal(n, o)
	}
}
