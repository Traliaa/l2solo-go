package interlude

import (
	"testing"
	"time"
)

func checkTouchLife(t *testing.T, d skillDefinition) {
	t.Helper()
	a, b := shieldPair(t, d, 20)
	now := time.Now()
	cls := b.game.classes[0]
	cls.hp = 2000
	b.game.classes[0] = cls
	a.health = 1215
	b.health = 10
	castShield(t, a, now)
	if len(a.pending) > 0 {
		t.Fatal("lethal sacrifice")
	}
	a.health = 1500
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("touch cast", a.target, b.actor.id)
	}
	h := a.pending[0]
	a.pending = nil
	if err := a.launchShield(h); err != nil {
		t.Fatal(err)
	}
	if len(a.pending) != 1 {
		t.Fatal("lost recipient")
	}
	h = a.pending[0]
	a.pending = nil
	if err := a.modifierImpact(h.at, h, 0); err != nil {
		t.Fatal(err)
	}
	tickShield(t, b, h.at)
	if a.health != 285 || b.health != 1010 || b.healAmount(100) != 130 {
		t.Fatal("touch", a.health, b.health, b.healAmount(100))
	}
	b.tickDots(h.at.Add(3330 * time.Millisecond))
	if b.health < 1176 || b.health > 1177 {
		t.Fatal("touch periodic", b.health)
	}
	b.expireBoosts(h.at.Add(120 * time.Second))
	if b.healAmount(100) != 100 {
		t.Fatal("touch expiry")
	}
}
