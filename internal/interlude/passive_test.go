package interlude

import (
	"encoding/xml"
	"math"
	"testing"

	"l2solo/internal/interlude/profession"
)

func TestMasteryConditions(t *testing.T) {
	var top, legs held
	top.EquippedSlot, legs.EquippedSlot = 10, 11
	top.def.heavy, legs.def.heavy = true, true
	mixed := legs
	mixed.def.heavy, mixed.def.light = false, true
	suit := top
	suit.def.mask = 0x8000
	for _, tc := range []struct {
		b  bag
		ok bool
	}{{nil, false}, {bag{top}, false}, {bag{top, legs}, true}, {bag{mixed, top}, false}, {bag{suit}, true}} {
		base := template{mods: &statMods{}}
		before, _, _ := tc.b.attributes(base)
		base.skills = []skillDefinition{{ID: 429, passive: []passiveOp{{stat: "pDef", when: "HEAVY", value: 86.9}}}}
		after, _, _ := tc.b.attributes(base)
		want := 0.
		if tc.ok {
			want = 86.9
		}
		if math.Abs(after.defence-before.defence-want) > 1e-8 {
			t.Fatal("armour condition", tc.ok, after.defence-before.defence)
		}
	}
	for _, raw := range []string{
		`<add stat="pAtk"><value>200</value><using kind="SWORD"/></add>`,
		`<add stat="pAtk"><value>200</value><using kind="BOW"/><player running="true"/></add>`,
		`<mul stat="pAtk"><value>200</value><using kind="BOW"/></mul>`,
	} {
		var n passiveNode
		if err := xml.Unmarshal([]byte(raw), &n); err != nil {
			t.Fatal(err)
		}
		d := skillDefinition{ID: 208, DisplayLevel: 1, Ranks: "1", Mode: "P", TargetKind: "SELF"}
		if d.bindPassive([]passiveNode{n}) == nil {
			t.Fatal("accepted changed layout", raw)
		}
	}
}

func TestMasteryCastIsolation(t *testing.T) {
	v := template{pass: passiveState{magicCost: .95, blow: 1.2}}
	d := skillDefinition{MagicKind: "1", Attack: &attackSkill{initial: 10, cost: 31}}
	for range 2 {
		c := v.castDefinition(d)
		if c.Attack.cost != 29 || c.Attack.initial != 10 || d.Attack.cost != 31 {
			t.Fatal("magic MP", c.Attack.cost)
		}
	}
	d.MagicKind = "0"
	d.Attack.blow = 50
	c := v.castDefinition(d)
	if c.Attack.cost != 31 || d.Attack.blow != 50 || c.Attack.blow != 60 {
		t.Fatal("physical skill")
	}
	if damage := (template{}).mortalBlow(c.Attack, 100, 1, 1, 100, 1, false, 59, 10); damage != 123 {
		t.Fatal(damage)
	}
	if damage := (template{}).mortalBlow(c.Attack, 100, 1, 1, 100, 1, false, 60, 10); damage != 0 {
		t.Fatal(damage)
	}
}

