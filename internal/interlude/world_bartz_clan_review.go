package interlude

import (
	"os"
	"slices"
	"time"
	"weak"
)

const clanReviewFlag = "L2SOLO_BARTZ_CLAN_REVIEW"

// CircleReview.repeated, check and blocked. CT0 scopes the pause to a
// single immutable party roster, without retaining disconnected accounts.
type bartzReviewTeam struct {
	roster weak.Pointer[partyRoster]
	leader int32
	clan   string
}

type bartzClanReview struct {
	team   bartzReviewTeam
	until  time.Time
	paused bool
}

func (t bartzReviewTeam) matches(p *huntingParty, group *partyRoster) bool {
	if group == nil || t.roster.Value() != group || group.channelPool || len(group.members) != 3 || len(p.members) != 3 || group.members[0].id != t.leader {
		return false
	}
	for i, s := range p.members {
		if s.actor == nil || s.actor.roster() != group || !slices.Contains(group.members, s.actor) || s.actor.looters.Load() != nil || s.actor.bartzClanID() != t.leader || s.actor.clan.name != t.clan || slices.Contains(p.members[:i], s) {
			return false
		}
	}
	return true
}

func (w *worldTrio) clanReviewTeam(p *huntingParty) (bartzReviewTeam, bool) {
	if os.Getenv(clanReviewFlag) != "1" || !bartzMemoryEnabled() || !w.bartzClanWorkEnabled(clanExpeditionFlag) || len(p.members) != 3 {
		return bartzReviewTeam{}, false
	}
	for _, s := range p.members {
		if !w.meetupHunter(s) || !s.actor.worldHunter {
			return bartzReviewTeam{}, false
		}
	}
	group := p.members[0].actor.roster()
	if group == nil || len(group.members) != 3 || group.members[0] == nil {
		return bartzReviewTeam{}, false
	}
	t := bartzReviewTeam{roster: weak.Make(group), leader: group.members[0].id, clan: p.members[0].actor.clan.name}
	return t, t.matches(p, group)
}

func (w *worldTrio) clanReviewPaused(p *huntingParty, now time.Time) bool {
	if len(w.clanPlans.reviews) == 0 {
		return false
	}
	team, ok := w.clanReviewTeam(p)
	if !ok {
		return false
	}
	entry, exists := w.clanPlans.reviews[team.leader]
	if !exists {
		return false
	}
	if entry.team != team || !now.Before(entry.until) {
		delete(w.clanPlans.reviews, team.leader)
		return false
	}
	return entry.paused
}

// Count real failed pulls, never extrapolate a streak from a lifetime
// average. observeBartzPull already suppresses duplicate terminal ticks.
func (w *worldTrio) reviewClanPull(p *huntingParty, r *bartzPullRecord, gained [3]bool, now time.Time) {
	team, ok := w.clanReviewTeam(p)
	if !ok || team != *r.review {
		return
	}
	reviews := w.clanPlans.reviews
	for id, entry := range reviews {
		if !now.Before(entry.until) || entry.team.roster.Value() == nil {
			delete(reviews, id)
		}
	}
	id := team.leader
	if !r.outcome.died && !r.outcome.timeout {
		if gained == [3]bool{true, true, true} && r.outcome.reward() > 0 {
			delete(reviews, id)
		}
		return
	}
	if reviews == nil {
		reviews = make(map[int32]bartzClanReview)
		w.clanPlans.reviews = reviews
	}
	prior, exists := reviews[id]
	if !exists && len(reviews) >= 512 {
		return
	}
	if prior.team == team && prior.paused {
		return
	}
	repeat := prior.team == team
	for _, member := range r.ids {
		if member != id && (w.memory.score(id, member) > -5 || w.memory.score(member, id) > -5) {
			repeat = false
		}
	}
	entry := bartzClanReview{team: team, until: now.Add(5 * time.Minute)}
	if repeat {
		entry.paused = true
		entry.until = now.Add(2 * time.Minute)
	}
	reviews[id] = entry
}
