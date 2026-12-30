package interlude

import "testing"

func TestScoutMemoAndBook(t *testing.T) {
	for _, badge := range []int32{7246, 7247} {
		x := dwarfStep{q: 109, level: 66, items: map[int32]int32{}}
		x = orcEvent(t, x, 31553, "31553-01.htm", -1, 0)
		x.items[badge] = 1
		x = orcEvent(t, x, 31553, "31553-01.htm", -1, 1)
		x = orcEvent(t, x, 32015, "32015-02.htm", -1, 2)
		x = orcEvent(t, x, 32015, "32015-02.htm", -1, 2)
		if x.items[8083] != 1 {
			t.Fatal(x.items)
		}
		x = orcEvent(t, x, 31553, "31553-03.htm", -1, 3)
		x = orcEvent(t, x, 31554, "31554-02.htm", -1, -1)
		x = orcEvent(t, x, 31554, "31554-02.htm", -1, -1)
		if x.items[57] != 5168 || x.items[badge] != 1 || x.items[8083] != 0 {
			t.Fatal(x.items)
		}
	}
	x := dwarfStep{q: 110, level: 74, items: map[int32]int32{}}
	x = orcEvent(t, x, 31338, "31338-02.htm", -1, 0)
	x.level = 75
	x = orcEvent(t, x, 31338, "31338-02.htm", -1, 1)
	if x.items[8777] != 1 {
		t.Fatal(x.items)
	}
	delete(x.items, 8777)
	x = orcEvent(t, x, 32113, "32113-03.htm", -1, 1)
	x.items[8777] = 1
	x = orcEvent(t, x, 32113, "32113-03.htm", -1, -1)
	x = orcEvent(t, x, 32113, "32113-03.htm", -1, -1)
	if x.items[57] != 169380 || x.items[8777] != 0 {
		t.Fatal(x.items)
	}
}
