package interlude

import (
	"os"
	"time"
)

// RaidCoach.cover starts only after admission. Initial pulls still require
// a free boss and guards, and all CT0 ownership checks remain in pick.
func (r *bartzRaid) coachEnabled() bool {
	return r.boss != nil && r.target != nil && r.tank != nil && r.tank.worldBot && !r.tank.qaPilot &&
		r.tank.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_RAID_COACH") == "1"
}

func (r *bartzRaid) healerThreat(n *npc) bool {
	tank := r.mainTank()
	from, to := position(tank.selected), n.location()
	if n.raid != r.boss.raid || tank.visible[n.id] != n || distance3(from, to) > 540 || absDelta(from.z, to.z) >= 145 ||
		!tank.game.geo.canSeeTarget(from, to) || !tank.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
		return false
	}
	a := botEnemy(n)
	if a == nil || !a.mapBot || !r.ally(a) {
		return false
	}
	if r.mass == nil {
		return a == r.medic.actor && r.medic.health > 0
	}
	// All teams rank guards using the same front tank and channel medics.
	for _, p := range r.mass.teams {
		if medic := p.raid.medic; p.raid.mass == r.mass && medic != nil && medic.actor == a && medic.health > 0 {
			return true
		}
	}
	return false
}

func (r *bartzRaid) releaseTarget(s *play, now time.Time) error {
	if len(s.pending) > 0 && r.coachEnabled() {
		// Deselect cancels casts and paid hits. Stop only the repeat attack
		// and let partyReady admit the next command after impact.
		return s.stopAttack()
	}
	return s.action(packet{0x37}.short(0), now)
}

func (r *bartzRaid) coverHealer(n *npc, now time.Time) (bool, error) {
	s := r.tank
	if !s.partyReady(now) || s.controlled(now, false) || s.physicalMuted(now) || s.closingOn != nil ||
		len(s.move.path) != 0 || len(s.move.remaining) != 0 {
		return false, nil
	}
	for _, d := range s.base().skills {
		w := s.readyTaunt(d, 28, now)
		if w == nil || w.aura || w.area != 0 || w.reach <= 0 || distance3(position(s.selected), n.location()) > float64(w.reach) || !s.canUsePhysical(now, w) {
			continue
		}
		// GetAgro can also call nearby faction allies. Skip it if that could
		// drag in an unrelated NPC. A normal attack remains available.
		if len(n.data.AI.Clans) > 0 {
			for _, other := range s.visible {
				if other != nil && other != n && other.monster() && other.raid != r.boss.raid && alliedGuards(n, other) &&
					distance3(n.location(), other.location()) <= float64(n.data.AI.HelpRange) {
					return false, nil
				}
			}
		}
		if live, free, _ := r.status(n); !live || !free {
			return true, nil
		}
		if err := s.stopAttack(); err != nil {
			return false, err
		}
		err := s.partySkill(now, n.id, 28)
		return len(s.pending) > 0 || s.closingOn != nil, err
	}
	return false, nil
}
