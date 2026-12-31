package interlude

import "time"

func (s *play) controlled(now time.Time, movement bool) bool {
	if movement && s.trial.poison > now.UnixMilli() && s.trial.poison != 0 {
		return true
	}
	for _, h := range s.boosts {
		if now.Before(h.until) && (h.group == "SLEEP" || h.group == "STUN" || h.group == "PARALYZE" || h.id == 367 || h.id == 441 || movement && (h.group == "ROOT_MAGICALLY" || h.id == 368)) {
			return true
		}
	}
	return false
}

// CT0 Root stops movement. Stun and Paralyze additionally abort attacks and casts.
func (s *play) controlPackets(group string) []packet {
	if group != "ROOT_MAGICALLY" && group != "SLEEP" && group != "STUN" && group != "PARALYZE" && group != "TURN_STONE" {
		return nil
	}
	s.closingOn, s.closingSpell = nil, nil
	s.shieldWalk = nil
	s.picking = 0
	s.approaching = 0
	out := []packet{s.stopMoving()}
	if group != "ROOT_MAGICALLY" {
		out = append(out, s.interruptCombat()...)
	}
	return out
}
func (s *play) interruptCombat() []packet {
	c := s.selected
	var out []packet
	if len(s.pending) > 0 {
		out = append(out, packet{0x49}.ints(c.ObjectID))
	}
	s.pending = nil
	if s.auto != nil {
		out = append(out, packet{0x2c}.ints(c.ObjectID))
	}
	s.auto = nil
	s.autoNext = time.Time{}
	s.ready = time.Time{}
	return out
}

func scaledRun(base int32, boosts map[int32]herbEffect) int32 {
	if siegeGuard(boosts) {
		base = base * 5 / 4
	}
	for _, h := range boosts {
		if h.stat == "runSpdMul" {
			return int32(float64(base) * h.amount)
		}
	}
	return base
}

// PlayerStatus.reduceHp wakes sleepers and gives non-periodic damage
// a one-in-ten chance to break an existing stun before new effects land.
func (s *play) monsterDamage(amount float64, now time.Time, roll func(int32) int32) []packet {
	if s.invincible(now) {
		return nil
	}
	changed := false
	for id, h := range s.boosts {
		if h.group == "SLEEP" || h.group == "STUN" && roll(10) == 0 {
			delete(s.boosts, id)
			changed = true
		}
	}
	out := s.takeDamageAt(amount, now)
	if amount > 0 {
		out = append(out, s.farmRescue(now)...)
	}
	if changed && s.health > 0 {
		out = append(out, s.effects(now))
	}
	return out
}
