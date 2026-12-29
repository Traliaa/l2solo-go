package interlude

import (
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkPhysicalArea(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	w := d.Attack
	weapon := map[int32]string{24: "BOW", 361: "POLE", 84: "DUAL", 408: "DUAL"}[d.ID]
	cost := map[int32]int32{24: 125, 361: 53, 84: 38, 407: 83, 408: 83}[d.ID]
	power := map[int32]int32{24: 350, 361: 2072, 84: 1, 407: 229, 408: 229}[d.ID]
	if w == nil || w.cost != cost || w.power != power {
		t.Fatal("rank one", d.ID, w)
	}
	for _, success := range []bool{false, true} {
		a := spellFixture(t, d, 3)
		cls := a.game.classes[0]
		cls.radius[a.selected.Sex] = 8
		a.game.classes[0] = cls
		a.health = 1000
		a.shots.loaded[1] = 1835
		use := func() {
			if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
				t.Fatal(err)
			}
		}
		equip := func(kind string) {
			equipTestWeapon(a, itemDef{weaponType: kind, bow: kind == "BOW", stats: map[string]int32{"pAtk": 55, "pAtkSpd": 325}})
		}
		equip("SWORD")
		if weapon != "" {
			use()
			if len(a.pending) > 0 || a.mp != 500 || a.shots.loaded[1] == 0 {
				t.Fatal("wrong weapon", d.ID)
			}
			equip(weapon)
		}
		if d.ID == 361 {
			a.health = 507
			use()
			if len(a.pending) > 0 || a.mp != 500 {
				t.Fatal("lethal cost")
			}
			a.health = 1000
		}
		for id, n := range a.visible {
			n.data.Stats.Defence.Physical = 200
			n.data.Level = w.magicLevel
			n.data.Stats.Int = 30
			n.victim = a.actor
			if rangedArea(d.ID) {
				n.y = a.selected.PosY + 480
			}
			if id != 29 {
				if !rangedArea(d.ID) {
					n.y = a.selected.PosY
				}
				n.y += w.area + id - 30
			}
		}
		use()
		if len(a.pending) != 1 || len(a.pending[0].targets) != 2 {
			t.Fatal("targets", d.ID, len(a.pending))
		}
		var at time.Time
		for range 2 {
			if len(a.pending) != 1 {
				t.Fatal("launch")
			}
			h := a.pending[0]
			a.pending = nil
			at = h.at
			if err := a.elementImpact(h, at, func(k int) int {
				if k == 100 {
					if success {
						return 0
					}
					return 99
				}
				return k / 2
			}); err != nil {
				t.Fatal(err)
			}
		}
		if a.mp != 500-cost || a.shots.loaded[1] != 0 || a.health != 1000-float64(w.hpCost) {
			t.Fatal("cost", d.ID, a.mp, a.health)
		}
		for id, n := range a.visible {
			if id == 31 {
				if n.hp != 10000 || len(n.hate) != 0 {
					t.Fatal("outside")
				}
				continue
			}
			if n.hp >= 10000 || n.hate[a.actor] == 0 {
				t.Fatal("no damage", id, d.ID)
			}
			if !success || d.ID == 24 {
				if len(n.curses) > 0 || n.victim == nil {
					t.Fatal("unexpected effect")
				}
				continue
			}
			switch d.ID {
			case 361:
				if n.victim != nil || n.spellDefence(at) != .7 || n.stunDefence(at) != .7 || n.spellDefence(at.Add(9*time.Second)) != 1 {
					t.Fatal("shock blast")
				}
			case 84:
				before := n.hp
				n.tickCurses(at.Add(3330 * time.Millisecond))
				if before-n.hp != 379 {
					t.Fatal("poison", before-n.hp)
				}
			case 407:
				for _, k := range []string{"SPEED_DOWN", "ATTACK_TIME_UP", "vortexCast"} {
					if n.curseFactor(k) != .9 {
						t.Fatal(k)
					}
				}
			case 408:
				if n.attackPower(100, at) != 90 || n.curseFactor("MA_DOWN") != .9 {
					t.Fatal("attack down")
				}
			}
			n.tickCurses(at.Add(30 * time.Second))
			if len(n.curses) != 0 {
				t.Fatal("expired", d.ID)
			}
		}
	}
}

