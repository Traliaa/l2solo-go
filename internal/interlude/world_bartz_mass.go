package interlude

import (
	"errors"
	"os"
	"slices"
	"time"
)

// RaidSeats keeps a healer in every group. CT0 world trios already have
// their own invitations and loot rotations, so admit only complete teams.
type bartzSeat struct {
	party     *huntingParty
	raid      bartzRaid
	leader    *play
	low, high int32
	distance  float64
}

type bartzMass struct {
	coalition       *raidCoalition
	teams           []*huntingParty
	commander, tank *play
	target          *npc
	view            *channelView // immutable, replaced by CT0 on any membership change
	rally           point
	gathering       bool
}

func (w *worldTrio) massBusy(p *huntingParty) bool {
	return w.peerTrade.busy(p) || bartzStallBusy(p) || w.giranTravelBusy(p)
}

func (w *worldTrio) massSeat(p *huntingParty, now time.Time) (bartzSeat, bool) {
	return w.raidSeat(p, now, false)
}

func (w *worldTrio) raidSeat(p *huntingParty, now time.Time, preparing bool) (bartzSeat, bool) {
	var seat bartzSeat
	if p.raid.boss != nil || p.raid.travel != nil || p.raid.plan != nil || len(p.members) != 3 || p.members[0].game != w.g {
		return seat, false
	}
	check := p.bartzRaidReady
	if preparing {
		check = p.raidRosterReady
	}
	r, ready := check(now)
	if !ready || p.underAttack() {
		return seat, false
	}
	seat.party, seat.raid, seat.low = p, r, maximumPlayerLevel
	for _, s := range p.members {
		if s.actor.pendingInvite.Load() || s.actor.inRoom.Load() {
			return seat, false
		}
		if s.actor == r.roster.members[0] {
			seat.leader = s
		}
		level, _ := s.qaLevelXP()
		seat.low, seat.high = min(level, seat.low), max(level, seat.high)
	}
	return seat, seat.leader != nil && seat.high-seat.low <= 7
}

// RaidBoard + RaidVote: prefer the nearest eligible guide holder and
// collect up to fifteen compatible trios. Only CT0 grants loot priority,
// after its own 45-character threshold and first qualifying hit.
func massSeats(seats []bartzSeat) []bartzSeat {
	slices.SortFunc(seats, func(a, b bartzSeat) int {
		if a.distance < b.distance {
			return -1
		}
		if a.distance > b.distance {
			return 1
		}
		return int(a.leader.actor.id - b.leader.actor.id)
	})
	for _, lead := range seats {
		if lead.leader.count(8871) < 1 {
			continue
		}
		group := []bartzSeat{lead}
		low, high := lead.low, lead.high
		for _, s := range seats {
			if !lead.compatible(s, low, high) {
				continue
			}
			low, high = min(low, s.low), max(high, s.high)
			group = append(group, s)
			if len(group) == 15 {
				break
			}
		}
		if len(group) >= 2 {
			return group
		}
	}
	return nil
}

func (lead bartzSeat) compatible(s bartzSeat, low, high int32) bool {
	if s.party == lead.party || max(high, s.high)-min(low, s.low) > 7 {
		return false
	}
	to := position(lead.raid.tank.selected)
	for _, member := range s.party.members {
		from := position(member.selected)
		if distance3(from, to) > 700 || !member.game.geo.huntSight(from, to) || !member.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
			return false
		}
	}
	return true
}

// Do not start a fight while a second trio is still on its way.
// Each member moves through the ordinary packet handler on its own turn.
func (m *bartzMass) gather(p *huntingParty, now time.Time) (bool, error) {
	if !m.gathering {
		return false, nil
	}
	waiting := false
	for _, q := range m.teams {
		for _, s := range q.members {
			from, to := position(s.selected), m.rally
			if len(s.move.path) != 0 || len(s.move.remaining) != 0 {
				waiting = true
				continue
			}
			if distance3(from, to) <= 450 {
				continue
			}
			waiting = true
			if q != p || !s.partyReady(now) || s.controlled(now, true) || !s.game.geo.huntSight(from, to) ||
				!s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
				continue
			}
			if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
				return true, err
			}
		}
	}
	m.gathering = waiting
	return waiting, nil
}

// Bartz requires the commander's Strategy Guide for both the invitation
// and its acceptance. The bot loop owns these bags. Keep Game.mu across
// both actions so a player's invitation cannot replace the bot's.
func openMassChannel(seats []bartzSeat, now time.Time, coalition *raidCoalition) *channelView {
	lead := seats[0].leader
	g := lead.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if coalition != nil && !coalition.sameClans(g, now) {
		return nil
	}
	for _, seat := range seats {
		for _, s := range seat.party.members {
			if s.actor.roster() != seat.raid.roster || s.actor.cc != nil || s.actor.invite != nil || !s.actor.mapBot {
				return nil
			}
		}
		if g.named(packet{}.text(seat.leader.actor.name)) != seat.leader.actor {
			return nil
		}
	}
	for _, seat := range seats[1:] {
		a := seat.leader.actor
		if !g.match(lead.actor, 13, packet{}.text(a.name), now, lead.count(8871) > 0) ||
			!g.match(a, 14, packet{}.ints(1), now, lead.count(8871) > 0) {
			if lead.actor.invite != nil {
				g.clearInvite(lead.actor, false)
			}
			if lead.actor.cc != nil {
				g.match(lead.actor, 0xaa, packet{}.ints(93), now, false)
			}
			return nil
		}
	}
	return lead.actor.looters.Load()
}

