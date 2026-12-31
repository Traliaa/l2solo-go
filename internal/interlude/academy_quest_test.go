package interlude

import "testing"

func TestLeadAccess(t *testing.T) {
	for _, c := range []struct {
		level, other int32
		sponsor      bool
		page         string
	}{{18, 0, true, "30298-02.htm"}, {19, 0, false, "30298-02.htm"}, {19, 0, true, "30298-01.htm"}, {19, 1, true, "30298-02b.html"}, {19, -1, true, "30298-02a.htm"}} {
		x := dwarfStep{q: 118, n: 30298, level: c.level, oath: oathContext{sponsor: c.sponsor, other: c.other}, action: "talk"}
		x.resolve()
		if x.page != c.page {
			t.Fatal(x.page, c)
		}
		x.action = "30298-03.htm"
		x.resolve()
		if (x.stage == 1) != (c.page == "30298-01.htm") {
			t.Fatal(c, x.stage)
		}
	}
}

func TestLeadArmor(t *testing.T) {
	for i, choice := range []string{"30298-05d.html", "30298-05e.html", "30298-05f.html"} {
		items := map[int32]int32{}
		stage := int32(0)
		step := func(id int32, action string, sponsor, near bool, want int32) string {
			t.Helper()
			x := dwarfStep{q: 118, n: id, action: action, stage: stage, level: 19, oath: oathContext{sponsor: sponsor, near: near}, items: items, delta: map[int32]int32{}}
			x.resolve()
			if x.stage != want {
				t.Fatalf("%d %s: %d want %d", id, action, x.stage, want)
			}
			stage = x.stage
			if stage <= 0 {
				x.cleanup()
			}
			for item, d := range x.delta {
				items[item] += d
			}
			return x.page
		}
		step(30298, "30298-03.htm", true, false, 1)
		for j := range 9 {
			step(20919+int32(j%3), "kill", true, false, 1)
		}
		step(30298, choice, true, false, 1)
		step(20920, "kill", true, false, 2)
		stageWanted := int32(i + 3)
		step(30298, choice, true, false, stageWanted)
		if items[8062] != 0 || oathCrystals(stage) != []int32{922, 771, 771}[i] {
			t.Fatal(stage, items)
		}
		if step(30298, "talk", false, false, stageWanted) != []string{"30298-06a.html", "30298-06b.html", "30298-06c.html"}[i] {
			t.Fatal("absent mentor")
		}
		if step(30298, "talk", true, true, stageWanted) != "30298-07.html" {
			t.Fatal("present mentor")
		}
		// Restore the stage committed by the sponsor's transaction.
		stage = (stage-2)*100 + 6
		if dwarfCond(118, stage) != 6 || oathCrystals(stage) != 0 {
			t.Fatal(stage)
		}
		step(30298, "talk", true, true, stage+1)
		step(20927, "kill", true, false, stage)
		step(20927, "kill", false, true, stage)
		if items[8063] != 0 {
			t.Fatal(items)
		}
		for range 7 {
			step(20927, "kill", true, true, stage)
		}
		step(20927, "kill", true, true, stage+1)
		if dwarfCond(118, stage) != 8 {
			t.Fatal(stage)
		}
		step(30298, "talk", true, false, -1)
		step(30298, "talk", true, false, -1)
		if items[8063] != 0 || items[7850] != 1 {
			t.Fatal(items)
		}
		for j := range 9 {
			want := int32(0)
			if j/3 == i {
				want = 1
			}
			if items[7851+int32(j)] != want {
				t.Fatal(items)
			}
		}
	}
}
func TestLeadOfferIdentity(t *testing.T) {
	p := &participant{}
	p.rememberCollection(118, 3)
	prev := p.oath.Load()
	p.rememberCollection(118, 0)
	if prev == nil || p.oath.Load() != nil {
		t.Fatal("cancel")
	}
	p.rememberCollection(118, 3)
	if p.oath.Load() == prev {
		t.Fatal("stale sponsor page")
	}
	for _, bad := range []int32{6, 7, 8, 105, 109, 406} {
		if dwarfCond(118, bad) <= 8 {
			t.Fatal(bad)
		}
	}
}

func TestAcademyAdmission(t *testing.T) {
	for _, c := range []int32{0, 15, 19, 32, 45, 53, 54, 56} {
		if !academyEligible(c, 40) || academyEligible(c, 41) {
			t.Fatal(c)
		}
	}
	for _, c := range []int32{-1, 2, 5, 16, 20, 33, 46, 55, 57, 88, 118} {
		if academyEligible(c, 39) {
			t.Fatal(c)
		}
	}
}

func TestOathRecollect(t *testing.T) {
	for _, c := range []struct{ stage, mob, item, limit int32 }{{2, 20921, 8062, 10}, {208, 20927, 8063, 8}} {
		x := dwarfStep{q: 118, n: c.mob, stage: c.stage, action: "kill", items: map[int32]int32{c.item: c.limit - 1}, delta: map[int32]int32{}, oath: oathContext{sponsor: true, near: true}}
		x.resolve()
		x.resolve()
		if x.stage != c.stage || x.count(c.item) != c.limit {
			t.Fatal(x)
		}
	}
}
