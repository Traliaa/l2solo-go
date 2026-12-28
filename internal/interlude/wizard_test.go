package interlude

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestWizardPreview(t *testing.T) {
	root := writeTemplates(t)
	dir := filepath.Join(root, "data", "stats", "players")
	write := func(kind, body string) {
		t.Helper()
		path := filepath.Join(dir, kind, "1stClass", "HumanWizard.xml")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	classes, err := loadRoster(root, maximumPlayerLevel)
	if err != nil {
		t.Fatal(err)
	}
	parent := classes[10]
	parent.skills = []skillDefinition{{ID: 1177, DisplayLevel: 1}}
	parent.training = []skillLearn{{ID: 1164, Level: 1, Cost: 2100}}
	parent.unlocks = []unlock{{level: 5, skill: skillDefinition{ID: 1320, DisplayLevel: 1}}}
	classes[10] = parent
	p := gamePack{classes: classes, mods: &statMods{}, experience: &experienceData{Max: 21}}
	p.mods.con[0], p.mods.men[0] = 1, 1
	if w, e := p.previewHumanWizard(root); e != nil || w != nil {
		t.Fatal("old pack", e)
	}
	const rank = `<skill skillId="1164" skillLevel="2"/>`
	const tree = `<list><skillTree type="classSkillTree" classId="11" parentClassId="10">` + rank + `</skillTree></list>`
	body, err := os.ReadFile(filepath.Join(dir, "templates", "10.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var gains strings.Builder
	for i := 3; i <= 20; i++ {
		fmt.Fprintf(&gains, `<level val="%d"><hp>150</hp><mp>100</mp></level>`, i)
	}
	wizard := strings.NewReplacer("<classId>10", "<classId>11", `<level val="3"><hp>116</hp></level>`, gains.String(), "27</baseSTR>", "31</baseSTR>").Replace(string(body))
	write("skillTrees", tree)
	if _, err := p.previewHumanWizard(root); err == nil {
		t.Fatal("missing template")
	}
	for name, bad := range map[string]string{
		"class": string(body),
		"gap":   strings.Replace(wizard, `val="20"`, `val="21"`, 1),
	} {
		write("templates", bad)
		if _, err := p.previewHumanWizard(root); err == nil {
			t.Fatal(name)
		}
	}
	write("templates", wizard)
	for name, bad := range map[string]string{
		"self":         strings.Replace(tree, `parentClassId="10"`, `parentClassId="11"`, 1),
		"other parent": strings.Replace(tree, `parentClassId="10"`, `parentClassId="25"`, 1),
		"duplicate":    strings.Replace(tree, rank, rank+rank, 1),
		"override":     strings.Replace(tree, `skillLevel="2"`, `skillLevel="1"`, 1),
		"empty":        strings.Replace(tree, rank, "", 1),
	} {
		write("skillTrees", bad)
		if _, err := p.previewHumanWizard(root); err == nil {
			t.Fatal(name)
		}
	}
	write("skillTrees", tree)
	before := classes.templates()
	w, err := p.previewHumanWizard(root)
	if err != nil {
		t.Fatal(err)
	}
	if w.class != 11 || w.race != parent.race || w.str != 31 || len(w.points) != 0 || len(w.training) != 1 || w.training[0].Level != 1 {
		t.Fatal("wrong template or child rank granted")
	}
	w.skills[0].ID = 0
	w.training[0].Cost = 0
	w.unlocks[0].level = 0
	if len(classes) != 9 || !bytes.Equal(before, classes.templates()) || parent.skills[0].ID != 1177 || parent.training[0].Cost != 2100 || parent.unlocks[0].level != 5 {
		t.Fatal("starter changed")
	}
	if _, reason := parseCharacter(packet{}.text("Wizard").ints(0, 0, 11).zero(24).ints(0, 0, 0)); reason == characterOK {
		t.Fatal("Wizard creation allowed")
	}
	parent.training = append(parent.training, parent.training[0])
	classes[10] = parent
	if _, err := p.previewHumanWizard(root); err == nil {
		t.Fatal("duplicate inherited rank")
	}
	delete(classes, 10)
	if _, err := p.previewHumanWizard(root); err == nil {
		t.Fatal("missing parent")
	}
}

func TestWizardImportedPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_WIZARD")
	if root == "" {
		t.Skip("requires reimported operator pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	w, err := p.previewHumanWizard(root)
	if err != nil || w == nil {
		t.Fatal("preview", err)
	}
	m := p.classes[10]
	if !reflect.DeepEqual(w.skills, m.skills) || !reflect.DeepEqual(w.training, m.training) || !reflect.DeepEqual(w.unlocks, m.unlocks) {
		t.Fatal("incomplete inheritance")
	}
	if w.atXP(p.experience.ToLevel[20]).level != 20 || (p.classes[11].class == 11) != p.report.WizardQuest || p.report.Classes != 9 || len(p.kits) != 9 {
		t.Fatal("progression or starter roster")
	}
	for _, id := range []int32{1068, 1164} {
		i := slices.IndexFunc(w.training, func(v skillLearn) bool { return v.ID == id && v.Level == 1 })
		if i < 0 || w.training[i].Def.Attack == nil || len(w.training[i].Books) != 1 {
			t.Fatal("missing inherited rank", id)
		}
		w.training[i].Books[0].Count = 0
		if m.training[i].Books[0].Count != 1 {
			t.Fatal("shared book", id)
		}
	}
}
