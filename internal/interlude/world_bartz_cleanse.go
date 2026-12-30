package interlude

import (
	"os"
	"time"
)

// Immutable observations from the owner's boost list. Priority is the
// abnormal level checked by CT0 cureSlot, not the monster skill rank.
type partyAilment struct {
	until    int64
	priority int32
}

func (a *partyAilment) observe(effect herbEffect) {
	if !effect.cleansable || effect.priority < 0 || effect.until.IsZero() {
		return
	}
	if expiry := effect.until.UnixNano(); expiry > a.until || expiry == a.until && effect.priority > a.priority {
		a.until, a.priority = expiry, effect.priority
	}
}

// Use the learned CT0 DispelBySlot limit, including its resolved rank
// table. Ignore effects that expire before the projected hit.
func (a partyAilment) removable(hit time.Time, limit int32) bool {
	return a.until != 0 && a.until > hit.UnixNano() && a.priority <= limit
}

func (a *participant) pendingCure() bool {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	return a.shields.cure > 0 || a.shields.bleed > 0
}

func (s *play) cleanseReady(now time.Time, base template, d skillDefinition) bool {
	w := d.Attack
	if d.disabled || !w.peerShield() || w.id != d.ID || w.rank != d.DisplayLevel || w.cure <= 0 ||
		w.reach <= 0 || w.escape <= 0 || w.hit <= 0 || w.reuse <= 0 || w.initial < 0 || w.cost <= 0 || !s.canCastModifier(now, base, w) {
		return false
	}
	return w.id == 1012 || w.id == 1020 && finitePositive(w.heal)
}

// Support.act / dispel: prefer the patient with the lowest adjusted HP.
// Cure Poison is sufficient for poison alone. Vitalize can clear both
// slots in a single cast. Delivery goes through the recipient's session.
func (t *huntingParty) bartzCleanse(now time.Time) (bool, error) {
	if os.Getenv("L2SOLO_BARTZ_CLEANSE") != "1" {
		return false, nil
	}
	var caster *play
	var patient *participant
	var skill int32
	best, bestOrder := 2., 3
	for _, s := range t.members {
		if !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.controlled(now, false) || len(s.move.path) != 0 || s.closingOn != nil {
			continue
		}
		r := s.actor.roster()
		if r == nil {
			continue
		}
		base := s.base()
		if !finitePositive(base.mp) || float64(s.mp) <= base.mp*.24 {
			continue
		}
		from := position(s.selected)
		for _, d := range s.learned {
			if (d.ID != 1012 && d.ID != 1020) || !s.cleanseReady(now, base, d) {
				continue
			}
			w := d.Attack
			delay, _ := s.magicCharge(int32(float64(w.hit) * 333 / float64(base.mSpeed)))
			hit := now.Add(time.Duration(delay) * time.Millisecond)
			for _, a := range r.members {
				v := a.view.Load()
				if a.roster() != r || a.match.Load() != nil || !v.selectable(from) || v.maxHP <= 0 {
					continue
				}
				poison, bleed := v.poison.removable(hit, w.cure), w.id == 1020 && v.bleeding.removable(hit, w.cure)
				if !poison && !bleed || a.pendingCure() {
					continue
				}
				if a != s.actor {
					p := s.peers[a.id]
					distance := distance3(from, v.point)
					if p.actor != a || p.view == nil || p.view.generation != v.generation || distance > 600 || distance >= float64(w.reach) || !s.game.geo.canSeeTarget(from, v.point) || supportDanger(s, base.hp) {
						continue
					}
				}
				order := 2
				if poison && bleed {
					order = 0
				} else if w.id == 1012 {
					order = 1
				}
				score := aidScore(v, float64(v.hp)/float64(v.maxHP))
				if score < best || score == best && order < bestOrder {
					best, bestOrder, caster, patient, skill = score, order, s, a, w.id
				}
			}
		}
	}
	if caster == nil {
		return false, nil
	}
	err := caster.partySkill(now, patient.id, skill)
	return len(caster.pending) > 0, err
}
