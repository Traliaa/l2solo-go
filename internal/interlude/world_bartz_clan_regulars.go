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
	var first *play
	for _, mate := range p.members {
		if mate == lead || mate.actor.clan.id != 0 || mate.actor.clan.leader || absDelta(lead.base().level, mate.base().level) > bartzPartySpan {
			continue
		}
		if promises && w.g.guildPromised(mate.actor, now) {
			continue
		}
		if first == nil {
			if os.Getenv(clanRegularsFlag) != "1" || !w.meetupsEnabled() || !w.meetupHunter(lead) || !w.meetupHunter(mate) || w.clanRegular(lead.actor, mate.actor) {
				return mate
			}
			first = mate
			continue
		}
		if w.meetupHunter(mate) && w.clanRegular(lead.actor, mate.actor) {
			return mate
		}
	}
	return first
}
