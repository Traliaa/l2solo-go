package interlude

import (
	"os"
	"time"
)

// Support.java, Support.recharge. Rank injured mana pools by fraction,
// preferring bishops and then other casters. Preserve enough MP to heal.
func rechargeNeed(v *peerView) (score, reserve float64, needed bool) {
	if v.maxMP <= 0 || v.mp < 0 || v.knowsRecharge || v.farmProtected {
		return 0, 0, false
	}
	ratio := float64(v.mp) / float64(v.maxMP)
	class := classFamily(v.class)
	switch {
	case class == 16:
		reserve = .30
		if ratio < .20 {
			reserve = .15
		}
		return ratio - .45, reserve, ratio < .65
	case bartzMage(class):
		return ratio - .15, .30, ratio < .50
	default:
		return ratio, .30, ratio < .25
	}
}

// Respect CT0's learned ranks, including the first four before promotion.
func (s *play) rechargeRank(now time.Time, base template) *attackSkill {
	class := classFamily(s.selected.ClassID)
	for _, d := range s.learned {
		w := d.Attack
		if d.ID != 1013 || d.disabled || w == nil || w.id != d.ID || w.rank != d.DisplayLevel || w.rank < 1 || w.rank > 32 {
			continue
		}
		if class != 30 && class != 43 && !firstCombatSkill(class, w.id, w.rank) {
			continue
		}
		if w.magicLevel > 0 && finitePositive(w.heal) && w.initial >= 0 && w.cost > 0 && w.reach > 0 && w.escape > 0 &&
			w.hit > 0 && w.reuse > 0 && s.canCastModifier(now, base, w) {
			return w
		}
	}
	return nil
}

func (a *participant) awaitingRecharge() bool {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	for _, delivery := range a.shields.pending {
		if delivery.recharge != nil {
			return true
		}
	}
	return false
}

// Only the peer's session can apply the delivered mana. partySkill also
// rechecks the target and the ordinary cast and launch conditions.
func (t *huntingParty) bartzRecharge(now time.Time) (bool, error) {
	if os.Getenv("L2SOLO_BARTZ_RECHARGE") != "1" {
		return false, nil
	}
	var caster *play
	var target *participant
	best := 1.0
	for _, s := range t.members {
		if !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.controlled(now, false) || len(s.move.path) != 0 || s.closingOn != nil {
			continue
		}
		r := s.actor.roster()
		if r == nil {
			continue
		}
		base := s.base()
		w := s.rechargeRank(now, base)
		if w == nil || !finitePositive(base.mp) || supportDanger(s, base.hp) {
			continue
		}
		left := float64(s.mp - w.initial - w.cost)
		from := position(s.selected)
		for _, a := range r.members {
			if a == s.actor || a.roster() != r || a.match.Load() != nil {
				continue
			}
			peer, v := s.peers[a.id], a.view.Load()
			if peer.actor != a || peer.view == nil || !v.selectable(from) || v.generation != peer.view.generation {
				continue
			}
			score, reserve, needed := rechargeNeed(v)
			if !needed || score >= best || left < base.mp*reserve || manaByLevel(w.heal, v.level, w.magicLevel) <= 0 {
				continue
			}
			reach := float64(w.reach) + base.radius[s.selected.Sex] + v.radius
			if distance3(from, v.point) > 400 || distance2(from, v.point) >= reach || !s.game.geo.canSeeTarget(from, v.point) || a.awaitingRecharge() {
				continue
			}
			best, caster, target = score, s, a
		}
	}
	if caster == nil {
		return false, nil
	}
	err := caster.partySkill(now, target.id, 1013)
	return len(caster.pending) > 0, err
}
