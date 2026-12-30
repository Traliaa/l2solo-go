package interlude

import "testing"

func TestWinterTruth(t *testing.T) {
	x := dwarfStep{q: 115, level: 52, items: map[int32]int32{}}
	step := func(n int32, a string, stage int32) { t.Helper(); x = orcEvent(t, x, n, a, -1, stage) }
	step(32020, "32020-02.htm", 0)
	x.level = 53
	for _, cancel := range []string{"32020-06.htm", "32020-08a.htm", ""} {
		step(32020, "32020-02.htm", 1)
		step(32018, "talk", 2)
		step(32018, "talk", 2)
		if x.items[8079] != 1 {
			t.Fatal(x.items)
		}
		if cancel != "32020-06.htm" {
			step(32020, "32020-05.htm", 3)
		}
		if cancel != "" {
			step(32020, cancel, 0)
			if x.items[8079] != 0 {
				t.Fatal(x.items)
			}
		}
	}
	step(32020, "32020-07a.htm", 4)
	step(32020, "32020-12.htm", 5)
	step(32020, "talk", 6)
	step(32018, "32018-04.htm", 7)
	step(32078, "talk", 704)
	step(32079, "talk", 712)
	step(32021, "Sculpture-04.htm", 729)
	step(32021, "talk", 729)
	if x.page != "Sculpture-02.htm" || dwarfCond(115, x.stage) != 7 {
		t.Fatal(x.page)
	}
	step(32077, "talk", 729)
	if x.page != "Sculpture-06.htm" {
		t.Fatal(x.page)
	}
	step(32077, "Sculpture-04a.htm", 8)
	if x.spawn != 32019 || x.items[8081] != 0 {
		t.Fatal(x)
	}
	step(32022, "32022-02.htm", 9)
	if x.spawn != 32019 {
		t.Fatal(x)
	}
	step(32022, "32022-02.htm", 9)
	if x.spawn != 0 || x.items[8082] != 1 {
		t.Fatal(x)
	}
	step(32020, "32020-16.htm", 10)
	step(32020, "32020-18.htm", 11)
	if x.page != "32020-19.htm" {
		t.Fatal(x.page)
	}
	step(32079, "talk", 12)
	step(32020, "talk", -1)
	step(32020, "talk", -1)
	if x.items[57] != 60044 || x.items[8081] != 0 {
		t.Fatal(x.items)
	}
	// A pre-existing tablet takes the other Java reward branch.
	x = dwarfStep{q: 115, stage: 10, items: map[int32]int32{8081: 1}}
	step(32020, "32020-18.htm", -1)
	if x.xp != 493595 || x.sp != 40442 || x.items[57] != 115673 || x.items[8081] != 0 {
		t.Fatal(x)
	}
	step(32020, "32020-18.htm", -1)
	if x.items[57] != 115673 || x.xp != 0 {
		t.Fatal(x)
	}
}

func TestMisaNight(t *testing.T) {
	n := npc{forestPeriod: "night"}
	if n.inPeriod(false) || !n.inPeriod(true) {
		t.Fatal("Misa period")
	}
}
