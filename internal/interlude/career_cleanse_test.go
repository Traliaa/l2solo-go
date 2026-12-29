package interlude

import (
	"testing"
	"time"
)

func TestCleanseLimit(t *testing.T) {
	s := &play{}
	now := time.Now()
	for i := int32(1); i <= 12; i++ {
		s.applyModifier(now.Add(time.Duration(i)*time.Millisecond), herbEffect{id: i, cleansable: i != 12, until: now.Add(time.Minute)})
	}
	s.cleanse(now.Add(time.Second))
	if len(s.boosts) != 2 || s.boosts[1].id != 1 || s.boosts[12].id != 12 {
		t.Fatal(s.boosts)
	}
}
func checkCleanse(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	s.ready = time.Time{}
	s.target = s.actor.id
	s.applyModifier(now, herbEffect{id: 99999, cleansable: true, until: now.Add(time.Minute)})
	if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 1 || s.count(8874) != 0 {
		t.Fatal("cleanse cast")
	}
	h := s.pending[0]
	s.pending = nil
	if err := s.modifierImpact(h.at, h, 0); err != nil {
		t.Fatal(err)
	}
	if s.boosts[99999].id != 0 {
		t.Fatal("cleanse")
	}
}
