package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	spawnX = -84141
	spawnY = 244623
	spawnZ = -3729
)

func fixtureRoster() roster {
	r := roster{}
	for _, v := range starters {
		v.run = 115
		v.walk = 70
		r[v.class] = v
	}
	return r
}

func writeTemplates(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "data", "stats", "players", "templates")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRoster(dir, maximumPlayerLevel); err == nil {
		t.Fatal("missing data")
	}
	for _, v := range starters {
		body := fmt.Sprintf(`<list><classId>%d</classId><staticData>
 <baseSTR>27</baseSTR><basePDef><chest>25</chest><feet>5</feet></basePDef>
 <baseMDef><rfinger>9</rfinger><lfinger>1</lfinger></baseMDef>
 <speed><walk>41</walk><run>116</run></speed>
 <collisionMale><radius>8</radius><height>25</height></collisionMale>
 <collisionFemale><radius>7</radius><height>21</height></collisionFemale>
 <creationPoints><node x="10" y="12" z="-52"/><node x="112" y="231" z="-72"/></creationPoints>
 </staticData><lvlUpgainData><level val="1"><hp>96.5</hp><mp>40</mp><cp>42</cp></level>
 <level val="2"><hp>106.125</hp><mp>50</mp><cp>52</cp><hpRegen>1.2345678901</hpRegen><mpRegen>2</mpRegen><cpRegen>3</cpRegen></level>
 <level val="3"><hp>116</hp></level></lvlUpgainData></list>`, v.class)
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("%d.xml", v.class)), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
func TestPlayerTemplateData(t *testing.T) {
	dir := writeTemplates(t)
	table, err := loadRoster(dir, maximumPlayerLevel)
	if err != nil {
		t.Fatal(err)
	}
	v := table[18]
	if len(table) != 9 || v.class != 18 || v.race != 1 || v.str != 27 || v.run != 116 || v.walk != 41 || v.swimRun != 116 || v.hp != 96.5 || v.mp != 40 || v.cp != 42 || v.radius[1] != 7 || v.height[0] != 25 || v.pDef != 30 || v.mDef != 18 || len(v.points) != 2 || v.points[1].z != -72 {
		t.Fatal(v)
	}
}

func TestMissingSpawnRegion(t *testing.T) {
	classes := roster{0: {points: []point{{10, 12, -52}}}}
	if classes.validateSpawns(&region{tiles: make(map[[2]int32]*region)}) == nil {
		t.Fatal("accepted unavailable spawn")
	}
}

func TestCheckPack(t *testing.T) {
	root := writeTemplates(t)
	xp := filepath.Join(root, "data", "stats", "players", "experience.xml")
	if _, err := CheckPack(root, ""); err == nil {
		t.Fatal("missing geodata")
	}
	if err := os.WriteFile(xp, []byte(`<table maxLevel="2" maxPetLevel="12"><experience level="1" tolevel="0"/><experience level="2" tolevel="200"/><experience level="3" tolevel="500"/></table>`), 0600); err != nil {
		t.Fatal(err)
	}
	geo := filepath.Join(root, "geodata")
	if err := os.Mkdir(geo, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(geo, "20_18.l2j"), flatMap(-52), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.report != (PackReport{Classes: 9, Spawns: 18, GainRows: 18, Regions: 1, PlayerCap: 2, PetCap: 3}) || p.experience.ToLevel[3] != 500 {
		t.Fatal(p.report)
	}
	g := p.classes[0].gains[2]
	if g.HP != 106.125 || g.CP != 52 || g.MP != 50 || g.HPRegen != 1.2345678901 || g.MPRegen != 2 || g.CPRegen != 3 {
		t.Fatal(g)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "19_18.l2j"), flatMap(-52), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckPack(root, other); err == nil || !strings.Contains(err.Error(), "20_18.l2j") || !strings.Contains(err.Error(), "class 53 ") {
		t.Fatal(err)
	}
	for _, rows := range []string{``, `<experience level="1" tolevel="0"/><experience level="1" tolevel="2"/>`, `<experience level="1" tolevel="10"/><experience level="2" tolevel="0"/>`} {
		if err := os.WriteFile(xp, []byte(`<table maxLevel="2" maxPetLevel="1">`+rows+`</table>`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := CheckPack(root, ""); err == nil {
			t.Fatal("accepted invalid table")
		}
	}
}
