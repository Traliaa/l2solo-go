package interlude

import (
	"os"
	"time"
)

func bartzBuffsEnabled() bool { return os.Getenv("L2SOLO_BARTZ_BUFFS") == "1" }

// The recipient publishes active effect groups with the normal peer view.
// Shield and its starter version intentionally occupy the same slot.
func bartzBuffBit(group string) uint8 {
	switch group {
	case "PD_UP":
		return 1
	case "PA_UP":
		return 2
	case "ATTACK_TIME_DOWN":
		return 4
	case "CRITICAL_PROB_UP":
		return 8
	case "CRITICAL_DMG_UP":
		return 16
	case "CASTING_TIME_DOWN":
		return 32
	case "MA_UP":
		return 64
	}
	return 0
}

// BotParty.support/maintain, restricted to implemented CT0 ONE spells.
// Merge Shillien Elder's Empower into the caster list. Use Shield's
// starter variant only when the normal version is unavailable.
func bartzBuffOrder(class int32) []int32 {
	if bartzMage(classFamily(class)) {
		return []int32{1085, 1059, 1040, 1010}
	}
	return []int32{1086, 1068, 1077, 1242, 1040, 1010}
}

// A cast can land between the recipient's ticks. Do not repeat its group
// during the interval between delivery and the next published view.
func (a *participant) bartzBuffMask(now time.Time, v *peerView) uint8 {
	mask := v.partyBuffs
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	for _, delivery := range a.shields.pending {
		if now.Before(delivery.until) {
			mask |= bartzBuffBit(delivery.group)
		}
	}
	return mask
}

func (s *play) bartzBuffSkills(now time.Time) map[int32]*attackSkill {
	base := s.base()
	var spells map[int32]*attackSkill
	for _, d := range s.learned {
		w := d.Attack
		if d.disabled || !w.peerShield() || w.id != d.ID || w.rank != d.DisplayLevel || w.modifier == nil ||
			bartzBuffBit(w.modifier.group) == 0 || w.modifier.duration <= 0 || w.reach <= 0 || w.escape <= 0 ||
			w.hit <= 0 || w.reuse <= 0 || w.initial < 0 || w.cost <= 0 || !s.canCastModifier(now, base, w) ||
			float64(s.mp-w.initial-w.cost) < base.mp*.35 {
			continue
		}
		if spells == nil {
			spells = make(map[int32]*attackSkill)
		}
		spells[w.id] = w
	}
	return spells
}

// As in Support.critical, a casualty or severe injury takes precedence.
func bartzBuffEmergency(r *partyRoster) bool {
	hurt := 0
	for _, a := range r.members {
		v := a.view.Load()
		if v == nil || a.roster() != r {
			continue
		}
		if v.dead || float64(v.hp) < .32*float64(v.maxHP) ||
			(v.class == 16 || v.class == 97) && float64(v.mp) < .16*float64(v.maxMP) {
			return true
		}
		if float64(v.hp) < .57*float64(v.maxHP) {
			hurt++
		}
	}
	return hurt >= 3
}

func (t *huntingParty) bartzBuff(now time.Time) (bool, error) {
	for _, s := range t.members {
		if !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.controlled(now, false) ||
			len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.closingOn != nil || s.auto != nil {
			continue
		}
		r := s.actor.roster()
		if r == nil {
			continue
		}
		spells := s.bartzBuffSkills(now)
		if len(spells) == 0 {
			continue
		}
		if bartzBuffEmergency(r) || t.underAttack() {
			return false, nil
		}
		from := position(s.selected)
		// Keep the world's guest priority, then use stable roster order.
		for _, bot := range []bool{false, true} {
			for _, a := range r.members {
				if a.mapBot != bot || a.roster() != r || a.match.Load() != nil {
					continue
				}
				v := a.view.Load()
				if !v.selectable(from) || v.maxHP <= 0 {
					continue
				}
				distance := distance3(from, v.point)
				if a != s.actor {
					peer := s.peers[a.id]
					if distance >= 650 || peer.actor != a || peer.view == nil || peer.view.generation != v.generation || !s.game.geo.canSeeTarget(from, v.point) {
						continue
					}
				}
				active := a.bartzBuffMask(now, v)
				for _, id := range bartzBuffOrder(v.class) {
					w := spells[id]
					if w == nil || active&bartzBuffBit(w.modifier.group) != 0 || a != s.actor && distance >= float64(w.reach) {
						continue
					}
					err := s.partySkill(now, a.id, id)
					return len(s.pending) > 0, err
				}
			}
		}
	}
	return false, nil
}
