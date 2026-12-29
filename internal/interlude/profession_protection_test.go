package interlude

import (
	"testing"
	"time"
)

func checkProtection(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	a, b := shieldPair(t, d, 32)
	a.mp = 500
	castShield(t, a, now)
	if len(a.pending) != 1 || a.mp != 486 {
		t.Fatal("protection cast", d.ID, a.mp)
	}
	now = a.ready
	tickShield(t, a, now)
	tickShield(t, b, now)
	h := b.boosts[d.ID]
	if a.mp != 430 || h.until.Sub(now) != 1200*time.Second || len(a.boosts) != 0 {
		t.Fatal("delivery", d.ID, a.mp, h.until.Sub(now))
	}
	v, _, _ := b.attributes()
	switch d.ID {
	case 1352:
		if v.traits.resistance != (elements{30, 20, 20, 20}) {
			t.Fatal(v.traits)
		}
	case 1353:
		if v.traits.resistance != (elements{0, 0, 0, 0, 30, 30}) {
			t.Fatal(v.traits)
		}
	case 1354:
		if v.traits.cancel != -30 || v.traits.debuffFactor() != .81 {
			t.Fatal(v.traits)
		}
	}
	b.expireBoosts(h.until)
	v, _, _ = b.attributes()
	if v.traits.resistance != (elements{}) || v.traits.cancel != 0 || v.traits.debuff != 0 {
		t.Fatal("expired", v.traits)
	}
}

func TestCounterEquipment(t *testing.T) {
	b := make(bag, 3)
	for i, id := range []int32{354, 381, 2413} {
		b[i].ItemID = id
		b[i].EquippedSlot = []int32{10, 11, 6}[i]
	}
	cls := template{mods: &statMods{}, level: 79}
	for i := range b {
		slot := b[i].EquippedSlot
		b[i].EquippedSlot = -1
		v, _, _ := b.attributes(cls)
		if v.weaponFactor("DAGGER") != 1 {
			t.Fatal("incomplete set", i)
		}
		b[i].EquippedSlot = slot
	}
	v, _, _ := b.attributes(cls)
	if v.weaponFactor("DUALDAGGER") != 2-float64(float32(1.06)) || v.weaponFactor("SWORD") != 1 {
		t.Fatal("chain mail")
	}
	v.boosts = map[int32]herbEffect{1352: {id: 1352}, 1353: {id: 1353}, 1326: {id: 1326}}
	v.applyProtections(1, elements{})
	if v.weaponFactor("BOW") != 2-float64(float32(1.8)) {
		t.Fatal("siege bow guard")
	}
	for _, tc := range []struct {
		id, power int32
		source    elements
		diff      float64
	}{
		{-1, 0, elements{}, 0}, {-1, 0, elements{10, 10}, -20}, {-1, 0, elements{10, 30}, 10},
		{0, 20, elements{10, 50}, 0}, {1, 20, elements{40}, 0}, {2, 10, elements{}, -10},
		{3, 20, elements{}, 0}, {4, 20, elements{}, -10}, {5, 40, elements{}, 10},
	} {
		w := &attackSkill{element: tc.id, elementPower: tc.power}
		got := v.counterBonus("DAGGER", tc.source, w)
		want := (2 - float64(float32(1.06))) * attributeFactor(tc.diff)
		if got != want {
			t.Fatal(tc, got, want)
		}
	}
}

func TestCounterSeedSnapshot(t *testing.T) {
	a, _ := peerPair(t)
	src := template{boosts: map[int32]herbEffect{1286: {id: 1286, amount: 20}}, defence: 100}
	src.pass.weapon = "DAGGER"
	src.applyProtections(1, elements{})
	p := a.physicalAttempt(src, &attackSkill{id: 3, power: 1, element: -1}, 0)
	src.pass.weapon = "SWORD"
	src.traits.power = elements{}
	defender := template{chainMail: true}
	bonus := defender.counterBonus(p.weapon, p.power, p.skill)
	got := (skillReactions{counter: 100}).respond(40, true, 100, p.defence, bonus, func(int32) int32 { return 99 })
	if got != (counterStrike{678, 2}) {
		t.Fatal(got, bonus)
	}
}
func TestArcaneProtectionChance(t *testing.T) {
	w := attackSkill{id: 260, activation: 10, trait: "SHOCK", element: -1}
	v := peerView{con: 20}
	if !w.affectsPeer(&v, 17) {
		t.Fatal("control")
	}
	v.traits.debuff = -20
	if w.affectsPeer(&v, 17) || !w.affectsPeer(&v, 16) {
		t.Fatal("debuff modifier")
	}
	h := areaImpact{spell: &w}
	draw := func(int32) int32 { return 19 }
	if !h.cancels(0, 0, draw) || h.cancels(0, -30, draw) {
		t.Fatal("cancel modifier")
	}
}

func checkArcanePassive(t *testing.T, d skillDefinition) {
	t.Helper()
	v := template{skills: []skillDefinition{d}, mods: &statMods{}, level: 11, mAtk: 1000, boosts: map[int32]herbEffect{1352: {id: 1352}, 1353: {id: 1353}}}
	v.calculate(0, 333)
	want := elements{35, 25, 25, 25, 30, 30}
	if d.ID == 434 {
		want = elements{30, 20, 20, 20, 30, 40}
	}
	if v.magic != 1030 || v.traits.resistance != want {
		t.Fatal("mastery", d.ID, v.magic, v.traits.resistance)
	}
}
