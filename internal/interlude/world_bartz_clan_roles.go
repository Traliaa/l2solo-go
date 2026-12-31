package interlude

import "os"

const clanRolesFlag = "L2SOLO_BARTZ_CLAN_ROLES"

func (w *worldTrio) clanRolesEnabled() bool {
	return os.Getenv(clanRolesFlag) == "1" && w.bartzClanWorkEnabled("L2SOLO_BARTZ_CLAN_RECRUIT")
}

// RolePlan.cover and improves count each CT0 role once. Only the current
// party's clan core is known here. Never infer the jobs of offline members.
func (p *huntingParty) preferClanRole(lead, first, next *play) bool {
	var covered [3]bool
	for _, s := range p.members {
		if s == lead || s.actor.bartzClanID() == lead.actor.id {
			covered[fieldRole(s)] = true
		}
	}
	a, b := fieldRole(first), fieldRole(next)
	if covered[a] != covered[b] {
		return !covered[b]
	}
	// RolePlan.protect adapted to the two spots around a CT0 leader.
	// Resolve only the missing healer versus damage tie. Keep queue order
	// when the frontline would otherwise lose its place.
	return !covered[2] && a == 1 && b == 2
}