// Npc.getSecondaryWeaponItem returns Weapon or null. Neither passes
// Formulas.calcShldUse's Armor check, even for an apparent shield.
func TestNpcShieldCT0(t *testing.T) {
	for _, gear := range []string{"", "<equipment lhand=\"18\"/>", "<equipment lhand=\"945\"/>"} {
		var d npcData
		if err := xml.Unmarshal([]byte("<npc>"+gear+"</npc>"), &d); err != nil {
			t.Fatal(err)
		}
		a := spellFixture(t, skillDefinition{}, 1)
		n := a.visible[29]
		d.Type = "Monster"
		d.Level = 11
		d.Stats.Defence.Physical = 76
		n.data = &d
		n.x = a.selected.PosX - 20
		n.y = a.selected.PosY
		draws := 0
		err := a.areaStrike(n, template{attack: 50}, &attackSkill{id: 245, power: 90}, time.Now(), false, func(k int) int {
			draws++
			if k != 1 {
				t.Fatal("unexpected shield roll", k)
			}
			return 0
		})
		if err != nil || draws != 2 || n.hp != 9860 {
			t.Fatal(gear, n.hp, err)
		}
	}
}

func TestAreaAttackSnapshot(t *testing.T) {
	c := appliedCurse{npcCurse: &npcCurse{group: "ALL_ATTACK_DOWN", value: .85}}
	h := areaImpact{attackDown: c}
	n := h.attacker()
	if math.Abs(n.attackPower(100, time.Now())-85) > 1e-8 || n.curseFactor("MA_DOWN") != .85 {
		t.Fatal("lost attack reduction")
	}
}

func TestNpcShieldPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires local CT0 pack")
	}
	var npcs struct {
		Rows []struct {
			ID        int32 `xml:"id,attr"`
			Equipment struct {
				Left int32 `xml:"lhand,attr"`
			} `xml:"equipment"`
		} `xml:"npc"`
	}
	path := filepath.Join(root, "data", "stats", "npcs", "20000-20099.xml")
	if err := readDataXML(path, &npcs); err != nil {
		t.Fatal(err)
	}
	var left int32
	for _, d := range npcs.Rows {
		if d.ID == 20022 {
			left = d.Equipment.Left
		}
	}
	var items struct {
		Rows []struct {
			ID   int32  `xml:"id,attr"`
			Kind string `xml:"type,attr"`
		} `xml:"item"`
	}
	if err := readDataXML(filepath.Join(root, "data", "stats", "items", "00900-00999.xml"), &items); err != nil {
		t.Fatal(err)
	}
	var kind string
	for _, d := range items.Rows {
		if d.ID == left {
			kind = d.Kind
		}
	}
	if left != 945 || kind != "Armor" {
		t.Fatal("unexpected skeleton equipment", left, kind)
	}
	rows, err := readXMLNPCBatch(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rows {
		if d.ID != 20022 {
			continue
		}
		a := spellFixture(t, skillDefinition{}, 1)
		n := a.visible[29]
		n.data = d
		n.x = a.selected.PosX - 20
		n.y = a.selected.PosY
		draws := 0
		err := a.areaStrike(n, template{attack: 50}, &attackSkill{id: 245, power: 90}, time.Now(), false, func(k int) int {
			draws++
			if k != 1 {
				t.Fatal("unexpected shield roll", k)
			}
			return 0
		})
		want := int32(76 * 140 / (math.Trunc(d.Stats.Defence.Physical) * float64(d.Level+89) / 100))
		if err != nil || draws != 2 || 10000-n.hp != want {
			t.Fatal(draws, 10000-n.hp, want, err)
		}
		return
	}
	t.Fatal("missing skeleton")
}

func TestShockBlastSeparateRolls(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.data.Level = 77
	n.data.Stats.Int = 30
	w := &attackSkill{id: 361, activation: 40, cancelRate: 60, magicLevel: 77}
	n.victim = a.actor
	n.cancelTarget(w, 60)
	if n.victim == nil {
		t.Fatal("cancel at threshold")
	}
	n.cancelTarget(w, 59)
	if n.victim != nil {
		t.Fatal("used stun rate for cancellation")
	}
}
