package interlude

import (
	"maps"
	"os"
	"slices"
	"time"
)

// Like Road and GiranVisit, these are short-lived intentions. Neither
// the fare nor the items are held outside the character's inventory.
type giranTravel struct {
	trips map[*play]*giranJourney
	retry map[int32]time.Time
	turn  int
	next  time.Time
}

type giranJourney struct {
	booking      *marketTrip
	cargo        goodsLine
	party        *huntingParty
	legs         []giranLeg
	spot         point
	until, stuck time.Time
	last         point
	mode         byte
	replacements int
}

func (t *worldTrio) giranTravelBusy(p *huntingParty) bool {
	if len(t.giranStalls.travel.trips) == 0 {
		return false
	}
	for _, s := range p.members {
		if t.giranStalls.travel.trips[s] != nil {
			return true
		}
	}
	return false
}

func giranSolo(p *huntingParty, s *play, now time.Time) bool {
	return len(p.members) == 1 && p.members[0] == s && p.trip == nil && p.raid.boss == nil && p.focus == nil &&
		s.worldBot && !s.qaPilot && !s.localMapBot && s.ownsCharacter() && s.actor.roster() == nil &&
		s.actor.match.Load() == nil && !s.actor.pendingInvite.Load() && !s.actor.inRoom.Load() &&
		s.store == nil && s.stall == nil && s.bazaar.visit == nil && s.errand == nil && s.auto == nil &&
		s.closingOn == nil && s.botQuarry == nil && s.fishingSession == nil && s.mount == 0 &&
		s.partyReady(now) && !s.controlled(now, false) && !s.inSiege(s.battlefield) &&
		s.health >= .8*s.base().hp && !p.underAttack()
}

func (t *worldTrio) bartzGiranTravel(now time.Time) error {
	m := &t.giranStalls.travel
	enabled := !t.qa && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_GIRAN_TRAVEL") == "1"
	for s, j := range m.trips {
		if !s.ownsCharacter() || j.booking != nil && j.booking.owner != s.actor {
			delete(m.trips, s)
			continue
		}
		done := !enabled || !now.Before(j.until) || !slices.Contains(t.parties, j.party) || !giranSolo(j.party, s, now) ||
			j.cargo.item != 0 && !t.resaleEnabled()
		if !done && !t.marketTripReady(s, j, now) {
			done = true
		}
		if !done {
			var err error
			done, err = t.giranStep(s, j, now)
			if err != nil {
				return err
			}
		}
		if !done {
			continue
		}
		delete(m.trips, s)
		s.huntWalk = huntWalk{}
		if m.retry == nil {
			m.retry = make(map[int32]time.Time)
		}
		m.retry[s.actor.id] = now.Add(15 * time.Minute)
		if s.store == nil {
			s.bazaar.reopen = now.Add(2 * time.Minute)
			m.retry[s.actor.id] = s.bazaar.reopen
			if len(s.move.path)+len(s.move.remaining) > 0 {
				at := position(s.selected)
				if err := s.processAt(s.ctx, packet{1}.ints(at.x, at.y, at.z, at.x, at.y, at.z, 1), now); err != nil {
					return err
				}
			}
		}
	}
	if !enabled || now.Before(m.next) || len(m.trips) >= 8 || len(t.giranStalls.active)+len(m.trips) >= 120 || t.peerTrade.pending != nil {
		return nil
	}
	if t.resaleEnabled() && t.peerTrade.history.loading != nil && t.peerTrade.history.prices == nil {
		return nil
	}
	m.next = now.Add(3 * time.Second)
	maps.DeleteFunc(m.retry, func(_ int32, until time.Time) bool { return !now.Before(until) })
	attempts := 0
	for range min(len(t.parties), 80) {
		if attempts >= 4 {
			break
		}
		p := t.parties[m.turn%len(t.parties)]
		m.turn = (m.turn + 1) % len(t.parties)
		if len(p.members) != 1 || t.giranTravelBusy(p) {
			continue
		}
		s := p.members[0]
		if !t.peerFree(s, now) || !giranSolo(p, s, now) || now.Before(s.bazaar.reopen) || now.Before(m.retry[s.actor.id]) ||
			giranCenter(position(s.selected)) || s.base().level < 6 || s.giranFunds() < 0 {
			continue
		}
		mode, lines := t.stallList(s, now)
		if len(lines) == 0 {
			continue
		}
		attempts++
		legs := t.giranRoute(s)
		if len(legs) == 0 {
			continue
		}
		spot, ok := t.giranSpot(s, legs[len(legs)-1].landing())
		if !ok {
			continue
		}
		if m.trips == nil {
			m.trips = map[*play]*giranJourney{}
		}
		j := &giranJourney{party: p, legs: legs, spot: spot, until: now.Add(5 * time.Minute), last: position(s.selected), stuck: now.Add(30 * time.Second), mode: mode}
		if !t.bookMarketTrip(s, j, lines, now) {
			continue
		}
		s.huntWalk = huntWalk{}
		m.trips[s] = j
		break
	}
	return nil
}

