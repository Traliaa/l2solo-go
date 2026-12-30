package interlude

import (
	"testing"
	"time"
)

func TestSpoilFestival(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 21)
	now := time.Now()
	w := &attackSkill{id: 302, rank: 1, magicLevel: 28, area: 200, minTargets: 9, extraTargets: 10, escape: 400, cost: 73, hate: 268}
	primary := s.visible[29]
	low := func(int) int { return 0 }
	if n := len(s.spellTargets(primary, w, now, func(k int) int { return k - 1 })); n != 18 {
		t.Fatal(n)
	}
	targets := s.spellTargets(primary, w, now, low)
	if len(targets) != 9 {
		t.Fatal(len(targets))
	}
	targets[1].spoil = &spoilClaim{owner: 99}
	targets[2].data.Level = 60
	targets[3].hp = 0
	h := impact{spell: w, targets: targets}
	if err := s.elementImpact(h, now, low); err != nil {
		t.Fatal(err)
	}
	if s.mp != 427 || primary.spoil == nil || primary.spoil.owner != s.actor.id || primary.hp != 10000 || targets[1].spoil.owner != 99 || targets[2].spoil != nil || targets[3].spoil != nil || targets[2].hate[s.actor] != 269 {
		t.Fatal("spoil, MP or threat")
	}
	old := primary.spoil
	if s.festivalClaim(primary, w, now, low) != 357 || primary.spoil != old {
		t.Fatal("replaced existing claim")
	}
}
