package interlude

import (
	"testing"
	"time"
)

func guardAura() skillDefinition {
	return skillDefinition{ID: 18, DisplayLevel: 1, Attack: &attackSkill{id: 18, rank: 1, aura: true, area: 200, escape: 200, hate: 3594, activation: 60, cost: 50, hit: 900, reuse: 3000}}
}
func TestWorldPartySafeAura(t *testing.T) {
	d := guardAura()
	s := spellFixture(t, d, 2)
	r := &partyRoster{members: []*participant{s.actor}}
	s.actor.party.Store(r)
	defer s.actor.party.Store(nil)
	a, b := s.visible[29], s.visible[30]
	a.provoke(s.actor)
	now := time.Now()
	if s.safeHateAura(now, d.Attack, a) {
		t.Fatal("neutral add")
	}
	outsider := &participant{id: 999}
	outsider.here.Store(&presence{})
	b.provoke(outsider)
	if s.safeHateAura(now, d.Attack, a) {
		t.Fatal("other party")
	}
	outsider.party.Store(r)
	if !s.safeHateAura(now, d.Attack, a) {
		t.Fatal("party targets")
	}
}
