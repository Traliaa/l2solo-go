package interlude

import (
	"os"
	"time"
)

func bartzAidEnabled() bool { return os.Getenv("L2SOLO_BARTZ_AID") == "1" }

// AssistCall.act: only follow a nearby party member's committed pull.
// The world still checks claims, pathing and combat eligibility separately.
func (s *play) bartzAssist(peer knownPeer, v *peerView) bool {
	n := v.assistTarget
	from := position(s.selected)
	if peer.view == nil || peer.view.generation != v.generation || distance3(from, v.point) > 1800 ||
		n.data == nil || n.data.Type != "Monster" || n.raid != nil || n.castleGuard || n.castleTower ||
		distance3(from, n.location()) > 1150 || n.data.Level > s.base().level+4 {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hp > 0
}

// A launched heal may already be waiting for the recipient's next tick.
// Only the recipient may consume its inbox or change its own HP.
func (a *participant) awaitingHeal() bool {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	return a.shields.healing > 0
}

type aidChoice struct {
	caster                    *play
	patient                   *participant
	skill                     int32
	critical, attacked, medic bool
	score                     float64
	order                     int
	returnHelp                aidReturnChoice
}

func (c aidChoice) preferred(old aidChoice) bool {
	switch {
	case old.patient == nil:
		return true
	case c.critical != old.critical:
		return c.critical
	case c.attacked != old.attacked:
		return c.attacked
	case c.score != old.score:
		return c.score < old.score
	case c.returnHelp.rank != old.returnHelp.rank:
		return c.returnHelp.rank > old.returnHelp.rank
	case c.medic != old.medic:
		return c.medic
	default:
		return c.order < old.order
	}
}

// Support.act favours a bishop by eight and a tank by six percentage
// points. Treat critical HP separately so a role bonus cannot hide it.
func aidScore(v *peerView, ratio float64) float64 {
	switch v.class {
	case 16, 97:
		return ratio - .08
	case 5, 6, 20, 33, 90, 91, 99, 106:
		return ratio - .06
	}
	return ratio
}

func aidSpellOrder(id int32, urgent bool) int {
	switch id {
	case 1218:
		if urgent {
			return 0
		}
		return 1
	case 1015:
		if urgent {
			return 1
		}
		return 2
	case 1011:
		if urgent {
			return 2
		}
		return 0
	default:
		return 3
	}
}

func (s *play) aidThreat(a *participant) bool {
	for _, n := range s.visible {
		if n != nil && n.data != nil && n.monster() && botEnemy(n) == a {
			return true
		}
	}
	return false
}

func (s *play) aidSpells(now time.Time, base template) []*attackSkill {
	var out []*attackSkill
	for _, d := range base.skills {
		w := d.Attack
		if d.disabled || !w.peerShield() || w.id == 1013 || !finitePositive(w.heal) || w.id != d.ID || w.rank != d.DisplayLevel {
			continue
		}
		if w.reach > 0 && w.escape > 0 && w.cost > 0 && w.initial >= 0 && w.hit > 0 && w.reuse > 0 && s.canCastModifier(now, base, w) {
			out = append(out, w)
		}
	}
	return out
}

// Evaluate every eligible healer before selecting one CT0 cast for the
// group. Use the actual, resolved ranks and ordinary peer spell pipeline.
func (t *huntingParty) bartzPatient(now time.Time) aidChoice {
	var best aidChoice
	for _, s := range t.members {
		if !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.controlled(now, false) || len(s.move.path) != 0 || s.closingOn != nil {
			continue
		}
		r := s.actor.roster()
		if r == nil {
			continue
		}
		base := s.base()
		spells := s.aidSpells(now, base)
		if len(spells) == 0 {
			continue
		}
		from := position(s.selected)
		medic := s.selected.ClassID == 16 || s.selected.ClassID == 97
		threatened := supportDanger(s, base.hp)
		for _, a := range r.members {
			v := a.view.Load()
			if a.roster() != r || a.match.Load() != nil || !v.selectable(from) || v.maxHP <= 0 {
				continue
			}
			ratio := float64(v.hp) / float64(v.maxHP)
			if ratio >= .81 || a.awaitingHeal() {
				continue
			}
			distance := distance3(from, v.point)
			if a != s.actor {
				p := s.peers[a.id]
				if threatened || p.actor != a || p.view == nil || p.view.generation != v.generation || distance > 600 || !s.game.geo.canSeeTarget(from, v.point) {
					continue
				}
			}
			c := aidChoice{caster: s, patient: a, critical: ratio < .34, attacked: ratio < .52 && s.aidThreat(a), medic: medic, score: aidScore(v, ratio)}
			if !a.mapBot {
				c.returnHelp = s.aidReturnChoice(r, a, now)
			}
			for _, w := range spells {
				if a != s.actor && distance >= float64(w.reach) {
					continue
				}
				c.skill, c.order = w.id, aidSpellOrder(w.id, ratio < .52)
				if c.preferred(best) {
					best = c
				}
			}
		}
	}
	return best
}

func (t *huntingParty) bartzHeal(now time.Time) (bool, error) {
	best := t.bartzPatient(now)
	if best.patient == nil {
		return false, nil
	}
	if !best.returnHelp.valid(best.caster, best.patient, now) {
		return false, nil
	}
	err := best.caster.partySkill(now, best.patient.id, best.skill)
	if err == nil && len(best.caster.pending) > 0 && best.returnHelp.rank == 2 {
		best.returnHelp.consume(best.caster.game, best.patient)
	}
	return len(best.caster.pending) > 0, err
}
