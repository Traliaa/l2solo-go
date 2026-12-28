package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func packShieldSkill(t *testing.T) func(int32, int32) skillDefinition {
	t.Helper()
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	return func(id, level int32) skillDefinition {
		t.Helper()
		var batch struct {
			Skills []skillDefinition `xml:"skill"`
		}
		lo := id / 100 * 100
		if err := readDataXML(filepath.Join(root, "data", "stats", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &batch); err != nil {
			t.Fatal(err)
		}
		for _, d := range batch.Skills {
			if d.ID != id {
				continue
			}
			d.DisplayLevel = level
			if err := d.resolve(); err != nil {
				t.Fatal(id, err)
			}
			var err error
			d.Modifier, err = d.attackModifier(level)
			if err != nil {
				t.Fatal(id, err)
			}
			if d.Modifier != nil {
				d.Attack, err = d.resolveAttack(level)
				if err != nil {
					t.Fatal(id, err)
				}
			}
			return d
		}
		t.Fatal(id)
		return skillDefinition{}
	}
}
func TestShieldSkillsPack(t *testing.T) {
	load := packShieldSkill(t)
	root := os.Getenv("TEST_CT0_0127")
	for i, want := range []float64{1.5, 1.7, 1.85, 2} {
		if got := load(153, int32(i+1)).block.value; got != want {
			t.Fatal(i, got)
		}
	}
	for _, id := range []int32{382, 383, 429, 3547, 3548, 3549, 3550, 3578, 3580} {
		if load(id, 1).block.value <= 1 {
			t.Fatal(id)
		}
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	d := p.defs[18]
	if !d.isShield() || d.stats["rEvas"] != -8 {
		t.Fatal("missing leather shield", d)
	}
	now := time.Unix(100, 0)
	s := &play{}
	for _, skill := range []skillDefinition{load(1243, 6), load(1304, 3)} {
		if !s.applyModifier(now, skill.Attack.buff(now)) {
			t.Fatal(skill.ID)
		}
	}
	v := template{skills: []skillDefinition{load(153, 4), load(316, 1)}, boosts: s.boosts}
	rate, def, angle := v.blockStats(&d)
	if rate != 72 || def != 94 || angle < 360 {
		t.Fatal(rate, def, angle)
	}
	s.expireBoosts(now.Add(20 * time.Minute))
	rate, def, _ = v.blockStats(&d)
	if rate != 40 || def != 47 {
		t.Fatal("expiry", rate, def)
	}
}

func TestShieldSkillGroups(t *testing.T) {
	a, b := shieldPair(t, shieldSkill(1040), 32)
	now := time.Now()
	for _, tc := range []struct {
		id     int32
		group  string
		factor float64
	}{{1243, "SHIELD_PROB_UP", 1.3}, {1304, "SHIELD_DEFENCE_UP", 1.6}} {
		d := shieldSkill(tc.id)
		d.Attack.modifier.group = tc.group
		d.Attack.modifier.factor = tc.factor
		if !a.deliverShield(now, impact{recipient: a.peers[b.selected.ObjectID], spell: d.Attack}) {
			t.Fatal(tc.id)
		}
	}
	if err := b.updateLife(now); err != nil {
		t.Fatal(err)
	}
	if len(b.boosts) != 2 {
		t.Fatal(b.boosts)
	}
	v := template{boosts: b.boosts}
	d := itemDef{stats: map[string]int32{"rShld": 20, "sDef": 47}}
	if rate, def, angle := v.blockStats(&d); rate != 26 || def != 75 || angle != 120 {
		t.Fatal(rate, def, angle)
	}
}
