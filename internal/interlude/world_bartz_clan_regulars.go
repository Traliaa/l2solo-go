package interlude

import (
	"os"
	"time"
)

const clanRegularsFlag = "L2SOLO_BARTZ_CLAN_REGULARS"

// Regulars.proven. One shared pull updates both notebook counters. Only
// directed meetup links prove that each current session actually led.
func (w *worldTrio) clanRegular(a, b *participant) bool {
	return w.memory[bartzPair{a.id, b.id}].n >= 2 && w.memory[bartzPair{b.id, a.id}].n >= 2 &&
		w.meetupLinked(a, b) && w.meetupLinked(b, a)
}

// Called after bartzClanParty has verified the founder and idle trio.
// Only break a tie among eligible recruits. Keep party order and leadership.
func (w *worldTrio) clanRecruitChoice(p *huntingParty, lead *play, now time.Time, promises bool) *play {
	roles := w.clanRolesEnabled()
	regulars := os.Getenv(clanRegularsFlag) == "1" && w.meetupsEnabled()
	var first *play
	for _, mate := range p.members {
		if mate == lead || mate.actor.clan.id != 0 || mate.actor.clan.leader || absDelta(lead.base().level, mate.base().level) > bartzPartySpan {
			continue
		}
		if promises && w.g.guildPromised(mate.actor, now) {
			continue
		}
		if first == nil {
			if !roles && !regulars {
				return mate
			}
			first = mate
			continue
		}
		// In a trio there are at most two eligible partners. Preserve the
		// protected sessions and compare proven ties before class coverage.
		if !w.meetupHunter(lead) || !w.meetupHunter(first) || !w.meetupHunter(mate) {
			return first
		}
		if regulars {
			a, b := w.clanRegular(lead.actor, first.actor), w.clanRegular(lead.actor, mate.actor)
			if a != b {
				if b {
					return mate
				}
				return first
			}
		}
		if roles && p.preferClanRole(lead, first, mate) {
			return mate
		}
	}
	return first
}
