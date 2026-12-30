package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Recreate each step from the persisted stage and inventory alone.
func orcEvent(t *testing.T, prev dwarfStep, n int32, action string, draw int, stage int32) dwarfStep {
	t.Helper()
	x := dwarfStep{q: prev.q, level: prev.level, class: prev.class, race: prev.race, stage: prev.stage, items: prev.items, noviceAwards: prev.noviceAwards, n: n, action: action, delta: map[int32]int32{}, roll: func(limit int) int {
		if draw < 0 || draw >= limit {
			t.Fatalf("unexpected roll %d/%d", draw, limit)
		}
		return draw
	}}
	x.resolve()
	if x.stage != stage {
		t.Fatalf("quest %d event %d %s stage %d want %d", x.q, n, action, x.stage, stage)
	}
	if x.stage <= 0 {
		x.cleanup()
	}
	for id, d := range x.delta {
		x.items[id] += d
		if x.items[id] < 0 {
			t.Fatal(id)
		}
	}
	return x
}

func TestKendellOrders(t *testing.T) {
	for i := range 4 {
		x := dwarfStep{q: 105, level: 10, race: 1, class: 18, items: map[int32]int32{}}
		if i%2 == 1 {
			x.class = 25
		}
		x = orcEvent(t, x, 30218, "30218-03.htm", i, 1)
		x = orcEvent(t, x, 30218, "30218-04.htm", -1, 1)
		x = orcEvent(t, x, 27059+int32((i+1)%4), "kill", -1, 1)
		x = orcEvent(t, x, 27059+int32(i), "kill", -1, 2)
		if x.items[1844] != 1 {
			t.Fatal(i)
		}
		x = orcEvent(t, x, 30218, "talk", i, 3)
		if x.items[1844] != 0 || x.items[1836+int32(i)] != 0 {
			t.Fatal(i)
		}
		x = orcEvent(t, x, 27066, "kill", -1, 3)
		x = orcEvent(t, x, []int32{27064, 27065, 27067, 27068}[i], "kill", -1, 4)
		x = orcEvent(t, x, 30218, "talk", -1, -1)
		x = orcEvent(t, x, 30218, "talk", -1, -1)
		if x.items[[]int32{981, 754}[i%2]] != 1 || x.items[1845] != 0 || x.items[1060] != 100 || x.items[1835]+x.items[2509] != 0 || x.items[5789]+x.items[5790] != []int32{7000, 3000}[i%2] {
			t.Fatal(x.items)
		}
	}
}
func TestKartiaScroll(t *testing.T) {
	x := dwarfStep{q: 106, race: 2, class: 38, level: 9, items: map[int32]int32{}, noviceAwards: 2}
	x = orcEvent(t, x, 30358, "30358-05.htm", -1, 0)
	x.level = 10
	x = orcEvent(t, x, 30358, "30358-04.htm", -1, 0)
	x = orcEvent(t, x, 30358, "30358-05.htm", -1, 1)
	x = orcEvent(t, x, 30133, "talk", -1, 2)
	x = orcEvent(t, x, 27070, "kill", 20, 2)
	if x.items[986] != 0 {
		t.Fatal("20 should miss")
	}
	x = orcEvent(t, x, 27070, "kill", 19, 2)
	if x.items[986] != 1 || x.items[987] != 0 {
		t.Fatal(x.items)
	}
	x = orcEvent(t, x, 27070, "kill", 0, 3)
	x = orcEvent(t, x, 30133, "talk", -1, 4)
	if x.items[988] != 1 || x.items[985]+x.items[986]+x.items[987] != 0 {
		t.Fatal(x.items)
	}
	x = orcEvent(t, x, 30358, "talk", -1, -1)
	x = orcEvent(t, x, 30358, "talk", -1, -1)
	if x.items[988] != 0 || x.items[989] != 1 || x.items[2509] != 500 || x.items[5790] != 0 || x.items[4416] != 10 {
		t.Fatal(x.items)
	}
}

func TestVillagePackWithoutSecondClasses(t *testing.T) {
	for _, flags := range [][2]bool{{false, false}, {true, false}, {false, true}} {
		root := t.TempDir()
		p := gamePack{}
		p.report.Warsmith, p.report.BountyHunter = flags[0], flags[1]
		err := p.loadDwarfQuests(root, false)
		if p.report.Warsmith {
			if err == nil || !strings.Contains(err.Error(), "missing Warsmith trial 216") || p.dwarves != nil {
				t.Fatal("enabled Warsmith without any trials", err)
			}
		} else if err != nil || p.dwarves != nil {
			t.Fatal(flags, err)
		}
		for _, q := range dwarfQuests {
			if !villageWeapon(q.id) {
				continue
			}
			dir := filepath.Join(root, "data", "scripts", "quests", q.name)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := p.loadDwarfQuests(root, false); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("incomplete dwarf pages %d:", q.id)) {
				t.Fatal(flags, q.id, err)
			}
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
		}
	}
}
