package siegepreview

import (
	"slices"
	"testing"
)

// A full-roster result aliases e.all. Subsequent local queries must not
// overwrite it, even if a guard or fighter changes cells between decisions.
func TestTargetScratchTransitions(t *testing.T) {
	w := battleCrowd(100)
	e, err := w.encounter(1001, ground{})
	if err != nil {
		t.Fatal(err)
	}
	order := slices.Clone(e.all)
	for _, c := range order {
		c.Actor.Position = Point{X: float64(c.id % 10)}
	}
	e.indexCombat()
	first := order[0]
	first.Aggressor, first.HitAt = order[10].id, e.at
	if e.pickTarget(first, false) == nil {
		t.Fatal("missing rival")
	}
	if len(e.targetScratch) != 0 {
		t.Fatal("full roster cached for reuse")
	}
	for i, c := range order {
		e.place(c, Point{X: float64((i/20)*4096 + i%10)})
	}
	for _, c := range order {
		// Compare a reused scan with an independent full scan and fresh history.
		want := &encounter{all: order, world: e.world, at: e.at, byID: e.byID, geo: e.geo}
		if got, ref := e.pickTarget(c, false), want.pickTarget(c, false); got != ref || got == nil {
			t.Fatalf("target mismatch for %d", c.id)
		}
		if !slices.Equal(e.all, order) {
			t.Fatal("scan changed roster order")
		}
	}
	if len(e.targetScratch) != 20 || len(e.recentAttackers) != 0 {
		t.Fatal("stale scan state")
	}
}

func BenchmarkSiege5000(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; {
		b.StopTimer()
		w := battleCrowd(5000)
		b.StartTimer()
		for j := 0; j < 65 && i < b.N; j++ {
			r, err := w.Step(0, int64(1001+j*1000), ground{})
			if err != nil || len(r.Combat) != 5000 || r.AI.Scans != 5000 || r.AI.Deferred != 0 {
				b.Fatal(err, len(r.Combat), r.AI)
			}
			i++
		}
	}
}
