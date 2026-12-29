package interlude

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func spiritPrices(class, id int32) []int32 {
	switch id {
	case 4:
		return []int32{43000}
	case 82:
		return []int32{35000, 141000}
	case 94:
		return []int32{142000}
	case 111:
		return []int32{147000}
	case 130:
		return []int32{154000}
	case 131:
		return []int32{123000, 223000}
	case 139:
		return []int32{38000, 125000}
	case 176:
		return []int32{50000, 142000}
	case 413:
		return []int32{330000, 440000, 540000, 710000, 850000, 1090000, 2000000}
	case 414:
		return []int32{270000, 340000, 410000, 560000, 620000, 860000, 1530000}
	}
	if id == 287 {
		return map[int32][]int32{2: {65000, 250000}, 3: {82000, 360000}, 46: {82000, 310000}}[class]
	}
	if id == 420 || id == 423 {
		return map[int32][]int32{46: {440000, 1530000}, 48: {500000, 2000000}}[class]
	}
	return nil
}

func TestFighterSpiritPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	skills := map[int32]skillDefinition{}
	ops := map[int32]spiritXML{}
	for _, lo := range []int32{0, 100, 200, 300, 400} {
		if err := loadSpiritOps(root, lo, ops); err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Skills []skillDefinition `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &batch); err != nil {
			t.Fatal(err)
		}
		for _, d := range batch.Skills {
			if fighterSpirit(d.ID) {
				op := ops[d.ID]
				d.spirit = &op
				skills[d.ID] = d
			}
		}
	}
	now := time.Unix(100, 0)
	buff := func(id, level int32) herbEffect {
		t.Helper()
		d := skills[id]
		w, err := d.resolveAttack(level)
		if err != nil {
			t.Fatal(id, level, err)
		}
		return w.buff(now)
	}
	checkFocusEffects(t, buff, now)
	statsFor := func(id, level int32, kind string, two bool) spiritStats {
		return template{boosts: map[int32]herbEffect{id: buff(id, level)}, pass: passiveState{weapon: kind, twoHand: two}}.spiritStats()
	}
	if v := statsFor(176, 3, "SWORD", true); math.Abs(v.attack-4.02) > 1e-12 || v.accuracy != 6 {
		t.Fatal("two-handed Frenzy", v)
	}
	if v := statsFor(176, 3, "SWORD", false); v.attack != 3 || v.accuracy != 0 {
		t.Fatal("one-handed Frenzy", v)
	}
	if v := statsFor(413, 8, "BOW", true); v.attackAdd != 100 || v.speed != 1.2 || v.rangeAdd != -300 {
		t.Fatal("Rapid Fire", v)
	}
	if v := statsFor(414, 8, "BOW", true); v.attackAdd != 199 || v.speed != .8 || v.accuracy != 3 || v.criticalDamage != 1.2 {
		t.Fatal("Dead Eye", v)
	}
	if v := statsFor(413, 8, "SWORD", true); v.attackAdd != 0 || v.speed != 1 || v.rangeAdd != 0 {
		t.Fatal("bow swap", v)
	}
	if v := statsFor(406, 3, "BLUNT", true); v.heal != .2 || v.criticalDamage != 2 || v.crit != 0 {
		t.Fatal("Angelic Icon", v)
	}
	zeal := skills[420]
	zeal.DisplayID, zeal.DisplayLevel = 420, 3
	var err error
	zeal.Attack, err = zeal.resolveAttack(3)
	if err != nil {
		t.Fatal(err)
	}
	a := spellFixture(t, zeal, 1)
	a.health = 204
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 500 {
		t.Fatal("HP cost at start")
	}
	a.health = 1500
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("not started")
	}
	a.health = 204
	for len(a.pending) > 0 {
		h := a.pending[0]
		a.pending = a.pending[1:]
		if err := h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	if a.mp != 364 || a.health != 204 || len(a.boosts) != 0 {
		t.Fatal("HP lost during cast", a.mp, a.health)
	}
	s := &play{}
	s.health = 100
	stats := func(weapon string, hp float64) spiritStats {
		return template{boosts: s.boosts, hp: 1000, pass: passiveState{weapon: weapon, currentHP: hp}}.spiritStats()
	}
	for _, id := range []int32{76, 83, 109, 282, 292, 298, 425} {
		if !s.applyModifier(now, buff(id, 1)) || len(s.boosts) != 1 {
			t.Fatal("replacement", id)
		}
		v := stats("DUALFIST", 601)
		switched := stats("SWORD", 601)
		if switched.accuracy != 0 || switched.speed != 1 || switched.attack != 1 || switched.defence != 1 {
			t.Fatal("weapon", id, switched)
		}
		switch id {
		case 76:
			if v.attack != 1.2 || v.criticalDamage != 1.2 || switched.run != .7 {
				t.Fatal(id, v)
			}
		case 83:
			if v.accuracy != 3 || v.run != 1.2 {
				t.Fatal(id, v)
			}
		case 109:
			if v.defence != 1.3 || v.magicDef != 1.3 || v.run != .7 || v.evasion != -9 {
				t.Fatal(id, v)
			}
		case 282:
			if v.speed != 1.2 || v.accuracy != 6 {
				t.Fatal(id, v)
			}
		case 292:
			if v.attack != 1 || v.crit != 0 || v.accuracy != 6 || stats("DUALFIST", 600).attack != 1.43 || stats("DUALFIST", 600).crit != 100 || stats("DUALFIST", 301).crit != 100 || stats("SWORD", 300).crit != 400 {
				t.Fatal(id, v)
			}
		case 298:
			if v.evasion != 12 || v.accuracy != -9 || v.run != 1.3 || v.attack != .7 {
				t.Fatal(id, v)
			}
		case 425:
			if v.criticalDamage != 1.3 || v.crit != 100 || v.accuracy != 6 || stats("FIST", 601).accuracy != 0 || stats("FIST", 601).crit != 100 {
				t.Fatal(id, v)
			}
		}
	}
	for rank := int32(1); rank <= 3; rank++ {
		for _, id := range []int32{287, 420, 423} {
			if !s.applyModifier(now, buff(id, rank)) {
				t.Fatal(id, rank)
			}
		}
		v := stats("SWORD", 900)
		if v.heal != .5 || v.runAdd != 10*rank || v.accuracy != 6 || v.speed != []float64{0, 1.1, 1.2, 1.3}[rank] || v.crit != []int32{0, 33, 66, 100}[rank] || v.criticalDamage != 1 || v.fire != 5+rank*5 || v.fireRes != []float64{0, .85, .77, .7}[rank] || v.cancel != -60 || v.lion != float64([]float32{0, 1.4, 1.6, 1.8}[rank]) {
			t.Fatal(rank, v)
		}
		if stats("BLUNT", 900).criticalDamage != []float64{0, 1.33, 1.67, 2}[rank] || stats("BOW", 900).speed != 1 {
			t.Fatal(rank, "weapon")
		}
	}
	tpl := template{boosts: s.boosts, mods: &statMods{}, level: 11, hp: 1000, baseFireRes: 100, pSpeed: 1300, run: 230, crit: 47, pass: passiveState{weapon: "DUALFIST"}}
	tpl.calculate(0, 1300)
	if tpl.traits.fireRes != 70 || tpl.traits.fire != 20 || tpl.crit != 500 || tpl.run != 250 || tpl.pSpeed != 1500 || tpl.traits.criticalDamage != 2.6 {
		t.Fatal("combined", tpl.traits, tpl.crit, tpl.run, tpl.pSpeed)
	}
	if len(s.boosts) != 4 || s.applyModifier(now, buff(420, 2)) {
		t.Fatal("downgrade")
	}
	n := &npc{data: &npcData{}}
	n.data.elementDefence[0] = 10
	if s.spellAttribute(n, &attackSkill{element: 0, elementPower: 20}, now) != attributeFactor(30) || s.spellAttribute(n, &attackSkill{element: -1}, now) != attributeFactor(10) || s.spellAttribute(n, &attackSkill{element: 1}, now) != 1 {
		t.Fatal("fire attribute")
	}
	if err := s.applyHeal(s, template{}, 500, &skillDefinition{Bonus: 100}, false); err != nil || s.health != 150 {
		t.Fatal("heal", err, s.health)
	}
	s.expireBoosts(now.Add(time.Minute))
	if len(s.boosts) != 2 || stats("SWORD", 900).heal != 1 {
		t.Fatal("expiry")
	}
	s.expireBoosts(now.Add(5 * time.Minute))
	if len(s.boosts) != 0 {
		t.Fatal("remaining effects")
	}
}

func TestLionheartLimits(t *testing.T) {
	tpl := template{traits: professionTraits{lion: float64(float32(1.8)), wisdom: 1.2}}
	for _, trait := range []string{"SHOCK", "PARALYZE", "HOLD", "SLEEP"} {
		if tpl.professionResistance(trait) > .201 {
			t.Fatal(trait)
		}
	}
	if tpl.professionResistance("POISON") != 1 || tpl.professionResistance("DERANGEMENT") != 2-tpl.traits.wisdom {
		t.Fatal("unrelated resistance")
	}
	h := areaImpact{spell: &attackSkill{magicLevel: 60}}
	roll := func(int32) int32 { return 15 }
	if h.cancels(60, -60, roll) || !h.cancels(60, 0, roll) {
		t.Fatal("cancel")
	}
}

func TestZealotPeerHeal(t *testing.T) {
	receive := func(active bool) float64 {
		d := shieldSkill(1011)
		d.Modifier = nil
		d.Attack.modifier = nil
		d.Attack.heal = 5
		a, b := shieldPair(t, d, 32)
		b.health = 1
		now := time.Now()
		if active {
			b.applyModifier(now, herbEffect{id: 420, level: 1, until: now.Add(time.Minute), spirit: &spiritSpec{rules: []spiritRule{{stat: "healEffect", value: .5}}}})
		}
		castShield(t, a, now)
		tickShield(t, a, a.ready)
		tickShield(t, b, a.ready)
		if a.mp != 70 || b.health <= 1 {
			t.Fatal(a.mp, b.health)
		}
		if b.recoverHP(100, 10) != b.health+10 {
			t.Fatal("regular recovery modified")
		}
		return b.health - 1
	}
	normal, zeal := receive(false), receive(true)
	if normal != 2*zeal {
		t.Fatal(normal, zeal)
	}
}
