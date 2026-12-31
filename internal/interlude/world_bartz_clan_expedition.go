package interlude

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// GuildCall adapted to one existing clan party. A claim is an intention,
// never a reservation against players. Combat remains in huntingParty.pulse.
type bartzClanRun struct {
	escort               *npc
	escortUntil, checked time.Time
	clan                 string
	members              [3]int32
	owners               [3]string
	party                *huntingParty
	leader               *play
	roster               *partyRoster
	target               *npc
	until                time.Time
}

func (w *worldTrio) tryBartzClanExpedition(now time.Time) (*huntingParty, error) {
	w.cancelBartzClanExpedition(now)
	if w.clanPlans.run != nil {
		return nil, nil
	}
	return w.clanPlan(now, clanExpeditionFlag, &w.clanPlans.expedition, w.startClanExpedition)
}

func (w *worldTrio) startClanExpedition(p *huntingParty, l *play, now time.Time) (bool, error) {
	if w.clanReviewPaused(p, now) {
		return false, nil
	}
	var best *npc
	for _, n := range l.visible {
		if w.clanObjective(p, n, now) && (best == nil || n.data.Reward.XP > best.data.Reward.XP || n.data.Reward.XP == best.data.Reward.XP && n.id < best.id) {
			best = n
		}
	}
	if best == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(l.ctx, 3*time.Second)
	defer cancel()
	if err := l.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := p.verifyBartzClan(ctx, q, l); err != nil {
			return err
		}
		if w.bartzClanWorkEnabled(clanSiegeWindowFlag) {
			return checkClanSiegeWindow(ctx, q, l.actor.id, now)
		}
		return nil
	}); err != nil {
		return false, err
	}
	if w.bartzClanParty(p, now, false) != l || !w.clanObjective(p, best, now) {
		return false, nil
	}
	w.launchClanRun(p, l, best, now)
	return true, nil
}

func (w *worldTrio) clanObjective(p *huntingParty, n *npc, now time.Time) bool {
	if n == nil || n.data == nil || !huntSpawn(n) || w.claims[n] != nil || p.priority(n, now) != 1 || p.response.avoid(n, now) {
		return false
	}
	to := n.location()
	for _, s := range p.members {
		from, level := position(s.selected), s.base().level
		if s.visible[n.id] != n || level > n.data.Level+3 || level+1 < n.data.Level || distance3(from, to) > 900 || absDelta(from.z, to.z) > 150 ||
			!w.g.geo.huntSight(from, to) || !w.g.geo.canMoveToTarget(from, to, geoPolicy{}) {
			return false
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hp > 0 && !n.resolving && n.homePath == nil && n.rights.channel == nil && n.victim == nil && len(n.hate) == 0 && len(n.damage) == 0
}

func (w *worldTrio) launchClanRun(p *huntingParty, l *play, n *npc, now time.Time) {
	if w.claims == nil {
		w.claims = make(huntClaims)
	}
	p.focus = n
	p.response.begin(n, p.members, now)
	w.claims[n] = p
	w.clanPlans.run = &bartzClanRun{party: p, leader: l, roster: l.actor.roster(), target: n, until: now.Add(45 * time.Second),
		clan: l.actor.clan.name, members: p.supplyMembers(), owners: p.supplyOwners()}
}

func (w *worldTrio) cancelBartzClanExpedition(now time.Time) {
	r := w.clanPlans.run
	if r == nil {
		return
	}
	p, n := r.party, r.target
	if r.escort != nil {
		n = r.escort
	}
	if w.bartzClanWorkEnabled(clanExpeditionFlag) && now.Before(r.until) && slices.Contains(w.parties, p) && p.focus == n &&
		p.trip == nil && p.raid.plan == nil && p.raid.boss == nil && p.raid.mass == nil && p.raid.travel == nil && p.clanTeam(r.leader) && r.sameRoster() {
		if w.bartzClanWorkEnabled(clanEscortFlag) {
			if w.clanEscort(r, now) {
				return
			}
		} else if r.escort == nil && p.priority(n, now) > 0 {
			return
		}
	}
	w.clanPlans.run = nil
	if p.focus == n {
		p.focus = nil
	}
	if w.claims[n] == p {
		delete(w.claims, n)
	}
}

func (r *bartzClanRun) sameRoster() bool {
	if r.roster == nil || len(r.roster.members) != 3 || r.roster.members[0] != r.leader.actor || r.roster.channelPool || r.roster.campOrder.Load() != nil {
		return false
	}
	for _, s := range r.party.members {
		if s.actor.roster() != r.roster || !slices.Contains(r.roster.members, s.actor) || s.actor.here.Load() == nil || s.health <= 0 {
			return false
		}
	}
	return true
}
