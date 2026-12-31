package interlude

import "time"

// One standard CT0 target per observation. Only world-owned bots are sampled.
// A player joining the party never adds their identity to the notebook.
type bartzPullRecord struct {
	banterRoster *partyRoster
	review       *bartzReviewTeam
	meetupRoster *partyRoster
	target       *npc
	started      time.Time
	count        int
	ids          [3]int32
	xp           [3]int64
	hp, mp       [3]float64
	outcome      bartzOutcome
}

func (w *worldTrio) observeBartzPull(p *huntingParty, now time.Time) {
	if w.officerEnabled() {
		w.witnessOfficer(p, now)
		w.observeOfficer(p, now)
	}
	if len(p.members) > 0 && p.members[0].banter.reply != nil {
		w.finishBanter(p, now)
	}
	if len(p.members) < 2 || len(p.members) > 3 || p.trip != nil {
		p.observation = nil
		return
	}
	r := p.observation
	if r != nil && (r.outcome.timeout || r.outcome.died) {
		if r.target == p.focus {
			return // One failure per fight, even if the group keeps attacking.
		}
		p.observation, r = nil, nil
	}
	if r == nil {
		n := p.focus
		if n == nil || n.data == nil || n.data.Type != "Monster" || n.raid != nil || n.castleGuard || n.castleTower || n.dwarfOwner != 0 || n.data.Reward.XP <= 0 {
			return
		}
		r = &bartzPullRecord{target: n, started: now, count: len(p.members)}
	}
	p.observation = nil
	if r.count != len(p.members) || now.Before(r.started) {
		return
	}
	group := p.members[0].actor.roster()
	if group == nil {
		return
	}
	if r.ids[0] == 0 && w.trackBartzPeers() {
		r.meetupRoster = group
	}
	if r.ids[0] == 0 {
		if w.banterEnabled() && len(group.members) == len(p.members)+1 {
			r.banterRoster = group
		}
		if team, ok := w.clanReviewTeam(p); ok {
			r.review = &team
		}
	} else if r.review != nil && !r.review.matches(p, group) {
		r.review = nil
	}
	n := r.target
	n.mu.Lock()
	dead, enemy := n.hp <= 0, n.enemy()
	n.mu.Unlock()
	if !dead && enemy != nil && enemy.roster() != group {
		return
	}
	shared, eligible := 0, 0
	var gained [3]bool
	for i, s := range p.members {
		if !s.worldBot || !s.inside || s.actor.roster() != group || s.actor.match.Load() != nil || s.selected == nil {
			return
		}
		id := s.selected.ObjectID
		// A later party member may have landed the killing blow after this
		// member's tick. Only publishAward exposes committed XP at that point.
		xp := s.selected.Xp
		if award := s.actor.progress.Load(); award != nil {
			xp = max(xp, award.Xp)
		}
		if r.ids[i] != 0 && r.ids[i] != id {
			return
		}
		base := s.base()
		hp := min(1., max(0., s.health/max(1., float64(base.hp))))
		mp := min(1., max(0., float64(s.mp)/max(1., float64(base.mp))))
		if r.ids[i] == 0 {
			if dead || s.health <= 0 {
				return
			}
			r.ids[i], r.xp[i], r.hp[i], r.mp[i] = id, xp, hp, mp
		}
		if xp > r.xp[i] {
			gained[i] = true
			shared++
			eligible++
		} else if base.level < 80 {
			eligible++
		}
		medic := fieldRole(s) == 2
		r.outcome.hpLoss = max(r.outcome.hpLoss, r.hp[i]-hp)
		if medic || bartzMage(classFamily(s.selected.ClassID)) {
			r.outcome.mpLoss = max(r.outcome.mpLoss, r.mp[i]-mp)
		}
		r.outcome.danger = r.outcome.danger || hp < .35
		r.outcome.died = r.outcome.died || s.health <= 0
		r.outcome.onHealer = r.outcome.onHealer || medic && enemy == s.actor
	}
	r.outcome.seconds = now.Sub(r.started).Seconds()
	r.outcome.shared = float64(shared) / float64(max(1, eligible))
	switch {
	case r.outcome.died:
		p.observation = r
	case dead:
		if shared == 0 {
			return
		}
		r.outcome.kills = 1
	case n != p.focus:
		return
	case r.outcome.seconds >= 90:
		r.outcome.timeout = true
		p.observation = r
	default:
		p.observation = r
		return
	}
	for _, leader := range r.ids[:r.count] {
		for _, member := range r.ids[:r.count] {
			if leader != member {
				w.rememberPartner(bartzPair{leader, member}, r.outcome)
			}
		}
	}
	if r.review != nil {
		w.reviewClanPull(p, r, gained, now)
	}
	if r.banterRoster != nil && r.banterRoster == group {
		w.startBanter(p, r, gained, now)
	}
	if r.meetupRoster != nil && r.meetupRoster == group && w.trackBartzPeers() {
		w.rememberMeetup(p, r, gained)
	}
}
