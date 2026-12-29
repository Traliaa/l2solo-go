package interlude

import (
	"encoding/xml"
	"math"
	"testing"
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
