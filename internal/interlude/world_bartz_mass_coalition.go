package interlude

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// RaidBoard + RaidVote. The Strategy Guide holder proposes a living CT0
// boss. A second clan leader must still accept on a later world tick.
// Neither the watch nor huntClaims confers CT0 raid or loot privileges.
type raidCoalition struct {
	travelled, retried bool
	watch              raidWatch
	proposed, start    time.Time
	confirmed          bool
	seats              [2]bartzSeat
	clans              [2]clanRecord
}

func clanSeat(s bartzSeat) bool {
	for _, m := range s.party.members {
		if m.actor.clan.id != 0 || m.actor.clan.leader {
			return true
		}
	}
	return false
}

// Caller holds Game.mu. Check the real party leader, not the first bot
// in the simulation's iteration order. A replacement roster revokes both votes.
func (c *raidCoalition) sameClans(g *Game, now time.Time) bool {
	for i, seat := range c.seats {
		p, l, r := seat.party, seat.leader, seat.raid.roster
		if !p.clanTeam(l) || l.actor.clan != c.clans[i] || r.members[0] != l.actor || r.campOrder.Load() != nil {
			return false
		}
		for j, s := range p.members {
			a := s.actor
			// A lethal hit clears presence until CT0 restores life. Keep the
			// seat only during regroup and only while the session is online.
			recovering := p.raid.regroup == c && s.health <= 0
			if !a.mapBot || !a.worldHunter || s.activeSlot != 0 || a.here.Load() == nil && !recovering || g.chat[a] == nil || a.roster() != r ||
				!slices.Contains(r.members, a) || a.clan.rank != c.clans[i].rank || a.deal != nil || now.Before(a.clanInvite.until) {
				return false
			}
			for _, prev := range p.members[:j] {
				if prev.actor == a {
					return false
				}
			}
		}
	}
	return true
}

func (c *raidCoalition) intact(g *Game, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return c.sameClans(g, now)
}

// A persistent world additionally vetoes offline extras and stale titles.
// Lock both clans in the same order, never while holding Game.mu.
func (c *raidCoalition) confirm(g *Game, now time.Time, second bool) (bool, error) {
	if !c.intact(g, now) {
		return false, nil
	}
	if g.db == nil {
		return g.q == nil, nil
	}
	if g.q == nil {
		return false, nil
	}
	seats := c.seats
	n := 1
	if second {
		n = 2
		if c.clans[0].id > c.clans[1].id {
			seats[0], seats[1] = seats[1], seats[0]
		}
	}
	lead := c.seats[0].leader
	ctx, cancel := context.WithTimeout(lead.ctx, 3*time.Second)
	defer cancel()
	err := lead.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		for _, s := range seats[:n] {
			if err := s.party.verifyBartzClan(ctx, q, s.leader); err != nil {
				return err
			}
		}
		return nil
	})
	if goodsRejected(err) {
		return false, nil
	}
	return err == nil, err
}

func (c *raidCoalition) cancel(now time.Time) {
	for _, seat := range c.seats {
		r := &seat.party.raid
		if r.coalition == c {
			r.coalition, r.plan = nil, nil
			r.retry = now.Add(time.Minute)
		}
	}
	c.rememberLoss(now)
}

func (w *worldTrio) proposeCoalition(seats []bartzSeat, now time.Time) (bool, error) {
	c := selectCoalition(seats)
	if c == nil {
		return false, nil
	}
	return w.scheduleCoalition(c, now)
}

func selectCoalition(seats []bartzSeat) *raidCoalition {
	var clans []bartzSeat
	for _, s := range seats {
		if s.party.clanTeam(s.leader) && s.party.focus == nil && s.raid.roster.campOrder.Load() == nil {
			clans = append(clans, s)
		}
	}
	selected := massSeats(clans)
	if len(selected) < 2 {
		return nil
	}
	a, b := selected[0], selected[1]
	first, second := a.leader.actor.clan, b.leader.actor.clan
	if first.id == second.id || strings.EqualFold(first.name, second.name) || a.raid.boss == nil || a.raid.boss != b.raid.boss {
		return nil
	}
	return &raidCoalition{watch: raidWatch{boss: a.raid.boss}, seats: [2]bartzSeat{a, b}, clans: [2]clanRecord{first, second}}
}

