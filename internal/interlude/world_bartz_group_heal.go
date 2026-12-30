package interlude

import (
	"os"
	"time"
)

func bartzGroupHealEnabled() bool { return os.Getenv("L2SOLO_BARTZ_GROUP_HEAL") == "1" }

// Support.act counts wounded party members, including the caster. CT0
// captures pets as additional beneficiaries, never as extra party members.
func (s *play) groupWounded(r *partyRoster, w *attackSkill, maxHP float64) int {
	hurt := 0
	for _, a := range r.members {
		if a.awaitingHeal() {
			continue
		}
		if a == s.actor {
			if s.health < .77*maxHP {
				hurt++
			}
			continue
		}
		p := s.peers[a.id]
		if p.actor != a {
			continue
		}
		v := s.chantPeer(p, w)
		if v != nil && v.maxHP > 0 && float64(v.hp) < .77*float64(v.maxHP) && s.healRange(w, v.point, 0, true) {
			hurt++
		}
	}
	return hurt
}

// Support.cast tries Major Group Heal before Greater Group Heal. CT0
// handles 1027 as self-only, so it cannot satisfy a party request.
func (s *play) groupHealReady(now time.Time, base template, d skillDefinition) bool {
	w := d.Attack
	if d.disabled || w == nil || w.id != d.ID || w.rank != d.DisplayLevel || w.rank < 1 ||
		!finitePositive(w.heal) || w.hit <= 0 || w.reuse <= 0 || w.initial < 0 || w.cost <= 0 || !s.canCastModifier(now, base, w) {
		return false
	}
	switch w.id {
	case 1402:
		return w.rank <= 5 && w.area == 750 && w.consumeID == 3031 && w.consumeCount == 4 && s.count(3031) >= 4
	case 1219:
		return w.rank <= 33 && w.area == 1000 && finitePositive(w.hot) && w.consumeID == 0
	}
	return false
}

func (t *huntingParty) bartzGroupHeal(now time.Time) (bool, error) {
	var caster *play
	var skill int32
	for _, s := range t.members {
		if !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.controlled(now, false) || len(s.move.path) != 0 || s.closingOn != nil {
			continue
		}
		r := s.actor.roster()
		if r == nil || len(r.members) < 3 {
			continue
		}
		base := s.base()
		for _, d := range s.learned {
			if !partyHeal(d.ID) || !s.groupHealReady(now, base, d) || s.groupWounded(r, d.Attack, base.hp) < 3 {
				continue
			}
			if caster == nil || d.ID == 1402 && skill != 1402 {
				caster, skill = s, d.ID
			}
		}
	}
	// A reachable patient below 34% takes precedence if a direct heal
	// is available. Otherwise the group spell can still save the party.
	if caster == nil || t.bartzPatient(now).critical {
		return false, nil
	}
	err := caster.partySkill(now, caster.actor.id, skill)
	return len(caster.pending) > 0, err
}
