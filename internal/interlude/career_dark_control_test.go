package interlude

import (
	"testing"
	"time"
)

func checkDarkControl(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	a := spellFixture(t, d, 2)
	w := d.Attack
	if d.ID == 342 {
		a.health = 3751
		if a.canUsePhysical(now, w) {
			t.Fatal("HP above 75%")
		}
		a.health = 3750
		if !a.canUsePhysical(now, w) {
			t.Fatal("75% HP")
		}
		a.matchCP = 101
		if err := a.touchDeath(w, now, func(int32) int32 { return 0 }); err != nil || a.matchCP != 11 {
			t.Fatal("CP", a.matchCP, err)
		}
		if !a.applyModifier(now, w.dotEffect(now)) || a.healAmount(100) != 70 {
			t.Fatal("healing")
		}
		return
	}
	castShield(t, a, now)
	if len(a.pending) != 0 {
		t.Fatal("no duals")
	}
	equipTestWeapon(a, itemDef{weaponType: "DUAL", stats: map[string]int32{"pAtk": 55, "pAtkSpd": 325}})
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("medusa cast")
		}
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if err := a.elementImpact(h, now, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range a.visible {
		if !n.stone(now) || n.health(now, 10) != 10000 || n.stone(now.Add(time.Second*30)) {
			t.Fatal("petrification", n.id, n.hp)
		}
	}
}
