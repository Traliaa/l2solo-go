package siegepreview

import (
	p "l2solo/internal/bots/population"
	"testing"
)

func TestGateBarrier(t *testing.T) {
	for _, kind := range []string{"outer", "wall"} {
		d := door{ID: 1, HP: 10, PDef: 10, Group: kind, Bounds: []float64{0, -1, 0, 10, 1, 100}}
		gate, err := d.barrier()
		if err != nil {
			t.Fatal(err)
		}
		m := CastleMap{Gates: []Barrier{gate}}
		b := &p.SiegeBattle{Doors: map[int64]p.SiegeStructure{1: {HP: 10}}}
		crosses := func(x, z float64, id int64) bool {
			return m.Blocks(b, Point{X: x, Y: -2, Z: z}, Point{X: x, Y: 2, Z: z}, id)
		}
		if !crosses(3, 90, 0) || crosses(3, 101, 0) || crosses(3, 90, 1) || crosses(10.5, 20, 0) != (kind == "outer") {
			t.Fatal(kind)
		}
		b.Doors[1] = p.SiegeStructure{Open: true}
		if crosses(3, 90, 0) {
			t.Fatal("stale barrier")
		}
	}
}

func TestRotatedLeaf(t *testing.T) {
	d := door{ID: 1, HP: 10, PDef: 10, Group: "outer", Bounds: []float64{-1, -1, 0, 11, 11, 100},
		Footprint: [][2]float64{{-1, 1}, {9, 11}, {11, 9}, {1, -1}}}
	g, err := d.barrier()
	if err != nil || !g.blocks(Point{X: 3, Y: 7}, Point{X: 7, Y: 3}) || g.blocks(Point{X: 3, Y: 7}, Point{X: 4, Y: 8}) {
		t.Fatal(g, err)
	}
}