// The normal hunting tick is suspended during travel. Keep its movement,
// effects and visibility updates, including real incoming attacks.
func (t *worldTrio) giranStep(s *play, j *giranJourney, now time.Time) (bool, error) {
	s.advance(now)
	if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
		s.nextSegment(now)
	}
	if err := s.syncNPCs(); err != nil {
		return true, err
	}
	if err := s.tick(now); err != nil {
		return true, err
	}
	if err := s.syncPeers(); err != nil {
		return true, err
	}
	if !giranSolo(j.party, s, now) || !t.marketTripReady(s, j, now) {
		return true, nil
	}
	s.publishPeer()
	from := position(s.selected)
	if distance3(j.last, from) > 24 {
		j.last, j.stuck = from, now.Add(30*time.Second)
	}
	if !now.Before(j.stuck) {
		return true, nil
	}
	if len(s.move.path)+len(s.move.remaining) > 0 {
		return false, nil
	}
	if len(j.legs) > 0 {
		leg := j.legs[0]
		to := leg.gate.location()
		if distance3(from, to) > 220 || !t.g.geo.canSeeTarget(from, to) {
			if via, ok := t.g.geo.qaTalkPoint(from, to); ok {
				to = via
			}
			return false, s.walkCourseLeg(to, now)
		}
		// Recheck the exact NORMAL menu, stock and remaining budget at
		// the counter. Never retry a rejected or uncertain teleport.
		mode, lines := t.giranCargo(s, j, now)
		if mode != j.mode || len(lines) == 0 || !j.reservedLots(lines) || s.visible[leg.gate.id] != leg.gate || !j.canPay(s) {
			return true, nil
		}
		if err := s.visitGate(leg.gate, leg.index, now); err != nil {
			return true, err
		}
		at := position(s.selected)
		if at == from || distance3(at, leg.landing()) > 180 {
			return true, nil
		}
		j.legs = j.legs[1:]
		s.huntWalk = huntWalk{}
		s.publishPeer()
		return false, nil
	}
	if !giranCenter(from) || !t.campus.town(from) {
		return true, nil
	}
	if os.Getenv("L2SOLO_BARTZ_GIRAN_SITE") == "1" {
		if !t.giranSite(s, j, from) {
			return true, nil
		}
	} else if !t.giranVacant(s, j.spot) {
		spot, ok := t.giranSpot(s, from)
		if !ok {
			return true, nil
		}
		j.spot = spot
		s.huntWalk = huntWalk{}
	}
	if distance3(from, j.spot) > 30 {
		return false, s.walkCourseLeg(j.spot, now)
	}
	surface, ok := t.g.geo.entrySurface(from)
	if !ok || surface.mask != 15 || !t.peerFree(s, now) || !s.shopSite() {
		return true, nil
	}
	mode, lines := t.giranCargo(s, j, now)
	if mode != j.mode || len(lines) == 0 || !j.reservedLots(lines) {
		return true, nil
	}
	if j.booking != nil {
		lines = slices.Clone(j.booking.rows)
	}
	return true, t.admitGiranStall(s, mode, lines, now)
}
