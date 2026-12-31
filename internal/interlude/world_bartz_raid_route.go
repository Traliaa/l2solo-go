package interlude

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"
)

// One NORMAL link for an existing trio, then the ordinary RaidTransit walk.
// The same pinned gate/index/destination as the Giran planner prevents a
// changed price or a reordered menu from silently selecting another link.
type raidGate struct {
	giranLeg
	seat    bartzSeat
	boss    *npc
	penalty float64
	walk    float64
}

func (l *raidGate) boardable(s *play, now time.Time) bool {
	g, n := s.game, l.gate
	if !s.worldBot || s.qaPilot || s.localMapBot || g.server.ID != 1 || !s.stockReady(now) ||
		!s.partyReady(now) || s.visible[n.id] != n || n.data.Type != "Teleporter" || !strings.Contains(g.gateHTML, "%locations%") ||
		!hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
		return false
	}
	routes := g.gates[n.data.ID]
	if l.index < 0 || l.index >= len(routes) || routes[l.index] != l.dest {
		return false
	}
	level, money := s.base().level, s.count(57)
	price := l.fare(level)
	if !l.dest.allowed(level) || price <= 0 || price > money/10 || money-price < max(15000, stockReserve(level)) {
		return false
	}
	from, to := position(s.selected), n.location()
	return raidDistance(from, to) <= 160 && g.geo.canSeeTarget(from, to) && g.geo.canMoveToTarget(from, to, geoPolicy{})
}

func (l *raidGate) preflight(w *worldTrio, now time.Time) bool {
	p := l.seat.party
	if p.raid.routeBoss != nil || p.focus != nil || w.massBusy(p) || p.underAttack() || !l.seat.transitTarget(l.boss, w.claims) {
		return false
	}
	for _, s := range p.members {
		if !l.boardable(s, now) {
			return false
		}
	}
	at := l.landing()
	floor, ok := w.g.geo.entrySurface(at)
	if !ok || absDelta(floor.z, at.z) > 40 || w.g.bartzDamageAt(at) {
		return false
	}
	return w.planTransitFrom(l.boss, []bartzSeat{l.seat}, now, &at) != nil
}

func (w *worldTrio) raidRoute(s bartzSeat, bosses []*npc, now time.Time) *raidGate {
	if s.party.raid.routeBoss != nil || s.low <= 40 || s.party.focus != nil {
		return nil
	}
	var best *raidGate
	footpath := !w.qa && w.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_FOOTPATH") == "1"
	from := position(s.raid.tank.selected)
	for _, n := range s.raid.tank.visible {
		if n == nil || n.data == nil || n.data.Type != "Teleporter" || raidDistance(from, n.location()) > 160 {
			continue
		}
		for i, d := range w.g.gates[n.data.ID] {
			leg := giranLeg{gate: n, index: i, dest: d}
			if d.Fee <= 0 || !d.allowed(s.low) || !d.allowed(s.high) {
				continue
			}
			for _, b := range bosses {
				at := b.location()
				walk := raidDistance(leg.landing(), at)
				if walk < 850 || walk > 2000 {
					continue
				}
				direct := raidDistance(from, at)
				if direct < 4500 {
					continue
				}
				var penalty float64
				if footpath {
					penalty = footpathScore(leg.landing(), at, direct)
				}
				if best != nil && cmp.Or(cmp.Compare(d.Fee, best.dest.Fee), cmp.Compare(penalty, best.penalty), cmp.Compare(walk, best.walk),
					cmp.Compare(n.id, best.gate.id), cmp.Compare(i, best.index), cmp.Compare(b.id, best.boss.id)) >= 0 {
					continue
				}
				offer := &raidGate{giranLeg: leg, seat: s, boss: b, penalty: penalty, walk: walk}
				if offer.preflight(w, now) {
					best = offer
				}
			}
		}
	}
	return best
}

func (w *worldTrio) takeRaidRoute(l *raidGate, now time.Time) error {
	p := l.seat.party
	trip := w.raidJourney(l, now)
	if trip != nil {
		defer func() { w.travelLog.append(*trip) }()
	}
	if w.g.db == nil || w.g.q == nil || !slices.Contains(w.g.mobiles, l.boss) {
		return nil
	}
	fresh, ok := w.massSeat(p, now)
	if !ok || fresh.raid.roster != l.seat.raid.roster || !l.preflight(w, now) {
		return nil
	}
	// Each travelTo transaction belongs to one CT0 character. Pin the
	// attempt before the first payment, even on an uncertain commit result.
	// Never refund or move another character to hide a partial refusal.
	p.raid.routeBoss = l.boss
	p.raid.travelCheck = now.Add(time.Minute)
	if trip != nil {
		trip.started = true
	}
	for slot, s := range p.members {
		if !l.boardable(s, now) || !fresh.raid.member(s) || !fresh.transitTarget(l.boss, w.claims) || p.underAttack() {
			return nil
		}
		before := s.count(57)
		if err := s.visitGate(l.gate, l.index, now); err != nil {
			if trip != nil {
				trip.uncertain = true
			}
			return err
		}
		at := position(s.selected)
		after := s.count(57)
		landed := after < before && distance3(at, l.landing()) <= 180 && !w.g.bartzDamageAt(at)
		if trip != nil && after < before {
			trip.paid[slot] = before - after
			if landed {
				trip.landed++
			}
		}
		if !landed {
			return nil
		}
		s.huntWalk = huntWalk{}
		s.publishPeer()
		if err := s.syncNPCs(); err != nil {
			return err
		}
	}
	if v := w.planTransit(l.boss, []bartzSeat{fresh}, now); v != nil {
		p.raid.travel = v
		if trip != nil {
			trip.walking = true
		}
		return v.advance(w, now)
	}
	return nil
}
