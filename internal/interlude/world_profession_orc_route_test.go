package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The actual CT0 terrain is optional in CI. Check the original movement
// destinations and their rounded traces, not just waypoint proximity.
func TestOrcRaiderApproachCT0(t *testing.T) {
	root := os.Getenv("TEST_TRIO_PACK")
	if root == "" {
		t.Skip("requires local CT0 geodata")
	}
	r := &region{tiles: map[[2]int32]*region{}}
	for _, x := range []int32{18, 19} {
		tile, err := loadTile(filepath.Join(root, "data", "geodata", fmt.Sprintf("%d_%d.l2j", x, 14)))
		if err != nil {
			t.Fatal(err)
		}
		r.tiles[[2]int32{x, 14}] = tile
	}
	start := orcRaiderApproach[0]
	check := func(from, to point) point {
		t.Helper()
		if !r.canMoveToTarget(from, to, geoPolicy{}) {
			t.Fatal("illegal planned edge", from, to)
		}
		for _, next := range r.destinations(from, to) {
			path := r.segment(from, next)
			if len(path) == 0 || !r.huntSegmentOK(path) {
				t.Fatal("illegal movement trace", from, next)
			}
			from = next
		}
		if distance3(from, to) > 40 {
			t.Fatal("movement missed turn", from, to)
		}
		return from
	}
	from := start
	for _, at := range orcRaiderApproach[1:] {
		from = check(from, at)
	}
	if distance3(from, orcRaiderMentorLocation) > 220 || !r.canSeeTarget(from, orcRaiderMentorLocation) {
		t.Fatal("mentor not reachable", from)
	}
	from = start
	cursor := 0
	for i := 0; i < 80; i++ {
		if distance3(from, orcRaiderMentorLocation) <= 220 && r.canSeeTarget(from, orcRaiderMentorLocation) {
			return
		}
		at, next, ok := r.orcRaiderTurn(from, cursor)
		if !ok || next < cursor {
			t.Fatal("no forward turn", from, cursor)
		}
		from, cursor = check(from, at), next
	}
	t.Fatal("route exhausted", from)
}
