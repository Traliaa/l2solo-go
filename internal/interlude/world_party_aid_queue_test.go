package interlude

import (
	"testing"
	"time"
)

func TestPartyAidWaitsForQueuedHeal(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "")
	p, healer, guest := aidPair(t)
	now := time.Now()
	guest.health = 45
	guest.regen = now.Add(time.Minute)
	guest.publishPeer()
	if err := p.aid(now); err != nil || len(healer.pending) != 1 {
		t.Fatal("first heal", err)
	}
	tickShield(t, healer, healer.ready)
	if !guest.actor.awaitingHeal() || guest.health != 45 || healer.mp != 70 {
		t.Fatal("undelivered heal", guest.health, healer.mp)
	}
	later := now.Add(10 * time.Second)
	if err := p.aid(later); err != nil || len(healer.pending) != 0 || healer.mp != 70 {
		t.Fatal("duplicate cast before guest tick", err, len(healer.pending), healer.mp)
	}
	tickShield(t, guest, later)
	if guest.actor.awaitingHeal() || guest.health <= 45 {
		t.Fatal("missing delivery")
	}
	guest.health = 25
	guest.publishPeer()
	if err := p.aid(later.Add(time.Second)); err != nil || len(healer.pending) != 1 {
		t.Fatal("healer did not resume after delivery", err)
	}
}
