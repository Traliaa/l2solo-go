package interlude

import "time"

// Vital Force is a sitting-only passive. A resting hunt plan does not
// change the character's posture or grant any regeneration by itself.
func qaVitalForce(class int32, d skillDefinition) bool {
	if d.ID != 148 || d.disabled || d.Mode != "P" || d.TargetKind != "SELF" || len(d.passive) != 2 || d.DisplayLevel < 1 {
		return false
	}
	switch class {
	case 45, 56:
		if d.DisplayLevel > 2 {
			return false
		}
	case 46, 57:
		if d.DisplayLevel > 8 {
			return false
		}
	default:
		return false
	}
	for i, op := range d.passive {
		if op.when != "resting" || op.stat != [2]string{"regHp", "regMp"}[i] || op.multiply || !finitePositive(op.value) {
			return false
		}
	}
	return true
}

func (p *huntingParty) qaCanRest(s *play, now time.Time) bool {
	if !s.qaPilot || !s.worldBot || !s.ownsCharacter() || len(p.members) != 1 || p.members[0] != s ||
		p.focus != nil || p.trip != nil || p.raid.boss != nil || p.raid.travel != nil || s.actor.match.Load() != nil || s.actor.roster() != nil ||
		s.stall != nil || s.store != nil || s.fishingSession != nil || s.mount != 0 || s.relax != nil || s.errand != nil || s.arrival != nil ||
		s.auto != nil || s.closingOn != nil || s.picking != 0 || s.shieldWalk != nil || len(s.pending) != 0 || now.Before(s.ready) ||
		len(s.move.path)+len(s.move.remaining) != 0 || s.controlled(now, false) || p.underAttack() {
		return false
	}
	// Do not pause emergency actions under periodic damage.
	for _, effect := range s.boosts {
		if effect.period > 0 && !effect.next.IsZero() && now.Before(effect.until) {
			return false
		}
	}
	t := s.base()
	if t.level >= 50 || s.health >= .4*t.hp {
		return false
	}
	for _, d := range t.skills {
		if qaVitalForce(t.class, d) {
			return true
		}
	}
	return false
}

// Only use the existing low-HP stop. Never take over another sit command.
func (p *huntingParty) qaStartRest(s *play, now time.Time) error {
	if s.sitting || !p.qaCanRest(s, now) {
		return nil
	}
	err := s.actionButton(packet{0x1d}.ints(0))
	s.qaRestSeat = s.sitting
	return err
}

// Called after the normal life tick and before movement, trading or combat.
func (p *huntingParty) qaResumeRest(s *play, now time.Time) (bool, error) {
	if !s.qaRestSeat || !s.sitting || !s.worldBot || !s.ownsCharacter() || s.stall != nil || s.store != nil || s.relax != nil {
		s.qaRestSeat = false
		return false, nil
	}
	if p.qaCanRest(s, now) {
		p.resting = true
		return true, nil
	}
	err := s.actionButton(packet{0x1d}.ints(1))
	s.qaRestSeat = s.sitting
	return s.sitting, err
}
