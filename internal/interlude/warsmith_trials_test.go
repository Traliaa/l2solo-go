package interlude

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWarsmithTrialsWithoutWarehouse(t *testing.T) {
	for _, q := range dwarfQuests {
		if !warsmithTrial(q.id) {
			continue
		}
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "data", "scripts", "quests", q.name), 0700); err != nil {
			t.Fatal(err)
		}
		p := gamePack{}
		p.report.Warsmith = true
		if err := p.loadDwarfQuests(root, false); err == nil || !strings.Contains(err.Error(), "incomplete dwarf pages") {
			t.Fatal("ignored trial without Bounty Hunter", q.id, err)
		}
	}
}

func trialRecipeFixture(p *gamePack) {
	p.recipes = map[int32]craftRecipe{}
	p.scrolls = map[int32]int32{}
	for _, r := range []craftRecipe{
		{ID: 314, Scroll: 3023, Level: 1, Materials: []craftItem{{3273, 20}, {3274, 10}, {3275, 10}, {1458, 10}}, Output: craftItem{3030, 1}},
		{ID: 315, Scroll: 3024, Level: 1, Materials: []craftItem{{3138, 1}, {3134, 1}, {1458, 10}}, Output: craftItem{3139, 1}},
		{ID: 316, Scroll: 3025, Level: 2, Materials: []craftItem{{3137, 1}}, Output: craftItem{3136, 5}},
	} {
		r.Kind, r.Chance, r.Cost.Name, r.Cost.MP = "dwarven", 100, "MP", 100
		p.recipes[r.ID] = r
		p.scrolls[r.Scroll] = r.ID
	}
}

func TestWarsmithTrialRecipes(t *testing.T) {
	p := gamePack{}
	trialRecipeFixture(&p)
	if err := p.ensureTrialRecipes(""); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*craftRecipe){
		func(r *craftRecipe) { r.Cost.MP-- },
		func(r *craftRecipe) { r.Level++ },
		func(r *craftRecipe) { r.Materials[2].Count-- },
	} {
		r := p.recipes[315]
		change(&r)
		p.recipes[315] = r
		if p.ensureTrialRecipes("") == nil {
			t.Fatal("accepted altered trial recipe", r)
		}
		trialRecipeFixture(&p)
	}
	delete(p.scrolls, 3024)
	if err := p.ensureTrialRecipes(""); err == nil {
		t.Fatal("unusable ring scroll")
	}
}

func TestWarsmithTrialDrops(t *testing.T) {
	for _, tc := range []struct {
		q, stage, npc, required, item, limit, amount int32
		chance                                       int
	}{
		{216, 5, 20269, 3127, 3128, 30, 1, 10},
		{216, 5, 20201, 3129, 3130, 70, 5, 10},
		{216, 5, 20083, 3129, 3131, 70, 7, 10},
		{216, 5, 20202, 3129, 3132, 70, 7, 10},
		{216, 5, 20168, 3129, 3133, 70, 10, 10},
		{216, 5, 20079, 0, 3136, 70, 5, 10},
		{221, 1, 20223, 3264, 3265, 20, 1, 3},
		{221, 1, 20154, 3264, 3265, 20, 1, 6},
		{221, 1, 20155, 3264, 3265, 20, 1, 8},
		{221, 1, 20156, 3264, 3265, 20, 1, 10},
		{221, 1, 20228, 3264, 3266, 10, 1, 10},
		{221, 7, 20157, 0, 3273, 20, 1, 2},
		{221, 7, 20230, 0, 3273, 20, 1, 3},
		{221, 7, 20232, 0, 3273, 20, 1, 5},
		{221, 7, 20234, 0, 3273, 20, 1, 6},
		{221, 7, 20231, 0, 3274, 10, 1, 2},
		{221, 7, 20233, 0, 3275, 10, 1, 2},
		{231, 101, 27133, 2869, 2870, 1, 1, 10},
		{231, 101, 20225, 2875, 2878, 10, 1, 10},
		{231, 1, 20229, 2875, 2876, 10, 1, 10},
		{231, 1, 20233, 2875, 2877, 10, 1, 10},
	} {
		if !warsmithHunt(tc.npc) {
			t.Fatal("missing spawn filter", tc.npc)
		}
		check := func(stage, count, required int32, roll int, want int32) {
			t.Helper()
			x := dwarfStep{class: 56, q: tc.q, n: tc.npc, stage: stage, action: "kill", items: map[int32]int32{tc.item: count, tc.required: required}, delta: map[int32]int32{}, roll: func(n int) int { return roll % n }}
			x.resolve()
			if x.delta[tc.item] != want {
				t.Fatal(tc, stage, count, required, roll, x.delta)
			}
		}
		check(tc.stage, 0, 1, tc.chance-1, tc.amount)
		if tc.required == 3129 {
			for _, count := range []int32{70 - tc.amount, 68, 69} {
				check(tc.stage, count, 1, 0, tc.amount)
				check(tc.stage, count+tc.amount, 1, 0, 0)
			}
		} else {
			check(tc.stage, tc.limit-1, 1, 0, 1)
		}
		check(tc.stage, tc.limit, 1, 0, 0)
		if tc.chance < 10 {
			check(tc.stage, 0, 1, tc.chance, 0)
		}
		if tc.required != 0 {
			check(tc.stage, 0, 0, 0, 0)
		}
		if tc.q == 231 {
			check(2, 0, 1, 0, 0)
		}
	}
}

