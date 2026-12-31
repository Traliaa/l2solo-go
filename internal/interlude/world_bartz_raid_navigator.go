package interlude

import (
	"os"
	"slices"
	"time"
)

func (w *worldTrio) navigatorEnabled() bool {
	return !w.qa && w.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_NAVIGATOR") == "1" && os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") == "1"
}

// advance shortens an immutable movement slice from the front. A command
// using another slice is independent even if its endpoint is identical.
func (v *bartzTransit) ownsRaidMove(s *play) bool {
	if v.trace == nil || len(s.move.path) == 0 {
		return true
	}
	path, trace := s.move.path, v.trace[s]
	return len(trace) > 0 && &trace[len(trace)-1] == &path[len(path)-1]
}

// Navigator.next / alternate. Repair only a stopped, previously issued
// walk, once per expedition. Never change its destination or timeout.
func (v *bartzTransit) replanRaid(w *worldTrio, now time.Time, interrupted []*play) bool {
	if !slices.Contains(w.g.mobiles, v.boss) || v.boss.raid.boss != v.boss || !w.g.raidApproach(v.boss, v.goal) {
		return false
	}
	for _, team := range v.teams {
		r, ready := team.party.bartzRaidReady(now)
		if !ready || r.roster != team.raid.roster || r.tank != team.raid.tank || r.damage != team.raid.damage || r.medic != team.raid.medic {
			return false
		}
		for _, s := range team.party.members {
			if s.localMapBot || s.game != w.g || s.actor.inRoom.Load() || s.closingSpell != nil || s.approaching != 0 || len(s.move.clickTail) != 0 {
				return false
			}
		}
	}
	// Keep the remaining legs of unaffected walkers. Commit all replacement
	// routes together only after the last stopped member has a valid path.
	paths := make([][]point, len(interrupted))
	for i, s := range interrupted {
		from := position(s.selected)
		if raidDistance(from, v.goal) > 2400 || w.g.bartzDamageAt(from) {
			return false
		}
		steps := w.g.raidPath(from, v.goal)
		if len(steps) == 0 || steps[len(steps)-1] != v.goal {
			return false
		}
		paths[i] = steps
	}
	for i, s := range interrupted {
		v.paths[s] = paths[i]
	}
	v.rerouted = true
	return true
}
