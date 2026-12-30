package interlude

import (
	"encoding/xml"
	"os"
	"strconv"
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

// The report covers every XML rank once, even when only the first rank
// is offered in a starter tree. Check the actual lessons separately.
func checkModifierRoster(t *testing.T, p gamePack, careers bool) {
	t.Helper()
	type ranks struct{ xml, taught int32 }
	want := map[int32]ranks{
		77: {2, 1}, 91: {2, 1}, 1007: {3, 1}, 1010: {3, 1}, 1040: {3, 1}, 1068: {3, 1}, 1164: {19, 1},
	}
	if careers {
		for _, id := range []int32{1040, 1059, 1068, 1077, 1085, 1087, 1182, 1189, 1191, 1240, 1242, 1304} {
			want[id] = ranks{3, 3}
		}
		want[1045] = ranks{6, 6}
		want[1268] = ranks{4, 4}
		want[1036] = ranks{2, 2}
		want[1086] = ranks{2, 2}
		want[1164] = ranks{19, 19}
	}
	seen := map[[2]int32]bool{}
	for _, cls := range p.classes {
		for _, lesson := range cls.training {
			d := lesson.Def
			if d.Modifier == nil {
				continue
			}
			r, ok := want[lesson.ID]
			if !ok || d.ID != lesson.ID || d.Ranks != strconv.Itoa(int(r.xml)) || lesson.Level < 1 || lesson.Level > r.taught || d.DisplayLevel != lesson.Level {
				t.Fatalf("unexpected modifier %d/%d: definition %d/%d, XML ranks %s", lesson.ID, lesson.Level, d.ID, d.DisplayLevel, d.Ranks)
			}
			seen[[2]int32{lesson.ID, lesson.Level}] = true
		}
	}
	total := 0
	for id, r := range want {
		total += int(r.xml)
		for rank := int32(1); rank <= r.taught; rank++ {
			if !seen[[2]int32{id, rank}] {
				t.Errorf("missing modifier %d/%d", id, rank)
			}
		}
	}
	if p.report.AttackModifierRanks != total {
		t.Errorf("modifier ranks: got %d, want %d", p.report.AttackModifierRanks, total)
	}
}

func TestAttackModifiersPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator datapack")
	}
	t.Setenv("CT0_PROFESSIONS_DIR", "")
	t.Setenv("CT0_PALADIN_DIR", "")
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	checkModifierRoster(t, p, false)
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

func TestSecondBoonOperators(t *testing.T) {
	const guidance = `<skill id="1240" levels="3"><operateType>A2</operateType>
 <table name="#hit">2 3 4</table><abnormalLevel>2</abnormalLevel>
 <abnormalType>HIT_UP</abnormalType><abnormalTime>1200</abnormalTime>
 <effects><effect name="Buff"><add stat="accCombat">#hit</add></effect></effects></skill>`
	parse := func(input string) (*attackModifier, error) {
		var d skillDefinition
		if err := xml.Unmarshal([]byte(input), &d); err != nil {
			t.Fatal(err)
		}
		return d.attackModifier(2)
	}
	if m, err := parse(guidance); err != nil || m == nil || m.factor != 3 {
		t.Fatal(m, err)
	}
	for _, bad := range []string{
		strings.ReplaceAll(guidance, "add", "mul"),
		strings.ReplaceAll(guidance, "accCombat", "rEvas"),
		strings.ReplaceAll(guidance, "2 3 4", "2"),
		strings.ReplaceAll(guidance, "</add>", `</add><mul stat="accCombat">2</mul>`),
		strings.NewReplacer("1240", "1242", "HIT_UP", "CRITICAL_DMG_UP", "accCombat", "critDmg").Replace(guidance),
	} {
		if _, err := parse(bad); err == nil {
			t.Errorf("accepted invalid effect %s", bad)
		}
	}
}
