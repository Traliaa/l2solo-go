package interlude

import (
	"testing"
	"time"
)

func TestMirageTrigger(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 4)
	now := time.Now()
	a.target = b.actor.id
	a.publishPeer()
	b.boosts = map[int32]herbEffect{445: {id: 445, until: now.Add(time.Minute)}}
	b.triggerMirage(a.actor, now, func(int) int { return 81 })
	tickShield(t, a, now)
	if a.target == 0 {
		t.Fatal("failed roll")
	}
	b.triggerMirage(a.actor, now, func(int) int { return 80 })
	tickShield(t, a, now)
	if a.target != 0 {
		t.Fatal("did not lose target")
	}
}