func TestWarsmithTrialThresholds(t *testing.T) {
	for _, tc := range []struct {
		q, level, bonus int32
		action          string
	}{{216, 35, 85, "30103-06.htm"}, {221, 37, 50, "30104-04.htm"}, {231, 39, 23, "30531-04.htm"}} {
		start := func(level, adena int32, first bool) dwarfStep {
			x := dwarfStep{class: 56, q: tc.q, level: level, first: first, action: tc.action, items: map[int32]int32{57: adena}, delta: map[int32]int32{}}
			x.resolve()
			return x
		}
		if x := start(tc.level-1, 2000, true); x.stage != 0 || len(x.delta) != 0 {
			t.Fatal("early start", tc.q)
		}
		if x := start(tc.level, 2000, true); x.stage != 1 || x.delta[7562] != tc.bonus {
			t.Fatal("first start", tc.q)
		}
		if x := start(tc.level, 2000, false); x.stage != 1 || x.delta[7562] != 0 {
			t.Fatal("duplicate bonus", tc.q)
		}
		if tc.q == 216 {
			if x := start(35, 1999, true); x.stage != 0 || len(x.delta) != 0 {
				t.Fatal("underpaid")
			}
			if x := start(35, 2000, true); x.count(57) != 0 {
				t.Fatal("wrong fee")
			}
		}
	}
	for _, level := range []int32{35, 36} {
		x := dwarfStep{q: 216, stage: 5, class: 56, level: level, action: "30298-04.htm", items: map[int32]int32{3124: 1}, delta: map[int32]int32{}}
		x.resolve()
		if x.has(3135, 3025) != (level == 36) || x.has(3124) != (level == 35) {
			t.Fatal("Pinter", level)
		}
	}
	x := dwarfStep{q: 221, stage: 2, class: 56, level: 37, action: "30104-07.htm", items: map[int32]int32{3239: 1, 3241: 1, 3242: 1, 3243: 1, 3244: 1}, delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 3 || !x.has(3268) {
		t.Fatal("Parman instructions")
	}
	y := dwarfStep{q: 221, n: 30104, stage: 3, class: 56, level: 38, action: "talk", items: map[int32]int32{3268: 1}, delta: map[int32]int32{}}
	y.resolve()
	if y.stage != 4 || y.has(3268) || !y.has(3269, 3240) {
		t.Fatal("Parman letter")
	}
}

func TestNormanRequiresExactBatches(t *testing.T) {
	for _, count := range []int32{69, 70, 74} {
		x := dwarfStep{class: 56, q: 216, n: 30210, stage: 5, action: "talk",
			items: map[int32]int32{3125: 1, 3129: 1, 3130: count, 3131: 70, 3132: 70, 3133: 70, 3138: 7}, delta: map[int32]int32{}}
		x.resolve()
		if count == 70 {
			if x.stage != 6 || x.count(3134) != 7 || x.count(3130) != 0 || x.has(3129) {
				t.Fatal("complete batch", x)
			}
		} else if x.stage != 5 || len(x.delta) != 0 || x.page != "30210-11.htm" {
			t.Fatal("invalid batch", x)
		}
	}
}

func TestWarsmithMaterialsWithoutStarterZones(t *testing.T) {
	root := os.Getenv("TEST_DWARF_PATHS")
	if root == "" || os.Getenv("CT0_PROFESSIONS_DIR") == "" {
		t.Skip("requires private CT0 pack and profession data")
	}
	t.Setenv("CT0_STARTER_ZONES", "0")
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if !p.report.Warsmith || !p.trialRecipesOnly || len(p.recipes) != 3 || !p.defs[1458].stackable {
		t.Fatal("missing trial recipes or D crystals")
	}
	var crystals int32
	for id, runs := range map[int32]int32{314: 1, 315: 7} {
		for _, material := range p.recipes[id].Materials {
			if material.ID == 1458 {
				crystals += material.Count * runs
			}
		}
	}
	if crystals != 80 {
		t.Fatal("unexpected crystal cost", crystals)
	}
	var teacher, lesson bool
	for _, group := range p.npcs {
		for _, n := range group {
			if slices.Contains(p.teachers[n.data.ID], int32(56)) && n.data.Type == "Trainer" && hasBypass(n.data.pages[0], "npc_%objectId%_SkillList") {
				teacher = true
			}
		}
	}
	s := &play{game: &Game{gamePack: p}}
	for _, v := range s.lessons(p.classes[56].atXP(p.experience.ToLevel[35]), map[int32]int32{}) {
		if v.ID == 248 && v.Level == 1 && v.Required == 20 && v.Cost == 3700 {
			lesson = true
		}
	}
	if !teacher || !lesson {
		t.Fatal("Artisan crystallization unavailable", teacher, lesson)
	}
	var skins, gear bool
	for _, mob := range p.mobiles {
		if mob.data.ID != 20079 && mob.data.ID != 20232 {
			continue
		}
		for _, group := range mob.data.Groups {
			for _, drop := range group.Items {
				if group.Chance <= 0 || drop.Chance <= 0 || drop.Min < 1 {
					continue
				}
				if drop.ID == 1867 {
					skins = true
				}
				h := held{def: p.defs[drop.ID]}
				h.ItemID, h.Quantity = drop.ID, 1
				if id, count, rank := h.crystalYield(); id == 1458 && count >= crystals && rank == 1 {
					gear = true
				}
			}
		}
	}
	if !skins || !gear {
		t.Fatal("missing ordinary drop source", skins, gear)
	}
}
