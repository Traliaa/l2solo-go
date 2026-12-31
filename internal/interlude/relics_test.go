package interlude

import (
	"slices"
	"testing"
)

func TestRelicExchangeAndExit(t *testing.T) {
	x := dwarfStep{q: 619, n: 31538, level: 73, action: "31538-03.htm", items: map[int32]int32{}, delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || x.page != "31538-02.htm" {
		t.Fatal(x)
	}
	x.level = 74
	x.resolve()
	if x.stage != 1 || !x.fullBag() || !dwarfClass(619, 53) {
		t.Fatal(x)
	}
	x.resolve()
	if x.page != "" || x.stage != 1 {
		t.Fatal("duplicate start", x)
	}
	x.action = "talk"
	x.resolve()
	if x.page != "31538-07.htm" {
		t.Fatal(x)
	}
	x.items[7075], x.items[7254] = 2, 999
	x.resolve()
	if x.page != "31538-06.htm" {
		t.Fatal(x)
	}
	x.action = "31538-09.htm"
	x.resolve()
	if len(x.delta) != 0 || x.page != "31538-06.htm" {
		t.Fatal(x)
	}
	for i, id := range []int32{6881, 6883, 6885, 6887, 6891, 6893, 6895, 6897, 6899, 7580} {
		x.items[7254] = 1000
		x.delta = map[int32]int32{}
		x.action = "talk"
		x.resolve()
		if x.page != "31538-04.htm" {
			t.Fatal(x)
		}
		x.action = "31538-09.htm"
		x.roll = func(n int) int {
			if n != 10 {
				t.Fatal(n)
			}
			return i
		}
		x.resolve()
		x.resolve()
		if x.stage != 1 || x.delta[id] != 1 || x.count(7254) != 0 || x.count(7075) != 2 || len(x.delta) != 2 {
			t.Fatal(id, x)
		}
	}
	for _, action := range []string{"abort", "31538-10.htm"} {
		x.stage, x.action = 1, action
		x.delta = map[int32]int32{}
		x.items[7256] = 1
		x.resolve()
		x.cleanup()
		if x.stage != 0 || x.count(7254) != 0 || x.count(7075) != 2 || x.count(7256) != 1 {
			t.Fatal(x)
		}
		x.action = "31538-03.htm"
		x.resolve()
		if x.stage != 1 {
			t.Fatal("cannot restart", x)
		}
	}
}

func TestRelicHuntBounds(t *testing.T) {
	for _, id := range []int32{18120, 18256, 21396, 21434, 21798, 21800} {
		if !relicMob(id) || relicMob(id-1) && relicMob(id+1) {
			t.Fatal(id)
		}
	}
	for _, id := range []int32{18119, 18257, 21395, 21435, 21797, 21801, 25346} {
		if relicMob(id) {
			t.Fatal(id)
		}
	}
	if !slices.Equal(relicDrops(29), []int32{7254, 7075}) || !slices.Equal(relicDrops(30), []int32{7254}) {
		t.Fatal("pass chance")
	}
}

func TestRelicPartyDraw(t *testing.T) {
	a, b := &participant{id: 1}, &participant{id: 2}
	s := &play{}
	s.actor = a
	a.rememberCollection(619, 1)
	if s.relicRecipient(nil).a != a {
		t.Fatal("solo")
	}
	group := &partyRoster{members: []*participant{b, a}}
	a.party.Store(group)
	b.party.Store(group)
	b.rememberCollection(619, 1)
	b.here.Store(&presence{point: point{x: 2000}})
	for i, want := range []*participant{a, a, a, b} {
		s.pathDraw = func(n int) int {
			if n != 4 {
				t.Fatal(n)
			}
			return i
		}
		if s.relicRecipient(group).a != want {
			t.Fatal(i)
		}
	}
	old := b.relics.Load()
	b.rememberCollection(619, 1)
	if b.relics.Load() != old {
		t.Fatal("exchange interrupted hunt")
	}
	b.rememberCollection(619, 0)
	a.rememberCollection(619, 0)
	if s.relicRecipient(group).a != nil {
		t.Fatal("cancelled member selected")
	}
	b.rememberCollection(619, 1)
	s.pathDraw = func(n int) int {
		if n != 1 {
			t.Fatal(n)
		}
		return 0
	}
	if c := s.relicRecipient(group); c.a != b || c.run == old {
		t.Fatal("stale run")
	}
	b.party.Store(nil)
	if s.relicRecipient(group).a != nil {
		t.Fatal("left party")
	}
}

func TestGhostOfAdventurerChoices(t *testing.T) {
	s, _ := peerPair(t)
	n := &npc{id: 707, data: &npcData{ID: 31538}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	s.game.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{14: {31538: true}, 619: {31538: true}}}
	s.journal[14] = 1
	s.target, s.pageSource, s.page = n.id, n, `<a action="bypass Script">`
	handled, err := s.dwarfDialog("Script")
	if err != nil || !handled || !hasBypass(s.page, "Script Q00014_WhereaboutsOfTheArchaeologist talk") || !hasBypass(s.page, "Script Q00619_RelicsOfTheOldEmpire talk") {
		t.Fatal(err, s.page)
	}
	if handled, _ := s.dwarfDialog("Script Q00619_RelicsOfTheOldEmpire 31538-09.htm"); handled {
		t.Fatal("exchange without offer")
	}
}
