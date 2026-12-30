package interlude

import (
	"slices"
	"time"
)

// RaidBoard holds both seats before RaidTransit sets out. Keep the same
// leaders and roster pointers through approach, ballot, combat and retry.
func (c *raidCoalition) travelReady(w *worldTrio, now time.Time) bool {
	b := c.watch.boss
	if !slices.Contains(w.g.mobiles, b) || b.raid.down.Load() || !c.intact(w.g, now) || c.seats[0].leader.count(8871) < 1 {
		return false
	}
	for _, s := range c.seats {
		p := s.party
		if !slices.Contains(w.parties, p) || w.massBusy(p) || p.trip != nil || p.focus != nil || p.underAttack() {
			return false
		}
		for _, m := range p.members {
			if m.actor.pendingInvite.Load() || m.actor.inRoom.Load() || m.actor.match.Load() != nil || m.actor.looters.Load() != nil {
				return false
			}
		}
	}
	return true
}

func (w *worldTrio) departCoalition(c *raidCoalition, now time.Time) error {
	c.travelled = true
	if c.travelReady(w, now) {
		if v := w.planTransit(c.watch.boss, c.seats[:], now); v != nil {
			ok, err := c.confirm(w.g, now, true)
			if err != nil {
				return err
			}
			if ok {
				v.coalition = c
				for _, s := range c.seats {
					s.party.raid.travel = v
				}
				return v.advance(w, now)
			}
		}
	}
	for _, s := range c.seats {
		s.party.raid.retry = now.Add(time.Minute)
	}
	return nil
}

// Only an intention for other bot planners in this tick. Real players
// retain full access and their damage or channel rights veto our next step.
func (v *bartzTransit) advance(w *worldTrio, now time.Time) error {
	if err := v.step(w, now); err != nil {
		return err
	}
	if c := v.coalition; c != nil && c.seats[0].party.raid.travel == v {
		if w.claims == nil {
			w.claims = make(huntClaims)
		}
		w.claims[v.boss] = c.seats[0].party
	}
	return nil
}

// RaidRetry, bounded to one attempt in the same encounter. The ordinary
// pulse invokes recoverMember before bartzRaidPulse, so a dead member still
// requires an actual resurrection cast or the normal CT0 town restart.
func (c *raidCoalition) rememberLoss(now time.Time) {
	if !c.travelled || c.retried || c.watch.boss.raid.down.Load() {
		return
	}
	lost := false
	for _, s := range c.seats {
		p := s.party
		if p.raid.boss != nil || p.raid.plan != nil || p.raid.travel != nil || !p.clanTeam(s.leader) {
			return
		}
		for _, m := range p.members {
			if m.actor.roster() != s.raid.roster {
				return
			}
			lost = lost || m.health <= 0
		}
	}
	if !lost {
		return
	}
	c.retried = true
	// A CT0 town restart restores 65% HP. Allow time for natural
	// regeneration to reach the normal 90% admission threshold.
	c.watch.until = now.Add(9 * time.Minute)
	for _, s := range c.seats {
		r := &s.party.raid
		r.plan, r.regroup = &c.watch, c
		r.retry = now.Add(time.Minute)
	}
}

func (c *raidCoalition) endRegroup(now time.Time, resuming bool) {
	for _, s := range c.seats {
		r := &s.party.raid
		if r.regroup == c {
			r.regroup, r.plan = nil, nil
			if !resuming {
				r.retry = now.Add(time.Minute)
			}
		}
	}
}

func (c *raidCoalition) regroupReady(w *worldTrio, now time.Time) (waiting, valid bool) {
	if !now.Before(c.watch.until) || !c.travelReady(w, now) {
		return false, false
	}
	for i, seat := range c.seats {
		p := seat.party
		if p.raid.regroup != c || p.raid.plan != &c.watch || !seat.transitTarget(c.watch.boss, w.claims) {
			return false, false
		}
		r, ready := p.bartzRaidReady(now)
		if !ready {
			waiting = true
			continue
		}
		if r.roster != seat.raid.roster || r.tank != seat.raid.tank || r.damage != seat.raid.damage || r.medic != seat.raid.medic ||
			distance3(position(r.tank.selected), c.watch.boss.location()) > 2400 {
			return false, false
		}
		r.boss = c.watch.boss
		c.seats[i].raid = r
	}
	if !waiting && !c.seats[0].compatible(c.seats[1], c.seats[0].low, c.seats[0].high) {
		return false, false
	}
	return waiting, true
}

func (w *worldTrio) advanceRegroups(now time.Time, enabled bool, reserved map[*npc]bool) error {
	seen := map[*raidCoalition]bool{}
	for _, p := range w.parties {
		c := p.raid.regroup
		if c == nil || seen[c] {
			continue
		}
		seen[c] = true
		if !enabled {
			c.endRegroup(now, false)
			continue
		}
		waiting, valid := c.regroupReady(w, now)
		if !valid {
			c.endRegroup(now, false)
			continue
		}
		if waiting || reserved[c.watch.boss] {
			continue
		}
		c.endRegroup(now, true)
		reserved[c.watch.boss] = true
		if err := w.departCoalition(c, now); err != nil {
			return err
		}
	}
	return nil
}
