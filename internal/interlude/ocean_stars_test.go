package interlude

import "testing"

func TestOceanStars(t *testing.T) {
	for _, killer := range []bool{false, true} {
		x := dwarfStep{q: 117, level: 38, items: map[int32]int32{}}
		step := func(id int32, a string, next int32) { t.Helper(); x = orcEvent(t, x, id, a, -1, next) }
		step(32053, "32053-02.htm", 0)
		x.level = 39
		step(32053, "32053-02.htm", 1)
		step(32055, "32055-02.htm", 2)
		step(32052, "32052-02.htm", 3)
		step(32053, "32053-04.htm", 4)
		step(32076, "32076-02.htm", 5)
		step(32076, "32076-02.htm", 5)
		if x.items[8488] != 1 {
			t.Fatal(x.items)
		}
		step(32053, "32053-06.htm", 6)
		step(32052, "32052-04.htm", 7)
		step(32052, "32052-06.htm", 7)
		x.stage = 8
		if killer {
			x.items[8495] = 1
		}
		step(32052, "32052-06.htm", 9)
		step(32055, "32055-04.htm", 10)
		step(32054, "32054-02.htm", 10)
		step(32054, "32054-03.htm", -1)
		if x.xp != 63591 || x.items[8495] != 0 || x.items[8488] != 0 {
			t.Fatal(x)
		}
		step(32054, "32054-03.htm", -1)
		if x.xp != 0 {
			t.Fatal("repeat XP")
		}
	}
}
func TestOceanPartyEligibility(t *testing.T) {
	a, b := &participant{}, &participant{}
	r := &partyRoster{members: []*participant{a, b}}
	for _, p := range r.members {
		p.party.Store(r)
		p.here.Store(&presence{})
		p.rememberCollection(117, 7)
	}
	s := &play{}
	s.actor = a
	n := &npc{data: &npcData{ID: 22023}}
	pick := func(i, limit int) *participant {
		s.pathDraw = func(size int) int {
			if size != limit {
				t.Fatalf("pool %d", size)
			}
			return i
		}
		return s.weightedRecipient(n, func(p *participant) *sealRun { return p.ocean.Load() }).a
	}
	if pick(2, 4) != a || pick(3, 4) != b {
		t.Fatal("wrong weights")
	}
	a.rememberCollection(117, 8)
	if pick(0, 1) != b {
		t.Fatal("wrong stage")
	}
	b.here.Store(&presence{point: point{2000, 0, 0}})
	if pick(0, 1) != nil {
		t.Fatal("range")
	}
	b.rememberCollection(117, 0)
	if b.ocean.Load() != nil {
		t.Fatal("cancel")
	}
}
