package interlude

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorldClock(t *testing.T) {
	start := time.Date(2026, 1, 1, 11, 45, 21, 0, time.FixedZone("server", 3*3600))
	ref := midnight(start)
	if ref.Hour() != 0 || ref.Location() != start.Location() {
		t.Fatal(ref)
	}
	for elapsed, want := range map[time.Duration]int32{0: 0, 9999 * time.Millisecond: 0, 10 * time.Second: 1, 1 * time.Hour: 360, 4*time.Hour - time.Millisecond: 1439, 4 * time.Hour: 0, 25 * time.Hour: 360} {
		got := gameMinutes(ref, ref.Add(elapsed))
		p := fixtureRoster().selected(character{}, 1, got)
		if got != want || int32(le.Uint32(p[len(p)-60:])) != want {
			t.Fatal(elapsed, got)
		}
	}
}
func TestStartingStats(t *testing.T) {
	root := writeTemplates(t)
	file := filepath.Join(root, "data", "stats", "statBonus.xml")
	for _, table := range []string{
		`<list><CON><stat value="0" bonus="1.25"/></CON><MEN><stat value="0" bonus="1.75"/></MEN></list>`,
		`<list/>`, `<list><CON><stat value="100" bonus="1"/></CON></list>`, `<list><CON><stat value="0" bonus="NaN"/></CON></list>`,
	} {
		if err := os.WriteFile(file, []byte(table), 0600); err != nil {
			t.Fatal(err)
		}
		pack, err := loadGamePack(root, "")
		if !bytes.Contains([]byte(table), []byte("1.25")) {
			if err == nil {
				t.Fatal("bad stat table accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		v := pack.classes[0]
		if v.hp != 120 || v.mp != 70 || v.cp != 52 || v.maxLoad != 86250 {
			t.Fatal(v)
		}
	}
}
func TestStartingSkills(t *testing.T) {
	dir := t.TempDir()
	trees := filepath.Join(dir, "data", "stats", "players", "skillTrees", "StartingClass")
	skills := filepath.Join(dir, "data", "stats", "skills")
	for _, path := range []string{trees, skills} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	xml := `<list><skillTree type="classSkillTree" classId="0">
 <skill skillId="5" skillLevel="1" getLevel="1" autoGet="true"/>
 <skill skillId="6" skillLevel="1" getLevel="1" learnedByNpc="true"/>
 <skill skillId="7" skillLevel="2" getLevel="1" autoGet="true"/>
 <skill skillId="8" skillLevel="1" getLevel="5" autoGet="true"/>
 <skill skillId="9" skillLevel="1" getLevel="1" learnedByFS="true"/>
 <skill skillId="1405" skillLevel="1" getLevel="1" autoGet="true"/>
 </skillTree></list>`
	if err := os.WriteFile(filepath.Join(trees, "tree.xml"), []byte(xml), 0600); err != nil {
		t.Fatal(err)
	}
	r := roster{0: {}}
	if r.loadSkills(dir) == nil {
		t.Fatal("missing definitions")
	}
	if err := os.WriteFile(filepath.Join(skills, "00000-00099.xml"), []byte(`<list><skill id="5"><operateType>P</operateType></skill><skill id="6"><operateType>A1</operateType><displayId>11</displayId></skill></list>`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.loadSkills(dir); err != nil {
		t.Fatal(err)
	}
	want := packet{0x58}.ints(2, 1, 1, 5).bytes(0).ints(0, 1, 11).bytes(0)
	if !bytes.Equal(r[0].skillList(), want) {
		t.Fatal(r[0].skills)
	}
}
func TestLivingWorlds0127(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator-provided 0.1.27 data")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	checkStartingBattle(t, p)
	if p.report.Regions != 158 || p.report.Spawns != 50 || p.report.GainRows != 711 {
		t.Fatal(p.report)
	}
	for id, count := range map[int32]int{0: 2, 10: 7, 18: 2, 25: 7, 31: 2, 38: 7, 44: 3, 49: 7, 53: 3} {
		v := p.classes[id]
		if len(v.skills) != count {
			t.Fatal(id, v.skills)
		}
		for _, pt := range v.points {
			if _, ok := p.geo.entrySurface(pt); !ok {
				t.Fatal(id, pt)
			}
		}
	}
}
