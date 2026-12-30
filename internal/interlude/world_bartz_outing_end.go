package interlude

import (
	"maps"
	"os"
	"time"
)

func bartzOutingEnabled(g *Game) bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_OUTING_END") == "1"
}

// OutingEnd.java: only the ordinary follow leg issued by bartzRegroup
// has a provable owner. A new roster is published on any leadership or
// membership change. A fresh click (even to the same point) has its own
// path backing array. advance slices off the prefix, retaining the last
// element. Never infer ownership of subsequent segments or farming paths.
type bartzOuting struct {
	roster *partyRoster
	leader *participant
	legs   map[*play]*point
}

func (o *bartzCampOrder) withFollow(r *partyRoster, s *play) *bartzCampOrder {
	next := *o
	f := &bartzOuting{roster: r, leader: r.members[0], legs: make(map[*play]*point)}
	if o.outing != nil && o.outing.roster == r && o.outing.leader == f.leader {
		maps.Copy(f.legs, o.outing.legs)
	}
	f.legs[s] = &s.move.path[len(s.move.path)-1]
	next.outing = f
	return &next
}

// Check the whole team. A single foreign path, active fight, trade or
// incoming rescue takes precedence over retiring an old follow command.
func (p *huntingParty) outingSafe(r *partyRoster, o *bartzCampOrder, now time.Time) bool {
	f := o.outing
	if f.roster != r || len(r.members) != len(p.members) || r.members[0] != f.leader || r.channelPool ||
		o.stay || o.assist != nil || o.until.IsZero() || p.trip != nil || p.focus != nil || p.coverTank != nil ||
		p.rescueID != 0 || p.resting || p.raid.boss != nil || p.raid.travel != nil || p.raid.mass != nil ||
		p.raid.plan != nil || p.raid.coalition != nil || p.raid.regroup != nil || p.raid.routeBoss != nil {
		return false
	}
	for _, s := range p.members {
		a := s.actor
		if !s.ownsCharacter() || s.game != p.members[0].game || !s.partyReady(now) || s.qaPilot || s.localMapBot ||
			!a.mapBot || a.roster() != r || !r.contains(a.id) || a.match.Load() != nil || a.looters.Load() != nil ||
			s.auto != nil || s.closingOn != nil || s.botQuarry != nil || s.controlled(now, true) || s.inSiege(s.battlefield) ||
			now.Before(s.woundedUntil) || a.offenseUntil.Load() > now.UnixNano() || s.health < .4*s.base().hp ||
			s.errand != nil || s.store != nil || s.stall != nil || s.bazaar.visit != nil || s.managing || s.arrival != nil ||
			s.approaching != 0 || s.mount != 0 || s.seat != nil || s.fishingSession != nil {
			return false
		}
		path := s.move.path
		if len(path) == 0 && len(s.move.remaining) != 0 || len(path) > 0 && f.legs[s] != &path[len(path)-1] {
			return false
		}
	}
	return !p.underAttack() && p.playerPull() == nil
}

// Called only on arrival inside the regroup radius or expiry of the call.
func (p *huntingParty) endBartzOuting(r *partyRoster, o *bartzCampOrder, now time.Time) (bool, error) {
	g := p.members[0].game
	if !bartzOutingEnabled(g) || !p.outingSafe(r, o, now) {
		return false, nil
	}
	// Serialize the final roster check and stop with party chat and handoff.
	// Packet writes stay outside Game.mu.
	g.mu.Lock()
	for _, s := range p.members {
		a := s.actor
		if a.roster() != r || !a.worldHunter || a.deal != nil || a.cc != nil || g.chat[a] == nil {
			g.mu.Unlock()
			return false, nil
		}
	}
	if !r.campOrder.CompareAndSwap(o, &bartzCampOrder{nextCall: o.nextCall}) {
		g.mu.Unlock()
		return false, nil
	}
	var stopped []*play
	var packets []packet
	for _, s := range p.members {
		if len(s.move.path) > 0 {
			stopped = append(stopped, s)
			packets = append(packets, s.stopMoving())
		}
	}
	g.mu.Unlock()
	for i, s := range stopped {
		if err := s.send(packets[i]); err != nil {
			return true, err
		}
	}
	return len(stopped) > 0, nil
}
