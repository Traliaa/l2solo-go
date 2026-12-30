package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkSecondPhysical(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	a := spellFixture(t, d, 2)
	n := a.visible[29]
	n.data.Stats.Defence.Physical = 100
	now := time.Now()
	if d.ID != 412 {
		castShield(t, a, now)
		if len(a.pending) > 0 || a.mp != 500 {
			t.Fatal("gear bypass", d.ID)
		}
		if d.ID == 92 {
			equipControl(a, d.ID)
		} else {
			equipTestWeapon(a, itemDef{weaponType: "DAGGER", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		}
	}
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("cast", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if err := a.elementImpact(h, now, func(k int) int {
			if k == 100 {
				return 0
			}
			return k / 2
		}); err != nil {
			t.Fatal(err)
		}
	}
	other := a.visible[30]
	if len(other.curses) != 0 || other.hp != 10000 || a.mp != 500-w.cost || len(n.curses) != 1 {
		t.Fatal("target or cost", d.ID, n.curses, a.mp)
	}
	switch d.ID {
	case 92:
		if n.hp != 10000 || n.curses["STUN"].until != now.Add(9*time.Second) || w.activation != 80 || w.levelBonus != 2 {
			t.Fatal("shield stun")
		}
	case 223:
		hp := n.hp
		if hp >= 10000 || w.curse.value != 102 || w.curse.period != 3330*time.Millisecond {
			t.Fatal("sting", hp, w.curse)
		}
		n.tickCurses(now.Add(3329 * time.Millisecond))
		if n.hp != hp {
			t.Fatal("early bleed")
		}
		n.tickCurses(now.Add(3330 * time.Millisecond))
		n.tickCurses(now.Add(3330 * time.Millisecond))
		if n.hp != hp-340 || n.fraction < .3399 || n.fraction > .3401 {
			t.Fatal("bleed", hp, n.hp)
		}
		n.hp = 2
		n.tickCurses(now.Add(20 * time.Second))
		if n.hp != 1 {
			t.Fatal("lethal bleed")
		}
	case 412:
		if n.hp != 10000 || n.accuracyPenalty() != 12 || w.dotEffect(now).amount != -12 {
			t.Fatal("sand bomb", n.accuracyPenalty())
		}
	}
	n.tickCurses(now.Add(w.curse.life))
	if len(n.curses) != 0 {
		t.Fatal("expiry", d.ID)
	}
}

func TestSecondPhysicalPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 0.1.27 pack")
	}
	for id, maxRank := range map[int32]int32{30: 37, 92: 52, 223: 49, 263: 37, 412: 10} {
		lo := id / 100 * 100
		var batch struct {
			Skills []skillDefinition `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &batch); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, d := range batch.Skills {
			if d.ID != id {
				continue
			}
			found = true
			for rank := int32(1); rank <= maxRank; rank++ {
				w, err := d.resolveAttack(rank)
				if err != nil {
					t.Fatalf("%d/%d: %v", id, rank, err)
				}
				if rank != maxRank {
					continue
				}
				d.DisplayLevel = rank
				d.Attack = w
				if id == 30 || id == 263 {
					checkStrike(t, d)
				} else {
					checkSecondPhysical(t, d)
				}
				for _, start := range []int32{101, 141} {
					prev := rank
					for step := start; step < start+30; step++ {
						a := *w
						if err := d.applyRank(&a, summonSpec{Rank: step, Base: rank, Previous: prev}); err != nil {
							t.Fatal(err)
						}
						if a.rank != step || a.magicLevel < 76 || w.curse != nil && a.curse.value != w.curse.value {
							t.Fatal("route", id, step)
						}
						prev = step
					}
				}
			}
		}
		if !found {
			t.Fatal("missing", id)
		}
	}
}
