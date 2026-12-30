package interlude

import (
	"strings"
	"testing"
)

func TestDarkVillageGraph(t *testing.T) {
	for id, d := range darkVillage {
		pages := map[string]bool{}
		for _, edge := range strings.Fields(d.graph) {
			pages[strings.Split(edge, ">")[0]] = true
		}
		for _, edge := range strings.Fields(d.graph) {
			for _, page := range strings.Split(edge, ">") {
				if !pages[page] {
					t.Fatal(id, page)
				}
			}
		}
	}
}

func TestDarkVillageStories(t *testing.T) {
	for _, tc := range []struct {
		q, n, stage, next, item int32
		event                   string
	}{
		{3, 30141, 0, 1, 0, "30141-03.htm"}, {3, 30141, 2, -1, 956, "talk"},
		{8, 30144, 2, 3, 0, "30144-02.htm"}, {8, 30134, 3, -1, 7559, "30134-06.htm"},
		{103, 30307, 8, -1, 975, "talk"}, {106, 30358, 4, -1, 989, "talk"},
	} {
		x := dwarfStep{q: tc.q, n: tc.n, stage: tc.stage, race: 2, class: 38, level: 16, action: tc.event, items: map[int32]int32{1081: 1, 1082: 1, 1083: 1, 974: 1, 988: 1}, delta: map[int32]int32{}}
		x.resolve()
		if x.stage != tc.next || tc.item != 0 && x.delta[tc.item] != 1 {
			t.Fatal(tc, x)
		}
		x.delta = map[int32]int32{}
		x.resolve()
		if len(x.delta) > 0 {
			t.Fatal("replay", tc, x.delta)
		}
	}
}

func TestHarneRepeatTalkAfterHandIn(t *testing.T) {
	handIn := dwarfStep{q: 8, n: 30144, stage: 2, action: "30144-02.htm", items: map[int32]int32{7573: 1}, delta: map[int32]int32{}}
	handIn.resolve()
	if handIn.stage != 3 || handIn.delta[7573] != -1 {
		t.Fatal(handIn)
	}
	for _, remaining := range []int32{0, 1} {
		repeat := dwarfStep{q: 8, n: 30144, stage: handIn.stage, action: "talk", items: map[int32]int32{7573: remaining}, delta: map[int32]int32{}}
		repeat.resolve()
		if repeat.stage != 3 || repeat.page != "30144-02.htm" || len(repeat.delta) != 0 || repeat.count(7573) != remaining || repeat.xp != 0 || repeat.sp != 0 {
			t.Fatal(repeat)
		}
	}
}
