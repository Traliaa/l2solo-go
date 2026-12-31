package interlude

import (
	"testing"
	"time"
)

func TestTownWalkPairs(t *testing.T) {
	r := townRoutes{}
	for _, pair := range [][2]int32{{30828, 31204}, {30731, 31202}, {30827, 31203}, {31608, 31609}, {31701, 31703}, {31702, 31704}, {30831, 31207}, {31067, 31209}, {30830, 31206}, {31309, 31266}, {31592, 31593}} {
		if r.walker(pair[0], point{}) != nil || r.walker(pair[1], point{}) == nil {
			t.Fatal(pair)
		}
	}
	a := point{100, 100, 0}
	r[townStart{32070, a}] = []townStop{{X: 120, Y: 100, Delay: 5, Run: true}, {X: 160, Y: 100, Run: true}}
	if r.walker(32072, a) != nil || r.walker(32070, point{100, 100, 1}) != nil {
		t.Fatal("route must match ID and original XYZ")
	}
	n := &npc{point: a, data: &npcData{}, walkTown: r.walker(32070, a)}
	n.data.Stats.Run.Speed = 40
	g := &region{tiles: map[[2]int32]*region{{20, 18}: {data: []byte{0, 0, 0}}}}
	now := time.Unix(1, 0)
	for _, tc := range [][2]int{{0, 100}, {500, 120}, {5500, 120}, {6000, 140}, {6000, 140}, {6500, 160}, {7000, 140}, {7500, 120}} {
		n.stepTown(g, now.Add(time.Duration(tc[0])*time.Millisecond))
		if n.location().x != int32(tc[1]) || n.point != a {
			t.Fatal(tc, n.location())
		}
	}
}
