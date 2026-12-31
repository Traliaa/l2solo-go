package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNorthernQuestPackModes(t *testing.T) {
	for _, flags := range [][2]bool{{}, {true, false}, {false, true}, {true, true}} {
		var p gamePack
		p.report.Warsmith, p.report.BountyHunter = flags[0], flags[1]
		if p.fullDwarfPack() != (flags[0] && flags[1]) {
			t.Fatal(flags)
		}
		if p.fullDwarfPack() {
			if err := p.loadDwarfQuests(t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "31371") && !strings.Contains(err.Error(), "31378") {
				t.Fatal("missing full pack support", err)
			}
			continue
		}
		for _, id := range []int32{112, 113, 114, 119, 120, 121, 619, 620} {
			root := t.TempDir()
			for _, q := range dwarfQuests {
				if q.id == id {
					if err := os.MkdirAll(filepath.Join(root, "data/scripts/quests", q.name), 0700); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := p.loadDwarfQuests(root, false); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("incomplete dwarf pages %d:", id)) {
				t.Fatal(flags, id, err)
			}
		}
	}
}
