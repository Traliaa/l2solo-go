package interlude

import "time"

// FrontArea uses Position.FRONT and excludes both side boundaries.
func inWrathFront(from, center, to point) bool {
	diff := absDelta(combatHeading(to, from), combatHeading(from, center))
	return diff > 0x6000 && diff < 0xa000
}

// Resolve only the server-authorized opponent. The area is measured around
// the primary NPC at selection. Launch checks the caster's effect range.
func (s *play) wrathPeer(w *attackSkill) knownPeer {
	probe := *w
	probe.area = w.escape
	return s.vengeanceTarget(&probe)
}

// The receiving session owns CP. Never use a stale value from a peer view.
func (s *play) applyWrath(percent int32, now time.Time, roll func(int32) int32) error {
	if percent <= 0 || percent > 100 || s.matchCP <= 0 {
		return nil
	}
	damage := int32(int64(s.matchCP) * int64(percent) / 100)
	s.matchCP -= damage
	t, _, _ := s.attributes()
	out := []packet{s.info()}
	if s.interruptMonsterBlow(now, float64(damage), t, roll) {
		out = append(out, packet{0x49}.ints(s.actor.id))
	}
	s.publishPeer()
	return s.send(out...)
}
