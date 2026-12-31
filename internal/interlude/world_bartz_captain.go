package interlude

import (
	"os"
	"strings"
	"time"
)

const captainFlag = "L2SOLO_BARTZ_CAPTAIN"

// CT0 already transfers leadership on disconnect. Keep only a one-shot
// review of the exact duo that inherited the party and its loot cursor.
type captainReview struct {
	group   *partyRoster
	started time.Time
}

type captainLoss struct {
	party *huntingParty
	prior *partyRoster
}

func (w *worldTrio) captainEnabled() bool {
	return !w.qa && w.g != nil && w.g.server.ID == 1 && os.Getenv(captainFlag) == "1"
}

func (w *worldTrio) captainExcluded(p *huntingParty) bool {
	return p.trip != nil || p.raid.boss != nil || p.raid.travel != nil || p.raid.mass != nil || p.raid.coalition != nil ||
		p.raid.plan != nil || p.raid.regroup != nil || p.raid.loot != nil || w.massBusy(p) || w.clanPlans.run != nil && w.clanPlans.run.party == p
}

// Game.mu protects channel, chat, trade and invite state. Never elect
// across a guest, a player order or a change of the original sessions.
func (w *worldTrio) captainRosterLocked(p *huntingParty, r *partyRoster) bool {
	if r == nil || r.channelPool || r.campOrder.Load() != nil || len(r.members) != len(p.members) {
		return false
	}
	for i, s := range p.members {
		if !w.meetupHunter(s) {
			return false
		}
		a := s.actor
		if a != r.members[i] || a.roster() != r || !a.worldHunter || a.here.Load() == nil || w.g.chat[a] == nil || w.g.chat[a] != s.inbox ||
			a.invite != nil || a.pendingInvite.Load() || a.publicParty != nil || a.match.Load() != nil || a.cc != nil || a.looters.Load() != nil || a.room != nil || a.waiting || a.deal != nil ||
			s.store != nil || s.stall != nil || s.managing || s.errand != nil || s.arrival != nil || s.bazaar.visit != nil || s.inSiege(s.battlefield) || s.huntWalk.defense != nil {
			return false
		}
	}
	return true
}

func (w *worldTrio) departingCaptains(n int) []captainLoss {
	if n < 2 || n >= len(w.members) || !w.captainEnabled() {
		return nil
	}
	kept := make(map[*play]bool, n)
	for _, s := range w.members[:n] {
		kept[s] = true
	}
	var out []captainLoss
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	for _, p := range w.parties {
		if len(p.members) != 3 || kept[p.members[0]] || !kept[p.members[1]] || !kept[p.members[2]] || w.captainExcluded(p) {
			continue
		}
		r := p.members[0].actor.roster()
		if w.captainRosterLocked(p, r) {
			out = append(out, captainLoss{p, r})
		}
	}
	return out
}

// Called only after leave has completed, while Game.mu is held.
func (l captainLoss) inherit() {
	r := l.prior.members[1].roster()
	if r != nil && len(r.members) == 2 && !r.channelPool && r.cursor == l.prior.cursor && r.mode == l.prior.mode &&
		r.members[0] == l.prior.members[1] && r.members[1] == l.prior.members[2] && r.members[1].roster() == r && l.prior.members[0].roster() == nil {
		l.party.captain = &captainReview{group: r}
	}
}

// Local CT0 preference: a fit knight, then a medic with an immediately
// castable heal, then a damage dealer. Equal scores keep the incumbent.
func (s *play) captainRank(now time.Time) int {
	b := s.base()
	if b.hp <= 0 || s.health < .66*b.hp || !s.partyReady(now) || s.controlled(now, false) || now.Before(s.woundedUntil) ||
		s.actor.awaitingHeal() || s.auto != nil || s.closingOn != nil || s.closingSpell != nil || s.picking != 0 || s.mount != 0 || s.seat != nil ||
		len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.fishingSession != nil || s.actor.offenseUntil.Load() > now.UnixNano() {
		return 0
	}
	role := s.captainRole(now, true)
	switch {
	case role.tank:
		return 3
	case role.healing && float64(s.mp) >= .15*b.mp:
		return 2
	case role.damage:
		return 1
	}
	return 0
}

func (w *worldTrio) reviewCaptain(p *huntingParty, now time.Time) error {
	v := p.captain
	p.captain = nil
	if !w.captainEnabled() || len(p.members) != 2 || w.captainExcluded(p) || p.underAttack() || p.coverTank != nil {
		return nil
	}
	a, b := p.members[0], p.members[1]
	g := w.g
	g.mu.Lock()
	valid := w.captainRosterLocked(p, v.group)
	g.mu.Unlock()
	if !valid || a.health <= 0 || b.health <= 0 || a.auto != nil || b.auto != nil || a.closingOn != nil || b.closingOn != nil || len(a.pending)+len(b.pending) > 0 {
		return nil
	}
	if v.started.IsZero() {
		v.started = now
		if p.focus != nil {
			if err := clearMissedMob(p.members, p.focus); err != nil {
				return err
			}
			p.focus = nil
		}
		p.response = huntResponse{}
		p.observation = nil
		p.coverMob = nil
	}
	elapsed := now.Sub(v.started)
	if elapsed < 0 || elapsed >= 10*time.Second {
		return nil
	}
	if elapsed < 2*time.Second {
		p.captain = v
		return nil
	}
	incumbent, other := a.captainRank(now), b.captainRank(now)
	if incumbent == 0 && other == 0 {
		p.captain = v
		return nil
	}
	if other <= incumbent {
		return nil
	}
	from, to := position(a.selected), position(b.selected)
	if distance3(from, to) >= 480 || !g.geo.huntSight(from, to) || !g.geo.canMoveToTarget(from, to, geoPolicy{}) || !g.geo.canMoveToTarget(to, from, geoPolicy{}) {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !w.captainRosterLocked(p, v.group) {
		return nil
	}
	for actor := range g.chat {
		if actor != b.actor && strings.EqualFold(actor.name, b.actor.name) {
			return nil
		}
	}
	if g.partyRequestLocked(a.actor, packet{0xd0}.short(4).text(b.actor.name), now) {
		p.members[0], p.members[1] = b, a
		p.resetMarch()
	}
	return nil
}
