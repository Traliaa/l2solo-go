package interlude

import (
	"testing"
	"time"
)

// Verify the highest ordinary rank after a trainer purchase and re-login.
func checkThreatControl(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	want := map[int32][7]int32{
		2:    {19, 74, 7, 28, 600, 1500, 20000},
		11:   {12, 74, 0, 34, 400, 1200, 20000},
		12:   {14, 74, 0, 34, 600, 1200, 12000},
		1075: {15, 0, 0, 55, 600, 4000, 20000},
	}[d.ID]
	if d.ID == 1075 && d.DisplayLevel == 1 {
		// Prophets inherit the Cleric rank. Only Bishops can advance it.
		want = [7]int32{1, 0, 0, 24, 600, 4000, 20000}
	}
	if w == nil || [7]int32{w.rank, w.magicLevel, w.initial, w.cost, w.reach, w.hit, w.reuse} != want || w.escape != w.reach+500 || w.dealsPhysicalDamage() || w.physical() != daggerThreat(w.id) {
		t.Fatal("control parameters", d.ID, w)
	}
	a := spellFixture(t, d, 2)
	n := a.visible[29]
	other := &participant{id: 999}
	n.data.Stats.Int = 30
	n.hate = map[*participant]int64{a.actor: 50, other: 2}
	n.damage = map[*participant]int64{a.actor: 20, other: 1}
	n.victim = a.actor
	now := time.Now()
	if daggerThreat(w.id) {
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 500 {
			t.Fatal("unarmed", d.ID)
		}
		equipTestWeapon(a, itemDef{weaponType: "DAGGER", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	}
	castShield(t, a, now)
	if a.mp != 500-w.initial {
		t.Fatal("initial MP", d.ID)
	}
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("missing launch or hit", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	if n.hp != 10000 || n.hate[a.actor] != 0 || len(a.visible[30].hate) != 0 || a.mp != 500-w.cost-w.initial {
		t.Fatal("control result", d.ID, n.hp, n.hate, a.mp)
	}
	if d.ID == 1075 {
		if len(n.damage)+len(n.hate) != 0 {
			t.Fatal("Peace retained aggro")
		}
		return
	}
	if n.damage[a.actor] != 20 || n.damage[other] != 1 || (n.victim == nil) != daggerThreat(w.id) {
		t.Fatal("unexpected damage credit or interrupt", d.ID)
	}
	expected := int64(52)
	if d.ID == 11 {
		expected = 2
	}
	if n.hate[other] != expected {
		t.Fatal("other threat", d.ID, n.hate)
	}
}

func TestThreatControlIndependentRolls(t *testing.T) {
	a, b := &participant{id: 1}, &participant{id: 2}
	w := &attackSkill{id: 11, magicLevel: 49, activation: 50, cancelRate: 70}
	for _, tc := range []struct {
		first, second  int
		raid           bool
		resist         int32
		forget, cancel bool
	}{
		{49, 70, false, 0, true, false},
		{50, 69, false, 0, false, true},
		{49, 69, true, 0, true, false},
		{0, 0, false, 4045, false, false},
		{0, 0, false, 4332, false, false},
		{47, 67, false, 4121, true, false},
		{48, 66, false, 4121, false, true},
	} {
		n := &npc{hp: 100, data: &npcData{Level: 49}}
		n.hate = map[*participant]int64{a: 100, b: 55}
		n.data.Stats.Int = 30
		n.victim = a
		if tc.raid {
			n.raid = &raidParty{}
		}
		if tc.resist != 0 {
			n.data.SkillList = []npcSkillRef{{ID: tc.resist, Level: "1"}}
		}
		rolls := []int{tc.first, tc.second}
		n.applyThreatControl(a, w, 1, func(bound int) int {
			if bound != 100 || len(rolls) == 0 {
				t.Fatal("unexpected roll")
			}
			r := rolls[0]
			rolls = rolls[1:]
			return r
		})
		if len(rolls) != 0 || (n.hate[a] == 0) != tc.forget || (n.victim == nil) != tc.cancel || n.hate[b] != 55 {
			t.Fatal(tc, n.hate, n.victim)
		}
	}
}

func TestThreatControlTransfer(t *testing.T) {
	n := &npc{hp: 100}
	a, b := &participant{id: 1}, &participant{id: 2}
	n.hate = map[*participant]int64{a: 50}
	n.transferHate(a, func(int) int { t.Fatal("caster only"); return 0 })
	if n.hate[a] != 50 {
		t.Fatal("caster only")
	}
	n.hate[b] = 0
	choose := func(size int) int {
		if size != 1 {
			t.Fatal("caster included", size)
		}
		return 0
	}
	n.transferHate(a, choose)
	if n.hate[a] != 0 || n.hate[b] != 50 {
		t.Fatal("zero target", n.hate)
	}
	n.transferHate(a, choose)
	if n.hate[b] != 51 {
		t.Fatal("zero player hate", n.hate)
	}
	n.castleGuard = true
	self, pet := guardFocus{owner: a}, guardFocus{owner: a, pet: 33}
	n.guardAggro(self, 5, 50)
	n.guardAggro(pet, 10, 20)
	n.transferHate(a, choose)
	if n.threats[self] != (guardThreat{5, 0}) || n.threats[pet] != (guardThreat{10, 70}) {
		t.Fatal("guard ledger", n.threats)
	}
}

func TestThreatControlPeaceBoundary(t *testing.T) {
	a := &participant{id: 1}
	n := &npc{hp: 100, data: &npcData{Level: 39}}
	n.data.Stats.Int = 30
	n.hate = map[*participant]int64{a: 17}
	n.damage = map[*participant]int64{a: 14}
	n.running = true
	w := &attackSkill{id: 1075, activation: 40}
	n.applyThreatControl(a, w, 1, func(int) int { return 1 })
	if n.hate[a] != 17 || n.damage[a] != 14 || !n.running {
		t.Fatal("failed Peace changed target")
	}
	n.applyThreatControl(a, w, 1, func(int) int { return 0 })
	if len(n.hate)+len(n.damage) != 0 || n.running || n.hp != 100 {
		t.Fatal("Peace did not clear aggro")
	}
}
