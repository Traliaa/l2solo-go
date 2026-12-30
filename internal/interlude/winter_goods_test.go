package interlude

import "testing"

func TestWinterGoods(t *testing.T) {
	for _, choice := range []string{"materials", "adena"} {
		x := dwarfStep{q: 116, race: 4, level: 29, items: map[int32]int32{1833: 40, 5589: 10, 1661: 9}}
		step := func(n int32, a string, stage int32) { t.Helper(); x = orcEvent(t, x, n, a, -1, stage) }
		step(30535, "30535-02.htm", 0)
		x.level, x.race = 30, 3
		step(30535, "30535-02.htm", 0)
		x.race = 4
		step(30535, "30535-02.htm", 1)
		step(30535, "talk", 1)
		if x.page != "30535-04.htm" || x.items[1833] != 40 || x.items[5589] != 10 {
			t.Fatal(x.items)
		}
		step(30535, "30535-05.htm", 1)
		x.items[1661] = 20
		step(30535, "talk", winterPaid)
		step(30535, "talk", winterPaid)
		if dwarfCond(116, x.stage) != 1 || x.items[1833] != 20 || x.items[5589] != 5 || x.items[1661] != 10 || x.page != "30535-03.htm" {
			t.Fatal(x.items)
		}
		step(32052, choice, winterPaid)
		step(30535, "30535-05.htm", 2)
		step(30535, "30535-05.htm", 2)
		if x.items[8098] != 1 {
			t.Fatal(x.items)
		}
		step(32052, "talk", 2)
		step(32052, "32052-01.htm", 2)
		step(32052, choice, -1)
		step(32052, "materials", -1)
		step(32052, "adena", -1)
		if x.items[8098] != 0 || choice == "materials" && (x.items[1463] != 1650 || x.items[57] != 0) || choice == "adena" && (x.items[57] != 16500 || x.items[1463] != 0) {
			t.Fatal(x.items)
		}
	}
	x := dwarfStep{q: 116, stage: 2, items: map[int32]int32{}}
	x = orcEvent(t, x, 32052, "adena", -1, 2)
	if x.items[57] != 0 {
		t.Fatal(x.items)
	}
	x.items[8098] = 1
	x = orcEvent(t, x, 0, "abort", -1, 0)
	if x.items[8098] != 0 {
		t.Fatal(x.items)
	}
}
