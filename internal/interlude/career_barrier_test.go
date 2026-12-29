package interlude

import (
	"testing"
	"time"
)

func checkChargeDefence(t *testing.T, d skillDefinition) {
	t.Helper()
	a := spellFixture(t, d, 1)
	now := time.Now()
	n := d.Attack.energySpend
	a.energy.set(n-1, now)
	castShield(t, a, now)
	if len(a.pending) > 0 || a.mp != 500 {
		t.Fatal("insufficient charges", d.ID)
	}
	a.energy.set(n, now)
	if d.ID != 441 {
		castShield(t, a, now)
		if len(a.pending) > 0 {
			t.Fatal("wrong weapon", d.ID)
		}
		k := "DUAL"
		if d.ID == 443 {
			k = "DUALFIST"
		}
		equipTestWeapon(a, itemDef{weaponType: k, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	}
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("charge defence", d.ID, n)
		}
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if err := h.support(now); err != nil {
			t.Fatal(err)
		}
	}
	if a.energy.level != 0 || a.mp != 500-d.Attack.cost {
		t.Fatal("payment", d.ID)
	}
	if d.ID == 441 {
		if !a.controlled(now, false) {
			t.Fatal("no meditation")
		}
		a.health = 1
		a.mp = 1
		a.tickDots(now.Add(1998 * time.Millisecond))
		if int(a.health) != 200 || a.mp != 60 {
			t.Fatal("meditation tick", a.health, a.mp)
		}
		a.takeDamageAt(1, now.Add(2*time.Second))
		if a.controlled(now, false) {
			t.Fatal("still meditating")
		}
		return
	}
	hp := a.health
	a.damageFrom(nil, 10, now, nil)
	if a.health != hp || !a.invincible(now) || a.invincible(now.Add(10*time.Second)) {
		t.Fatal("barrier", d.ID)
	}
}