func checkMasteryPack(t *testing.T, p gamePack) {
	checkFirstPassives(t, p)
	checkDwarfCombat(t, p)
	lessons := map[int32]skillDefinition{}
	for class, tpl := range p.classes {
		seen := map[[2]int32]bool{}
		for _, v := range tpl.training {
			if len(v.Def.passive) > 0 {
				k := [2]int32{v.ID, v.Level}
				if seen[k] {
					t.Errorf("duplicate %d %v", class, k)
				}
				seen[k] = true
			}
			if v.Level == 1 && len(v.Def.passive) > 0 {
				lessons[v.ID] = v.Def
			}
		}
		for k := range seen {
			if k[1] > 1 && !seen[[2]int32{k[0], k[1] - 1}] {
				t.Errorf("unreachable %d skill %v", class, k)
			}
		}
	}
	t.Logf("loaded first ranks: %d", len(lessons))
	for id := range passiveLayouts {
		if lessons[id].ID == 0 {
			t.Errorf("no first rank %d", id)
		}
	}
	calc := func(id int32, weapon string) template {
		var hand held
		hand.EquippedSlot = 7
		hand.def.weaponType = weapon
		base := template{mods: &statMods{}, skills: []skillDefinition{lessons[id]}}
		got, _, _ := (bag{hand}).attributes(base)
		return got
	}
	if a, b := calc(431, "BOW"), calc(431, "SWORD"); a.attack != 200 || a.reach != 100 || b.attack != 0 || b.reach != 0 {
		t.Fatal("archery", a.attack, a.reach, b.attack, b.reach)
	}
	if a, b := calc(432, "DAGGER"), calc(432, "BOW"); a.attack != 70 || b.attack != 0 || b.pass.blow != 1.2 {
		t.Fatal("assassination")
	}
	if a, b := calc(430, "SWORD"), calc(430, "DAGGER"); a.attack != 80 || b.attack != 0 {
		t.Fatal("master of combat")
	}
	if calc(285, "").pass.manaCharge != 22 {
		t.Fatal("Higher Mana Gain")
	}
	if calc(436, "").pass.magicCost != .95 {
		t.Fatal("divine lore")
	}
	v := template{mods: &statMods{}, skills: []skillDefinition{lessons[316], lessons[429]}}
	_, def, angle := v.blockStats(&itemDef{stats: map[string]int32{"sDef": 100}})
	if angle != 360 || def != 110 {
		t.Fatal("shield", angle, def)
	}
	vitals := bag(nil).applyWeaponVitals(template{hp: 100, mp: 100, cp: 100, skills: []skillDefinition{lessons[211], lessons[213], lessons[430]}})
	if vitals.hp <= 100 || vitals.mp <= 100 || vitals.cp != 105 {
		t.Fatal("caps", vitals.hp, vitals.mp, vitals.cp)
	}
}

