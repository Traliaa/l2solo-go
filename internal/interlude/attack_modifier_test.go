package interlude

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"
	"time"
)

// Synthetic two-rank fixture, including a display rank different from the learned rank.
const attackModifierFixture = `<skill id="1068" levels="2"><operateType>A2</operateType><displayLevel>1</displayLevel>
 <table name="#scale">1.01 1.02</table><table name="#order">5 7</table>
 <abnormalLevel>#order</abnormalLevel><abnormalType>PA_UP</abnormalType><abnormalTime>42</abnormalTime>
 <effects><effect name="Buff"><mul stat="pAtk">#scale</mul></effect></effects></skill>`

func TestAttackModifiers(t *testing.T) {
	parse := func(input string, rank int32) (*attackModifier, error) {
		var d skillDefinition
		if err := xml.Unmarshal([]byte(input), &d); err != nil {
			t.Fatal(err)
		}
		return d.attackModifier(rank)
	}
	shield := strings.NewReplacer("1068", "1040", "PA_UP", "PD_UP").Replace(attackModifierFixture)
	if _, err := parse(shield, 1); err == nil {
		t.Fatal("shield accepted attack bonus")
	}
	if mod, err := parse(strings.Replace(shield, "pAtk", "pDef", 1), 1); err != nil || mod == nil || mod.factor != 1.01 {
		t.Fatal(mod, err)
	}
	got, err := parse(attackModifierFixture, 2)
	if err != nil || got == nil || got.factor != 1.02 || got.priority != 7 || got.duration != 42*time.Second || got.group != "PA_UP" {
		t.Fatal(got, err)
	}
	for _, rank := range []int32{-1, 0, 3} {
		if _, err := parse(attackModifierFixture, rank); err == nil {
			t.Errorf("accepted rank %d", rank)
		}
	}
	for _, bad := range [][2]string{
		{"#order\"", "#scale\""},
		{"1.02", "NaN"},
		{"1.02", "0"},
		{"1.02", ""},
		{"5 7", "5 1.5"},
		{"42", "-1"},
		{"42", "2147483648"},
		{"PA_UP", "PA_DOWN"},
		{"Buff", "Debuff"},
		{"pAtk", "mAtk"},
		{"A2", "P"},
		{"#scale</mul>", "#missing</mul>"},
		{"</effect>", "<mul stat=\"pAtk\">1.1</mul></effect>"},
		{"<effects>", "<isDebuff>true</isDebuff><effects>"},
	} {
		if _, err := parse(strings.Replace(attackModifierFixture, bad[0], bad[1], 1), 2); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	down := strings.NewReplacer("1068", "1164", "PA_UP", "PA_DOWN", "Buff", "Debuff", "1.01 1.02", "0.97 0.96", "<effects>", "<isDebuff>true</isDebuff><effects>").Replace(attackModifierFixture)
	if x, err := parse(down, 1); err != nil || x == nil || x.factor != 0.97 || x.group != "PA_DOWN" {
		t.Fatal(x, err)
	}
	if x, err := parse(strings.Replace(attackModifierFixture, "1068", "9999", 1), 2); err != nil || x != nil {
		t.Fatal(x, err)
	}
}

func TestAttackModifierRankCoverage(t *testing.T) {
	var d skillDefinition
	if err := xml.Unmarshal([]byte(attackModifierFixture), &d); err != nil {
		t.Fatal(err)
	}
	var err error
	d.Modifier, err = d.attackModifier(1)
	if err != nil {
		t.Fatal(err)
	}
	r := roster{1: {training: []skillLearn{{Def: d}}}, 2: {training: []skillLearn{{Def: d}}}}
	if n, err := r.checkAttackModifiers(); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	d.Tables[0].Values = "1.01"
	if _, err := r.checkAttackModifiers(); err == nil {
		t.Fatal("missing higher rank accepted")
	}
}

func TestAttackModifiersPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator datapack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.report.AttackModifierRanks != 28 {
		t.Fatal(p.report)
	}
	for _, tc := range []struct {
		id       int32
		group    string
		duration time.Duration
		up       bool
	}{{1040, "PD_UP", 20 * time.Minute, true},
		{1068, "PA_UP", 20 * time.Minute, true},
		{1164, "PA_DOWN", 15 * time.Second, false}} {
		found := false
		for _, s := range p.classes[10].training {
			if s.ID != tc.id {
				continue
			}
			found = true
			x := s.Def.Modifier
			if x == nil || x.group != tc.group || x.duration != tc.duration || x.priority != 1 || (x.factor > 1) != tc.up {
				t.Fatal(s.ID, x)
			}
		}
		if !found {
			t.Fatal("missing", tc.id)
		}
	}
}
