package interlude

import (
	"slices"
	"time"
)

const clanCrewFlag = "L2SOLO_BARTZ_CLAN_CREW"

// Crew.quiet and Crew.canChange. The real invitation is optional work.
// An ally outside the recruiting pair may still need immediate assistance.
type bartzRecruitCrew struct {
	party             *huntingParty
	leader, candidate *play
	roster            *partyRoster
}

func (c *bartzRecruitCrew) ready(w *worldTrio, now time.Time) bool {
	p, l, m, r := c.party, c.leader, c.candidate, c.roster
	if !w.bartzClanWorkEnabled("L2SOLO_BARTZ_CLAN_RECRUIT") || r == nil || len(r.members) != 3 || r.channelPool || r.campOrder.Load() != nil || len(p.members) != 3 ||
		l == m || !slices.Contains(p.members, l) || !slices.Contains(p.members, m) || l.actor == nil || m.actor == nil || l.actor != r.members[0] || l.actor.bartzClanID() != l.actor.id || !l.actor.clan.leader ||
		m.actor.clan.id != 0 || m.actor.clan.leader || p.focus != nil || p.trip != nil || p.resting || p.waitingParty {
		return false
	}
	for _, s := range p.members {
		if s == nil || s.game != w.g || !s.ownsSessionCharacter() || s.actor.roster() != r || !slices.Contains(r.members, s.actor) || !s.worldBot || s.qaPilot || s.localMapBot || s.health < s.base().hp*.32 {
			return false
		}
	}
	if p.scattered() || bartzBuffEmergency(r) || absDelta(l.base().level, m.base().level) > bartzPartySpan || w.g.bartzPromiseEnabled() && w.g.guildPromised(m.actor, now) {
		return false
	}
	guard := bartzClanPledge{leader: l, donor: m, roster: r, now: now}
	return guard.clanMembersSafe(p.members)
}

// Recheck the same roster after ClanRoster returns, before RequestJoinPledge.
func (c *bartzRecruitCrew) invite(w *worldTrio, now time.Time) (bool, error) {
	if !c.ready(w, now) {
		return false, nil
	}
	return c.leader.bartzClanInvite(c.candidate, now)
}
