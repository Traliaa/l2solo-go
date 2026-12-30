package interlude

import (
	"os"
	"slices"
	"time"
	"weak"
)

func (w *worldTrio) meetupsEnabled() bool {
	return !w.qa && w.g != nil && w.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_MEETUPS") == "1" && bartzMemoryEnabled()
}

// The persistent CT0 notebook records every ordered pair, not the actual
// leader. Keep separate evidence for the lifetime of these two sessions.
// Never infer a return link from a shared reward or hold a session open.
type bartzMeetups map[bartzPair][2]weak.Pointer[participant]

func (w *worldTrio) meetupHunter(s *play) bool {
	return s != nil && s.game == w.g && s.worldBot && !s.qaPilot && !s.localMapBot &&
		s.ownsSessionCharacter() && s.actor.mapBot && !bartzProtected(s) && s.bartzClanAccount()
}

func (w *worldTrio) rememberMeetup(p *huntingParty, r *bartzPullRecord, gained [3]bool) {
	group := r.meetupRoster
	if group.channelPool || len(group.members) != len(p.members) || r.count != len(p.members) {
		return
	}
	leader := -1
	for i, s := range p.members {
		if !w.meetupHunter(s) || s.actor.roster() != group || !slices.Contains(group.members, s.actor) || s.actor.looters.Load() != nil ||
			slices.Contains(r.ids[:i], s.actor.id) {
			return
		}
		if s.actor == group.members[0] {
			leader = i
		}
	}
	if leader < 0 {
		return
	}
	if w.g.bartzReferralEnabled() {
		w.rememberReferrals(p, r, gained)
	}
	if !w.meetupsEnabled() {
		return
	}
	a := group.members[0]
	for i, s := range p.members {
		if i == leader || s.actor.id == a.id {
			continue
		}
		key := bartzPair{a.id, s.actor.id}
		if !gained[leader] || !gained[i] || r.outcome.reward() <= 0 {
			delete(w.meetups, key)
			continue
		}
		if w.meetups == nil {
			w.meetups = make(bartzMeetups)
		}
		if _, known := w.meetups[key]; !known && len(w.meetups) >= bartzMemoryLimit {
			// The notebook has already evicted any displaced pairs.
			for pair := range w.meetups {
				if _, ok := w.memory[pair]; !ok {
					delete(w.meetups, pair)
				}
			}
		}
		w.meetups[key] = [2]weak.Pointer[participant]{weak.Make(a), weak.Make(s.actor)}
	}
}

func (w *worldTrio) meetupLinked(a, b *participant) bool {
	if a.id == b.id || w.memory.score(a.id, b.id) <= 0 {
		return false
	}
	link := w.meetups[bartzPair{a.id, b.id}]
	return link[0].Value() == a && link[1].Value() == b
}

// Game.mu protects invitations, room and chat membership. Session combat
// state is owned by formTeams' world loop. No per-candidate storage reads.
func (w *worldTrio) meetupReadyLocked(s *play, now time.Time) bool {
	if !w.meetupHunter(s) || !s.partyReady(now) || s.auto != nil || s.closingOn != nil || s.closingSpell != nil ||
		s.controlled(now, false) || now.Before(s.woundedUntil) || s.store != nil || s.stall != nil || s.errand != nil ||
		s.managing || s.arrival != nil || s.bazaar.visit != nil || len(s.move.path) != 0 || len(s.move.remaining) != 0 {
		return false
	}
	a := s.actor
	return a.worldHunter && w.g.chat[a] != nil && a.matchLevel() > 0 && !a.pendingInvite.Load() && a.invite == nil &&
		a.room == nil && a.cc == nil && a.deal == nil && a.match.Load() == nil && a.offenseUntil.Load() <= now.UnixNano()
}

// Meetups.select / linked only breaks a tie for seat three. Do not rank
// links against each other: two proven candidates retain queue order.
func (w *worldTrio) preferMeetup(p *huntingParty, queue []*play, at int, fit bartzPartyFit, clans bartzClans) {
	if len(p.members) != 2 || p.trip != nil || p.focus != nil || p.raid.boss != nil || p.raid.travel != nil || p.raid.plan != nil {
		return
	}
	lead, mate, first := p.members[0], p.members[1], queue[at]
	now := time.Now()
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	if !w.meetupReadyLocked(lead, now) || !w.meetupReadyLocked(mate, now) || !w.meetupReadyLocked(first, now) {
		return
	}
	a, b, c := lead.actor, mate.actor, first.actor
	r := a.roster()
	if a.id == b.id || a.id == c.id || b.id == c.id || c.roster() != nil || b.roster() != r ||
		r != nil && (r.channelPool || len(r.members) != 2 || r.members[0] != a || r.members[1] != b || r.campOrder.Load() != nil) {
		return
	}
	clan := clans[lead].clan
	if clan != 0 && clans[first].clan == clan || w.meetupLinked(b, c) {
		return
	}
	l := c.matchLevel()
	if max(a.matchLevel(), b.matchLevel(), l)-min(a.matchLevel(), b.matchLevel(), l) > bartzPartySpan {
		return
	}
	score := w.memory.score(a.id, c.id)
	for i, s := range queue {
		if i == at || !w.meetupHunter(s) || s.actor.id == a.id || s.actor.id == b.id || s.actor.id == c.id ||
			fit != nil && fit[first] != fit[s] || s.actor.matchLevel() != l || clan != 0 && clans[s].clan == clan ||
			w.memory.score(a.id, s.actor.id) != score || !w.meetupLinked(b, s.actor) {
			continue
		}
		if s.actor.roster() == nil && w.meetupReadyLocked(s, now) {
			queue[at], queue[i] = s, first
			return
		}
	}
}
