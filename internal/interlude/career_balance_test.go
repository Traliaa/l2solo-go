package interlude

import (
	"math"
	"testing"
	"time"
)

func checkBalance(t *testing.T, d skillDefinition) {
	t.Helper()
	a, b := shieldPair(t, d, 20)
	cls := a.game.classes[0]
	cls.hp = 1000
	a.game.classes[0] = cls
	b.game.classes[0] = cls
	a.health, b.health = 900, 100
	a.mp = 500
	roster := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(roster)
	b.actor.party.Store(roster)
	a.publishPeer()
	b.publishPeer()
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("balance cast")
	}
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if math.Abs(a.health-500) > .001 || math.Abs(b.health-500) > .001 {
		t.Fatal("balance", a.health, b.health)
	}
}
func TestBalancePetLimit(t *testing.T) {
	v := blessingPet()
	share := lifeShare{hp: 90, cap: 100, petID: v.id, petHP: 10, petCap: 100}
	d := share.inRange(point{}, v, 750).delta(.5)
	if d.pet != 40 || d.hp != -40 {
		t.Fatal(d)
	}
	v.pos.x = 800
	if share.inRange(point{}, v, 750).petID != 0 {
		t.Fatal("distant pet")
	}
}
