package interlude

import "testing"

func TestElrokianProgress(t *testing.T) {
	x := dwarfStep{q: 111, level: 74, items: map[int32]int32{}}
	step := func(n int32, action string, stage int32) { t.Helper(); x = orcEvent(t, x, n, action, -1, stage) }
	step(32113, "32113-002.htm", 0)
	if x.page != "32113-000.htm" {
		t.Fatal(x.page)
	}
	x.level = 75
	step(32113, "32113-002.htm", 1)
	step(32115, "32115-006.htm", 1)
	step(32114, "talk", 2)
	step(32115, "32115-002.htm", 3)
	step(32113, "32113-009.htm", 4)
	step(32113, "32113-018.htm", 4)
	// Reopen from the completed collection stored by collectQuest.
	x.stage, x.items[8768] = 5, 50
	step(32113, "32113-018.htm", 6)
	if x.items[8768] != 0 || x.items[8769] != 1 {
		t.Fatal(x.items)
	}
	step(32116, "talk", 6)
	step(32116, "talk", 6)
	if x.items[8769] != 0 || x.page != "32116-001.htm" {
		t.Fatal(x.items, x.page)
	}
	step(32116, "32116-003.htm", 7)
	step(32116, "32116-005.htm", 8)
	step(32115, "32115-004.htm", 9)
	step(32115, "32115-006.htm", 10)
	step(32115, "talk", 10)
	x.stage = 11
	for i := int32(8770); i <= 8772; i++ {
		x.items[i] = 10
	}
	step(32115, "talk", 12)
	step(32115, "talk", 12)
	if x.items[8773] != 1 || x.items[8770]+x.items[8771]+x.items[8772] != 0 {
		t.Fatal(x.items)
	}
	step(32116, "32116-007.htm", -1)
	step(32116, "32116-007.htm", -1)
	if x.items[8763] != 1 || x.items[8764] != 100 || x.items[57] != 1022636 || x.items[8773] != 0 {
		t.Fatal(x.items)
	}
	x.stage, x.items[8773] = 12, 1
	step(32116, "abort", 0)
	if x.items[8773] != 0 || x.items[8763] != 1 {
		t.Fatal(x.items)
	}
}

func TestElrokianCollections(t *testing.T) {
	if len(elrokianDrops) != 16 {
		t.Fatal(len(elrokianDrops))
	}
	for id, d := range elrokianDrops {
		if d.limit(11) != 0 || d.item == 8768 && (d.limit(4) != 50 || d.limit(10) != 0) || d.item != 8768 && (d.limit(4) != 0 || d.limit(10) != 10) {
			t.Fatal(id, d)
		}
	}
	for i := range 3 {
		p := [3]int32{10, 10, 10}
		p[i]--
		if partsComplete(p) {
			t.Fatal(p)
		}
		p[i]++
		if !partsComplete(p) {
			t.Fatal(p)
		}
	}
	a, b := &participant{}, &participant{}
	r := &partyRoster{members: []*participant{a, b}}
	for _, m := range r.members {
		m.party.Store(r)
		m.here.Store(&presence{})
		m.rememberCollection(111, 4)
	}
	s := &play{}
	s.actor = a
	n := &npc{data: &npcData{ID: 22196}}
	for i, want := range []*participant{a, a, a, b} {
		s.pathDraw = func(limit int) int {
			if limit != 4 {
				t.Fatal(limit)
			}
			return i
		}
		c := s.weightedRecipient(n, func(p *participant) *sealRun { return p.elrokian.Load() })
		if c.a != want {
			t.Fatal(i)
		}
	}
	old := b.elrokian.Load()
	b.rememberCollection(111, 0)
	if b.elrokian.Load() != nil {
		t.Fatal("cancelled run still active")
	}
	b.rememberCollection(111, 4)
	if b.elrokian.Load() == old {
		t.Fatal("stale run reused")
	}
}