// CT0 0.1.27 first-class NPC passives with complete reviewed layouts.
func checkFirstPassives(t *testing.T, p gamePack) {
	s := &play{game: &Game{gamePack: p}}
	for class, want := range map[int32][2]int{
		1: {49, 381100}, 4: {1, 39000}, 7: {44, 361100}, 11: {24, 148000}, 15: {24, 178800},
		19: {1, 39000}, 22: {39, 242350}, 26: {24, 166800}, 29: {24, 169600}, 32: {1, 28000},
		35: {40, 224250}, 39: {24, 153400}, 42: {24, 180000}, 45: {54, 378700}, 47: {20, 241200},
		50: {8, 75400}, 54: {49, 454100}, 56: {49, 446700},
	} {
		tpl := p.classes[class]
		seen := map[[2]int32]bool{}
		total := 0
		for _, v := range s.lessons(tpl, nil) {
			if !firstPassive(&v) {
				continue
			}
			key := [2]int32{v.ID, v.Level}
			if seen[key] || v.Def.Mode != "P" || len(v.Def.passive) == 0 || v.Def.DisplayLevel != v.Level {
				t.Fatalf("invalid passive %d %v", class, key)
			}
			seen[key] = true
			total += int(v.Cost)
			for _, child := range p.classes {
				if profession.Parent(int(child.class)) != int(class) {
					continue
				}
				count := 0
				for _, inherited := range child.training {
					if inherited.ID == v.ID && inherited.Level == v.Level && inherited.Cost == v.Cost && len(inherited.Def.passive) > 0 {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("class %d inherited %d copies of %v", child.class, count, key)
				}
			}
		}
		if len(seen) != want[0] || total != want[1] {
			t.Fatalf("class %d got %d ranks, %d SP want %v", class, len(seen), total, want)
		}
	}
}

func TestFirstPassiveAccess(t *testing.T) {
	s := &play{game: &Game{gamePack: gamePack{careers: &careerPack{}}}}
	v := skillLearn{ID: 216, Level: 2, Required: 20, NPC: true, Cost: 1, Def: skillDefinition{ID: 216, DisplayLevel: 2, Mode: "P", passive: []passiveOp{{stat: "pAtk", when: "POLE", value: 1}}}}
	tpl := template{class: 56, level: 20, training: []skillLearn{v}}
	offers := func(rank int32) int { return len(s.lessons(tpl, map[int32]int32{216: rank})) }
	if offers(0) != 0 || offers(1) != 1 || offers(2) != 0 {
		t.Fatal("previous rank or duplicate")
	}
	tpl.level = 19
	if offers(1) != 0 {
		t.Fatal("early rank")
	}
	tpl.level = 20
	tpl.class = 53
	if offers(1) != 0 {
		t.Fatal("unpromoted dwarf")
	}
	tpl.class = 56
	tpl.training[0].Def.passive = nil
	if offers(1) != 0 {
		t.Fatal("missing handler")
	}
}

func checkDwarfCombat(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, class := range []int32{54, 56, 55, 57, 117, 118} {
		expected := map[int32]int32{205: 8, 216: 8, 227: 13, 231: 13, 148: 2, 211: 3, 212: 2, 100: 15, 245: 15}
		if advancedDwarf(class) {
			expected[205], expected[216], expected[227], expected[231] = 45, 45, 50, 50
			expected[148], expected[211], expected[212] = 8, 10, 8
			expected[36], expected[260] = 37, 37
			expected[422], expected[424] = 3, 3
		}
		if class >= 117 {
			for _, id := range []int32{328, 329, 330, 339, 340, 430, 347, 362, 440} {
				expected[id] = 1
			}
		}
		seen := map[[2]int32]bool{}
		for _, v := range s.lessons(p.classes[class], nil) {
			maxRank, ok := expected[v.ID]
			if !ok {
				continue
			}
			key := [2]int32{v.ID, v.Level}
			if seen[key] || v.Level < 1 || v.Level > maxRank || v.Cost <= 0 || len(v.Books) != 0 {
				t.Fatal("unexpected dwarf rank", class, key)
			}
			switch v.ID {
			case 328, 329:
				if v.Required != 76 || v.Def.Factor != float64(float32(1.2)) {
					t.Fatal("traits", class, key)
				}
			case 339, 340:
				a := v.Def.stance
				if a == nil || v.ID == 340 && (a.reflect != 30 || v.Required != 77) || v.ID == 339 && (a.pDef <= 1 || a.mDef <= 1 || v.Required != 78) {
					t.Fatal("stance", class, key)
				}
			case 422, 424:
				a, i := v.Def.stance, v.Level-1
				resist := float64([3]float32{1.15, 1.20, 1.30}[i])
				if a == nil || v.Required != 58+8*i || a.cost != [3]int32{11, 13, 14}[i] || v.ID == 422 && a.pole != float64(i+2) || v.ID == 424 && (a.sleep != resist || a.shock != resist) {
					t.Fatal("pole or frenzy", class, key)
				}
			default:
				if len(v.Def.passive) == 0 && v.Def.Attack == nil {
					t.Fatalf("dwarf %d invalid lesson %v", class, key)
				}
			}
			seen[key] = true
			if v.ID == 205 && v.Level == maxRank {
				op := v.Def.passive[0]
				if op.value != map[int32]float64{8: 20.5, 45: 129.3}[maxRank] || !op.enabled(&template{pass: passiveState{weapon: "BLUNT"}}) || op.enabled(&template{pass: passiveState{weapon: "SWORD"}}) {
					t.Fatalf("Blunt Mastery %d", maxRank)
				}
			}
		}
		for id, n := range expected {
			for rank := int32(1); rank <= n; rank++ {
				if !seen[[2]int32{id, rank}] {
					t.Fatalf("class %d missing %d/%d", class, id, rank)
				}
			}
		}
	}
}

func TestHigherManaGain(t *testing.T) {
	s := play{mp: 10}
	tpl := template{level: 61, mp: 500, pass: passiveState{manaCharge: 22}}
	s.restoreManaByLevel(tpl, 78, 55)
	if s.mp != 100 {
		t.Fatal("bonus before penalty", s.mp)
	}
	s.restoreManaByLevel(tpl, 78, 46)
	if s.mp != 100 {
		t.Fatal("level gap", s.mp)
	}
	s.restoreManaByLevel(tpl, 1500, 80)
	if s.mp != 500 {
		t.Fatal("cap", s.mp)
	}
}
