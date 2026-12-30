package interlude

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServitorManaByLevel(t *testing.T) {
	for diff, want := range map[int32]float64{-2: 100, 0: 100, 5: 100, 6: 90, 7: 80, 8: 70, 9: 60, 10: 50, 11: 40, 12: 30, 13: 20, 14: 10, 15: 0, 16: 0} {
		if got := manaByLevel(100, 50+diff, 50); got != want {
			t.Fatal(diff, got, want)
		}
	}
}

func checkServitorRecovery(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	w := d.Attack
	for _, mode := range []string{"absent", "pet", "dead", "far", "lost", "replace", "ok", "cap"} {
		a := spellFixture(t, d, 1)
		a.pet = blessingPet()
		a.companion.expires = now.Add(time.Hour)
		a.companion.upkeep = a.companion.expires
		a.pet.pos = position(a.selected)
		a.pet.template.stats["org_hp"] = 2000
		a.pet.template.stats["org_mp"] = 300
		a.pet.template.npc.Level = w.magicLevel + 6
		a.companion.hp, a.companion.mp = 50, 10
		switch mode {
		case "absent":
			a.pet = petView{}
		case "pet":
			a.pet.template.summon = nil
		case "dead":
			a.pet.dead = true
		case "far":
			a.pet.pos.x += w.reach + 1
		case "cap":
			a.applyServitor(1346, now)
			a.companion.hp, a.companion.mp = 2399, 299
		}
		castShield(t, a, now)
		if mode == "absent" || mode == "pet" || mode == "dead" || mode == "far" {
			if len(a.pending) > 0 || a.mp != 500 {
				t.Fatal("invalid servitor", mode, d.ID)
			}
			continue
		}
		if len(a.pending) != 1 || a.mp != 500-w.initial {
			t.Fatal("launch", d.ID, mode, a.mp)
		}
		tickShield(t, a, a.pending[0].at)
		if len(a.pending) != 1 {
			t.Fatal("impact", d.ID)
		}
		if mode == "lost" {
			a.pet.pos.x += w.escape + 1
		}
		if mode == "replace" {
			a.pet.id++
		}
		tickShield(t, a, a.ready)
		if mode == "lost" || mode == "replace" {
			if a.companion.hp != 50 || a.companion.mp != 10 || a.mp != 500-w.initial {
				t.Fatal("interruption", mode)
			}
			continue
		}
		wantHP, wantMP := int32(50), int32(10)
		if d.ID == 1126 {
			switch w.rank {
			case 6:
				wantMP += 54
			case 34:
				wantMP += 122
			default:
				t.Fatal("recharge rank", w.rank)
			}
			if mode == "cap" {
				wantHP, wantMP = 2399, 300
			}
		} else {
			switch w.rank {
			case 12:
				wantHP += 361
			case 45:
				wantHP += 936
			default:
				t.Fatal("heal rank", w.rank)
			}
			stats, _, _ := a.attributes()
			wantHP += int32(math.Sqrt(2 * stats.magic))
			if mode == "cap" {
				wantHP, wantMP = 2400, 299
			}
		}
		if a.mp != 500-w.initial-w.cost || a.companion.hp != wantHP || a.companion.mp != wantMP || a.visible[29].hp != 10000 {
			t.Fatal(d.ID, mode, a.mp, a.companion.hp, a.companion.mp, w.heal)
		}
	}
}

func TestServitorRecoveryPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 0.1.27 pack")
	}
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/01100-01199.xml"), &batch); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, d := range batch.Skills {
		if !servitorRecovery(d.ID) {
			continue
		}
		top, amount := int32(34), 136.
		if d.ID == 1127 {
			top, amount = 45, 936
		}
		for rank := int32(1); rank <= top; rank++ {
			w, err := d.resolveAttack(rank)
			if err != nil {
				t.Fatal(err)
			}
			count++
			if rank == top {
				if w.heal != amount || w.magicLevel != 74 {
					t.Fatal(d.ID, w)
				}
				d.Attack = w
				d.DisplayLevel = rank
				checkServitorRecovery(t, d)
			}
		}
	}
	if count != 79 {
		t.Fatal(count)
	}
}

func TestServitorHealShots(t *testing.T) {
	var a play
	a.pet = blessingPet()
	a.pet.template.stats["org_hp"] = 3000
	w := attackSkill{id: 1127, heal: 936, cost: 80, healShotCost: 96}
	for shot, expected := range map[float64]int32{1: 1046, 2: 1142, 4: 1280} {
		a.companion.hp = 100
		a.recoverServitor(&w, time.Now(), 50, shot)
		if a.companion.hp != expected {
			t.Fatal(shot, a.companion.hp, expected)
		}
	}
}
