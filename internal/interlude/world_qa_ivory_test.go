package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQAIvoryFloor(t *testing.T) {
	_, s, _ := qaHolyHunter(t)
	landing := point{85391, 16228, -3640}
	below := point{85391, 16228, -5288}
	if qaIvoryFloor(landing) || !qaIvoryFloor(below) || s.qaCanApproachIvory(below, time.Now()) {
		t.Fatal("unprepared descent")
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = below.x, below.y, below.z
	if !s.qaCanApproachIvory(below, time.Now()) {
		t.Fatal("already hunting")
	}
	if _, ok := s.game.geo.qaIvoryTurn(below); ok {
		t.Fatal("lower floor mistaken for the bridge")
	}
}

// Optional one-tile probe with the operator's own CT0 geodata.
func TestQAIvoryBridge(t *testing.T) {
	dir := os.Getenv("QA_IVORY_GEODATA")
	if dir == "" {
		t.Skip("requires 22_18.l2j")
	}
	tile, err := loadTile(filepath.Join(dir, "22_18.l2j"))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{22, 18}: tile}}
	for _, start := range []point{{85391, 16228, -3640}, {85336, 16200, -3672}, {85391, 16228, -3667}, {85341, 16178, -3667}, {85441, 16278, -3667}} {
		from := start
		for k := 0; k < len(qaIvoryBridge) && !qaIvoryFloor(from); k++ {
			next, ok := geo.qaIvoryTurn(from)
			if !ok || next == from {
				t.Fatal("blocked", start, from)
			}
			from = next
		}
		if !qaIvoryFloor(from) {
			t.Fatal("no entry", start, from)
		}
	}
}
