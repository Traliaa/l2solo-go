package interlude

import (
	"testing"
	"time"
)

func checkGate(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	s.ready = time.Time{}
	// The learned definition keeps the XML costs. Only the final payment uses the caster modifiers.
	stats, _, _ := s.attributes()
	if cost := stats.castDefinition(d).Attack.cost; cost != 54 {
		t.Fatal("modified MP", cost)
	}
	before := s.mp
	if d.Attack.cost != 57 || d.Attack.initial != 227 {
		t.Fatal("base MP", d.Attack)
	}
	cast := func() {
		if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	cast()
	if len(s.pending) != 1 || s.count(8615) != 0 || s.mp != before-227 || s.skillReuse[1429] != now.Add(600*time.Second) {
		t.Fatal("Gate Chant start", s.mp, before, s.count(8615), s.skillReuse[1429])
	}
	for range 2 {
		h := s.pending[0]
		s.pending = nil
		if err := s.elementImpact(h, h.at, nil); err != nil {
			t.Fatal(err)
		}
	}
	if s.mp != before-227-54 {
		t.Fatal("Gate Chant cost", s.mp, before)
	}
	s.ready = time.Time{}
	cast()
	if len(s.pending) != 0 || s.mp != before-227-54 {
		t.Fatal("Gate Chant repeated")
	}
}
func TestPartyCallEligibility(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	g := &gateZones{}
	a.game.callZones = g
	b.game.callZones = g
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	a.peers = nil
	a.callParty()
	_, in := b.actor.shields.take()
	if len(in) != 1 || in[0].gate == nil {
		t.Fatal("remote party")
	}
	c := in[0].gate
	if !b.acceptsCall(c, now) {
		t.Fatal("eligible")
	}
	b.actor.markOffense(now)
	b.actor.markOffense(now.Add(-time.Minute))
	if b.acceptsCall(c, now) || !b.acceptsCall(c, now.Add(16*time.Second)) {
		t.Fatal("combat")
	}
	now = now.Add(16 * time.Second)
	b.actor.party.Store(nil)
	if b.acceptsCall(c, now) {
		t.Fatal("left")
	}
	b.actor.party.Store(r)
	b.health = 0
	if b.acceptsCall(c, now) {
		t.Fatal("dead")
	}
}
func TestGateZones(t *testing.T) {
	z := territory{Min: -1, Max: 1, Nodes: []xy{{0, 0}, {0, 10}, {10, 10}, {10, 0}}}
	g := gateZones{caster: []territory{z}}
	at := point{5, 5, 1}
	if g.permits(at, true) || !g.permits(at, false) {
		t.Fatal("caster-only")
	}
	g.both = g.caster
	if g.permits(at, false) || !g.permits(point{5, 5, 2}, true) {
		t.Fatal("shared exclusion")
	}
}
