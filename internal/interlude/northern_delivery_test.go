package interlude

import "testing"

func TestWalkOfFate(t *testing.T) {
	x := dwarfStep{q: 112, n: 30572, level: 19, action: "30572-02.htm", delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || x.page != "30572-00.htm" {
		t.Fatal(x)
	}
	x.level = 20
	x.resolve()
	if x.stage != 1 || len(x.delta) != 0 {
		t.Fatal(x)
	}
	x.action = "32017-02.htm"
	x.resolve()
	if x.stage != 1 || len(x.delta) != 0 {
		t.Fatal(x)
	}
	x.n = 32017
	x.resolve()
	x.resolve()
	if x.stage != -1 || x.delta[57] != 4665 || x.delta[956] != 1 || len(x.delta) != 2 {
		t.Fatal(x)
	}
}

func TestBeaconTower(t *testing.T) {
	x := dwarfStep{q: 113, n: 31979, level: 39, action: "31979-02.htm", delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || len(x.delta) > 0 {
		t.Fatal(x)
	}
	x.level = 40
	x.resolve()
	x.resolve()
	if x.stage != 1 || x.delta[8086] != 1 {
		t.Fatal(x)
	}
	for _, a := range []string{"abort", "32016-02.htm"} {
		y := dwarfStep{q: x.q, stage: x.stage, n: 32016, items: x.delta, action: a, delta: map[int32]int32{}}
		y.resolve()
		y.cleanup()
		if y.count(8086) != 0 || a == "abort" && (y.stage != 0 || y.count(57) != 0) || a != "abort" && (y.stage != -1 || y.count(57) != 21578) {
			t.Fatal(y)
		}
	}
}

func TestMoiraProfessionPriority(t *testing.T) {
	s, _ := peerPair(t)
	s.game.report.OrcPaths = true
	s.game.report.ShamanScavenger = true
	for _, v := range []struct {
		class, q, stage int32
		want            bool
	}{{44, 415, 19, false}, {44, 415, 20, true}, {49, 416, 12, true}, {49, 416, 21, true}, {49, 416, 0, false}} {
		s.selected.ClassID = v.class
		s.journal = journal{}
		s.journal[v.q] = v.stage
		if s.moiraProfession() != v.want {
			t.Fatal(v)
		}
	}
	s.selected.ClassID = 0
}
