package interlude

import (
	"context"
	"errors"
	"testing"

	"l2solo/internal/storage"
)

func TestGobletsToLastPrince(t *testing.T) {
	x := dwarfStep{q: 620, n: 31453, level: 73, action: "31453-13.htm", items: map[int32]int32{}, delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || x.page != "31453-12.htm" {
		t.Fatal(x)
	}
	x.level = 74
	x.resolve()
	if x.stage != 1 {
		t.Fatal(x)
	}
	x.action = "31453-16.htm"
	for i, boss := range []int32{25346, 25342, 25339, 25349} {
		x.resolve()
		if x.page != "31453-14.htm" || x.stage != 1 || len(x.delta) != 0 {
			t.Fatal(x)
		}
		id := sepulcherGoblet(boss)
		if id != 7256+int32(i) {
			t.Fatal(boss, id)
		}
		x.items[id] = 1
	}
	x.action = "talk"
	x.resolve()
	if x.page != "31453-15.htm" {
		t.Fatal(x)
	}
	x.action = "31453-16.htm"
	x.resolve()
	if x.stage != 2 || x.delta[7262] != 1 {
		t.Fatal(x)
	}
	for id := int32(7256); id <= 7259; id++ {
		if x.count(id) != 0 {
			t.Fatal(id, x)
		}
	}
	// Reload only committed state, then replay the previous exchange.
	y := dwarfStep{q: 620, n: 31453, stage: 2, action: x.action, items: map[int32]int32{7262: x.count(7262), 7261: 1, 7255: 2, 7254: 5}, delta: map[int32]int32{}}
	y.resolve()
	if y.stage != 2 || len(y.delta) != 0 {
		t.Fatal(y)
	}
	y.action = "31453-18.htm"
	y.resolve()
	y.cleanup()
	if y.stage != 0 || y.count(7262) != 1 || y.count(7254) != 5 || y.count(7261) != 0 || y.count(7255) != 0 {
		t.Fatal(y)
	}
	prince := dwarfStep{q: 119, n: 31453, level: 74, items: map[int32]int32{7262: y.count(7262)}, action: "31453-04.htm"}
	prince.resolve()
	if prince.stage != 1 {
		t.Fatal(prince)
	}
}

func TestGobletEligibilityAndAbort(t *testing.T) {
	if sepulcherGoblet(18256) != 0 || canReceiveGoblet(0, 7256, nil) || canReceiveGoblet(-1, 7256, nil) {
		t.Fatal("unqualified grant")
	}
	for _, stage := range []int32{1, 2} {
		if !canReceiveGoblet(stage, 7256, []storage.InterludeItem{{ItemID: 7257}}) {
			t.Fatal(stage)
		}
		for _, id := range []int32{7256, 7262} {
			if canReceiveGoblet(stage, 7256, []storage.InterludeItem{{ItemID: id}}) {
				t.Fatal(stage, id)
			}
		}
	}
	x := dwarfStep{q: 620, n: 31453, stage: 1, action: "abort", items: map[int32]int32{7256: 1, 7259: 1, 7262: 1, 7075: 1}, delta: map[int32]int32{}}
	x.resolve()
	x.cleanup()
	if x.stage != 0 || len(x.delta) != 2 || !x.has(7262, 7075) {
		t.Fatal(x)
	}
}

func TestGobletPartyRange(t *testing.T) {
	a, b := &participant{id: 1}, &participant{id: 2}
	g := &partyRoster{members: []*participant{a, b}}
	a.party.Store(g)
	b.party.Store(g)
	b.here.Store(&presence{point: point{z: 1500}})
	if !gobletMember(a, b, g, point{}) {
		t.Fatal("edge")
	}
	b.here.Store(&presence{point: point{z: 1501}})
	if gobletMember(a, b, g, point{}) {
		t.Fatal("different floor")
	}
	b.here.Store(&presence{})
	b.party.Store(nil)
	if gobletMember(a, b, g, point{}) || gobletMember(a, b, nil, point{}) {
		t.Fatal("left party")
	}
}

func TestNamelessSpiritChoices(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	n := &npc{id: 707, data: &npcData{ID: 31453}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	s.game.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{119: {31453: true}, 620: {31453: true}}}
	s.target, s.pageSource, s.page = n.id, n, `<a action="bypass Script">`
	handled, err := s.dwarfDialog("Script")
	if err != nil || !handled || !hasBypass(s.page, "Script Q00620_FourGoblets talk") || !hasBypass(s.page, "Script Q00119_LastImperialPrince talk") {
		t.Fatal(err, s.page)
	}
	if handled, _ := s.dwarfDialog("Script Q00620_FourGoblets 31453-16.htm"); handled {
		t.Fatal("exchange outside dialog")
	}
}

func TestGobletBatchAtomicFailure(t *testing.T) {
	a, b, c := &participant{id: 1}, &participant{id: 2}, &participant{id: 3}
	members := []*participant{c, b, a, b}
	for _, fail := range []bool{false, true} {
		calls := int32(0)
		got, err := gobletBatch(t.Context(), members, func(p *participant) (bool, error) {
			calls++
			if p.id != calls {
				t.Fatal("lock order", p.id, calls)
			}
			if fail && p == c {
				return false, context.DeadlineExceeded
			}
			return p != b, nil
		})
		if calls != 3 || members[0] != c {
			t.Fatal(calls)
		}
		if fail {
			if !errors.Is(err, context.DeadlineExceeded) || len(got) != 0 {
				t.Fatal(got, err)
			}
		} else if err != nil || len(got) != 2 || got[0] != a || got[1] != c {
			t.Fatal(got, err)
		}
	}
}
