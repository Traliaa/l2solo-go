package interlude

import (
	"database/sql"
	"math"
	"testing"
)

func TestCharacterManaOnReentry(t *testing.T) {
	g := &Game{}
	g.classes = roster{0: {mp: 100}}
	for _, tc := range []struct {
		valid       bool
		saved, want float64
	}{{false, 0, 100}, {true, 0, 0}, {true, 18.75, 18.75}, {true, 115, 100}} {
		c := character{ObjectID: 1, CurrentMp: sql.NullFloat64{Valid: tc.valid, Float64: tc.saved}}
		s := &play{game: g, selected: &c}
		s.mp = 100
		s.restoreVitals()
		if !s.vitalsReady || float64(s.mp)+s.mpPart != tc.want {
			t.Fatal(tc, s.mp, s.mpPart)
		}
		// Empty UTF-16 name/account, ten integers following the two strings.
		list := g.classes.selectionWithBase([]character{c}, 0, nil, nil)
		chosen := g.classes.selected(c, 0, 0)
		want := tc.saved
		if !tc.valid {
			want = 100
		}
		for _, p := range []packet{list[5:], chosen[1:]} {
			if got := math.Float64frombits(le.Uint64(p[56:])); got != want {
				t.Fatal("selection", tc, got)
			}
		}
	}
}
