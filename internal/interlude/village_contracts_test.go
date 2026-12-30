package interlude

import "testing"

func TestMercilessOrders(t *testing.T) {
	x := dwarfStep{q: 107, race: 3, class: 49, level: 12, items: map[int32]int32{}}
	for _, step := range []struct {
		id    int32
		event string
		next  int32
	}{
		{30568, "30568-03.htm", 1}, {27041, "kill", 1}, {30580, "talk", 2}, {27041, "kill", 3}, {30568, "30568-06.htm", 0},
		{30568, "30568-03.htm", 1}, {30580, "talk", 2}, {27041, "kill", 3}, {30568, "30568-07.htm", 4}, {27041, "kill", 5}, {30568, "30568-09.htm", 6}, {27041, "kill", 7}, {30568, "talk", -1}, {30568, "talk", -1},
	} {
		x = orcEvent(t, x, step.id, step.event, -1, step.next)
	}
	if x.items[1510] != 1 || x.items[5789] != 7000 || x.items[5790] != 0 || x.items[1835] != 0 || x.items[1557] != 0 {
		t.Fatal(x.items)
	}
}

func TestDiamondContracts(t *testing.T) {
	x := dwarfStep{q: 108, race: 4, class: 53, level: 10, items: map[int32]int32{}}
	x = orcEvent(t, x, 30523, "30523-03.htm", -1, 1)
	x = orcEvent(t, x, 30516, "talk", -1, 2)
	x = orcEvent(t, x, 30555, "30555-02.htm", -1, 3)
	x = orcEvent(t, x, 30529, "talk", -1, 4)
	x = orcEvent(t, x, 30526, "30526-02.htm", -1, 5)
	x = orcEvent(t, x, 20324, "kill", 60, 5)
	for range 9 {
		x = orcEvent(t, x, 20323, "kill", 79, 5)
	}
	if x.items[1564] != 9 || x.items[1565] != 9 {
		t.Fatal(x.items)
	}
	x = orcEvent(t, x, 20324, "kill", 59, 6)
	x = orcEvent(t, x, 30526, "talk", -1, 7)
	x = orcEvent(t, x, 30523, "talk", -1, 8)
	x = orcEvent(t, x, 30526, "talk", -1, 9)
	x = orcEvent(t, x, 30521, "talk", -1, 10)
	x = orcEvent(t, x, 30522, "talk", -1, 11)
	x = orcEvent(t, x, 20480, "kill", 20, 11)
	x = orcEvent(t, x, 20480, "kill", 19, 12)
	x = orcEvent(t, x, 30523, "talk", -1, -1)
	x = orcEvent(t, x, 30523, "talk", -1, -1)
	if x.items[1511] != 1 || x.items[1571] != 0 || x.items[1564] != 0 || x.items[1565] != 0 {
		t.Fatal(x.items)
	}
}