func (m *bartzMass) close(now time.Time) error {
	g := m.commander.game
	g.mu.Lock()
	if a := m.commander.actor; a != nil && a.mapBot && a.cc == m.view.channel && a.cc.commander.Load() == a.id {
		g.match(a, 0xaa, packet{}.ints(93), now, false)
	} else {
		// If leadership changed, leave only through our own bot leaders.
		for _, p := range m.teams {
			for _, s := range p.members {
				if a := s.actor; a != nil && a.mapBot && a.cc == m.view.channel && a.roster() != nil && a.roster().members[0] == a {
					g.match(a, 0xaa, packet{}.ints(96), now, false)
				}
			}
		}
	}
	g.mu.Unlock()
	var err error
	for _, p := range m.teams {
		if p.raid.mass == m {
			if m.gathering {
				for _, s := range p.members {
					if path := s.move.path; s.worldBot && s.ownsCharacter() && len(path) > 0 && path[len(path)-1] == m.rally && s.shieldWalk == nil {
						err = errors.Join(err, s.send(s.stopMoving()))
					}
				}
			}
			p.raid.mass = nil
			err = errors.Join(err, p.leaveBartzRaid(now))
		}
	}
	if m.coalition != nil {
		m.coalition.rememberLoss(now)
	}
	return err
}

func (w *worldTrio) bartzMass(now time.Time) error {
	enabled := w.g != nil && w.g.server.ID == 1 && !w.qa && os.Getenv("L2SOLO_BARTZ_MASS") == "1"
	coalitions := enabled && os.Getenv("L2SOLO_BARTZ_COALITION") == "1"
	seen := map[*bartzMass]bool{}
	for _, p := range w.parties {
		m := p.raid.mass
		if m == nil || seen[m] {
			continue
		}
		seen[m] = true
		if m.coalition != nil && (!coalitions || !m.coalition.intact(w.g, now)) {
			if err := m.close(now); err != nil {
				return err
			}
			continue
		}
		for _, q := range m.teams {
			if !enabled || !slices.Contains(w.parties, q) || q.raid.mass != m || w.massBusy(q) || !q.raidIntact(now) || q.raid.boss.raid.down.Load() {
				if err := m.close(now); err != nil {
					return err
				}
				break
			}
		}
	}
	if err := w.advanceCoalitions(now, coalitions); err != nil {
		return err
	}
	if !enabled || len(w.parties) < 2 {
		return nil
	}
	for _, boss := range w.g.mobiles {
		if boss.raid == nil || boss.raid.boss != boss || boss.data.Type != "RaidBoss" || boss.raid.down.Load() || w.claims[boss] != nil {
			continue
		}
		var seats []bartzSeat
		for _, p := range w.parties {
			if len(p.members) != 3 || w.massBusy(p) || p.members[0].visible[boss.id] != boss {
				continue
			}
			s, ok := w.massSeat(p, now)
			if !ok {
				continue
			}
			s.distance = distance3(position(s.raid.tank.selected), boss.location())
			s.raid.boss = boss
			if s.distance <= 700 {
				if s.raid.target = s.raid.pick(w.claims, p); s.raid.target != nil {
					seats = append(seats, s)
				}
			}
		}
		if len(seats) < 2 {
			continue
		}
		if coalitions {
			reserved, err := w.proposeCoalition(seats, now)
			if err != nil {
				return err
			}
			if reserved {
				continue
			}
			seats = slices.DeleteFunc(seats, clanSeat)
		}
		if selected := massSeats(seats); len(selected) >= 2 {
			w.launchMass(selected, now, nil)
		}
	}
	return nil
}

func (w *worldTrio) launchMass(selected []bartzSeat, now time.Time, c *raidCoalition) bool {
	view := openMassChannel(selected, now, c)
	if view == nil {
		return false
	}
	lead := selected[0]
	boss := lead.raid.boss
	m := &bartzMass{coalition: c, commander: lead.leader, tank: lead.raid.tank, target: lead.raid.target, view: view, rally: position(lead.raid.tank.selected), gathering: true}
	for _, s := range selected {
		p := s.party
		m.teams = append(m.teams, p)
		s.raid.mass, s.raid.target = m, lead.raid.target
		s.raid.deadline, s.raid.pullUntil = now.Add(5*time.Minute), now.Add(20*time.Second)
		p.raid, p.focus = s.raid, boss
	}
	openRaidLoot(boss, m.teams)
	if w.claims != nil {
		w.claims[boss] = lead.party
	}
	return true
}