func (w *worldTrio) scheduleCoalition(c *raidCoalition, now time.Time) (bool, error) {
	c.watch.until = now.Add(10 * time.Second)
	c.proposed, c.confirmed = now, false
	earliest := now.Add(time.Second)
	c.start = earliest.Truncate(5 * time.Second)
	if c.start.Before(earliest) {
		c.start = c.start.Add(5 * time.Second)
	}
	for _, s := range c.seats {
		s.party.raid.coalition = c
		s.party.raid.plan = &c.watch
	}
	if ok, err := c.confirm(w.g, now, c.travelled); !ok {
		c.cancel(now)
		return false, err
	}
	if w.claims == nil {
		w.claims = make(huntClaims)
	}
	w.claims[c.watch.boss] = c.seats[0].party
	return true, nil
}

func (c *raidCoalition) refresh(w *worldTrio, now time.Time) []bartzSeat {
	b := c.watch.boss
	if !now.Before(c.watch.until) || !slices.Contains(w.g.mobiles, b) || b.raid.down.Load() ||
		w.claims[b] != nil && w.claims[b] != c.seats[0].party || !c.intact(w.g, now) || c.seats[0].leader.count(8871) < 1 {
		return nil
	}
	var seats []bartzSeat
	for _, old := range c.seats {
		p := old.party
		if p.raid.coalition != c || p.raid.plan != &c.watch || !slices.Contains(w.parties, p) || p.focus != nil || w.massBusy(p) {
			return nil
		}
		// The world loop owns the watch. Reuse normal admission, including KIT,
		// without letting a second mass or travel pass take the same seat.
		p.raid.plan = nil
		s, ok := w.massSeat(p, now)
		p.raid.plan = &c.watch
		if !ok || s.leader != old.leader || s.raid.roster != old.raid.roster || s.raid.tank != old.raid.tank ||
			s.raid.medic != old.raid.medic || s.raid.damage != old.raid.damage {
			return nil
		}
		s.distance = distance3(position(s.raid.tank.selected), b.location())
		s.raid.boss = b
		if s.distance > 700 {
			return nil
		}
		s.raid.target = s.raid.pick(w.claims, c.seats[0].party)
		if s.raid.target == nil {
			return nil
		}
		seats = append(seats, s)
	}
	// Recheck inter-party geometry and level span without changing the
	// proposing leader if a second Guide holder has moved closer.
	if !seats[0].compatible(seats[1], seats[0].low, seats[0].high) {
		return nil
	}
	return seats
}

func (w *worldTrio) advanceCoalitions(now time.Time, enabled bool) error {
	seen := map[*raidCoalition]bool{}
	for _, p := range w.parties {
		c := p.raid.coalition
		if c == nil || seen[c] {
			continue
		}
		seen[c] = true
		var seats []bartzSeat
		if enabled {
			seats = c.refresh(w, now)
		}
		if len(seats) != 2 {
			c.cancel(now)
			continue
		}
		if !c.confirmed || now.Before(c.start) {
			if !c.confirmed && now.After(c.proposed) {
				ok, err := c.confirm(w.g, now, true)
				if !ok {
					c.cancel(now)
					if err != nil {
						return err
					}
					continue
				}
				c.confirmed = true
			}
			if w.claims == nil {
				w.claims = make(huntClaims)
			}
			w.claims[c.watch.boss] = seats[0].party
			continue
		}
		ok, err := c.confirm(w.g, now, true)
		if !ok || !w.launchMass(seats, now, c) {
			c.cancel(now)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
