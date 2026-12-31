package interlude

import (
	"os"
	"time"
)

// FieldRally.gathering uses a fixed reunion point. Keep the transient
// route in formation so regrouping or losing a slot discards it.
type deskJourney struct {
	group          *partyRoster
	anchor         point
	until, opening time.Time
	guard          *play
	low, high      int32
	legs           [3]deskLeg
}

type deskLeg struct {
	end     *point
	retried bool
}

func (g *Game) journeyEnabled() bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_JOURNEY") == "1" && os.Getenv("L2SOLO_BARTZ_RECRUIT_DESK") == "1"
}

func (g *Game) journeyPath(from, to point) []point {
	if g.geo == nil || distance3(from, to) > 1600 || g.bartzDamageAt(from) || g.bartzDamageAt(to) ||
		!g.geo.huntSight(from, to) || !g.geo.canMoveToTarget(from, to, geoPolicy{}) {
		return nil
	}
	if distance3(from, to) < 120 {
		return []point{to}
	}
	return g.raidSteps(from, []point{to})
}

func (j *deskJourney) intact(p *huntingParty, now time.Time) bool {
	if len(p.members) != 3 || j.group == nil || len(j.group.members) != 3 || j.group.channelPool || j.group.campOrder.Load() != nil ||
		!now.Before(j.until) || p.trip != nil || p.raid.boss != nil || p.raid.plan != nil || p.raid.travel != nil || p.coverTank != nil {
		return false
	}
	g := p.members[0].game
	if !g.journeyEnabled() || g.geo == nil || p.underAttack() {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, s := range p.members {
		a := s.actor
		if a == nil || s.game != g || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !a.worldHunter || !a.mapBot || a != j.group.members[i] ||
			a.roster() != j.group || a.here.Load() == nil || g.chat[a] != s.inbox || a.pendingInvite.Load() || a.publicParty != nil && now.Before(a.publicParty.until) ||
			a.deal != nil || a.cc != nil || a.match.Load() != nil || a.inRoom.Load() || s.stall != nil || s.store != nil || s.errand != nil || s.bazaar.visit != nil ||
			s.huntWalk.defense != nil || s.picking != 0 || s.mount != 0 || s.raidPenalty != 0 {
			return false
		}
	}
	return true
}

// Never replace another command, even when it heads to the same point.
// One interrupted leg may be retried from the actual CT0 position.
func (leg *deskLeg) walk(s *play, at point, now time.Time) (waiting, abort bool, err error) {
	from := position(s.selected)
	if path := s.move.path; len(path) > 0 {
		return true, leg.end != &path[len(path)-1], nil
	}
	if len(s.move.remaining) > 0 {
		return false, true, nil
	}
	if leg.end != nil {
		if from != *leg.end {
			if leg.retried {
				return false, true, nil
			}
			leg.retried = true
		}
		leg.end = nil
	}
	if !s.partyReady(now) || s.controlled(now, true) || now.Before(s.woundedUntil) || s.shieldWalk != nil || s.actor.awaitingHeal() {
		return true, false, nil
	}
	steps := s.game.journeyPath(from, at)
	if len(steps) == 0 {
		return false, true, nil
	}
	if distance3(from, at) < 120 {
		return false, false, nil
	}
	to := steps[0]
	if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
		return false, true, err
	}
	path := s.move.path
	if len(path) == 0 || path[len(path)-1] != to {
		return false, true, nil
	}
	// Movement uses the session clock. Like courseTrip.walk, never let a
	// late decision inherit elapsed time from before this leg was issued.
	if s.move.start.Before(now) {
		s.move.start = now
	}
	leg.end = &path[len(path)-1]
	return true, false, nil
}

// Called only after CT0 cover, emergency healing and field defence.
func (p *huntingParty) deskGather(now time.Time) (bool, error) {
	j := p.formation.journey
	if !j.intact(p, now) || p.focus != nil || distance3(position(p.members[0].selected), j.anchor) >= 120 {
		p.formation.journey = nil
		return false, nil
	}
	waiting := false
	j.guard = nil
	j.low, j.high = maximumPlayerLevel, 0
	for i, s := range p.members {
		if s.auto != nil || s.closingOn != nil {
			p.formation.journey = nil
			return false, nil
		}
		busy, abort, err := j.legs[i].walk(s, j.anchor, now)
		if abort || err != nil {
			p.formation.journey = nil
			return false, err
		}
		base := s.base()
		j.low, j.high = min(j.low, base.level), max(j.high, base.level)
		medic := fieldRole(s) == 2 || publicPartyRole(s.selected.ClassID, "хил")
		if busy || s.health < .76*base.hp || medic && float64(s.mp) < .22*base.mp || now.Before(s.bowReady) {
			waiting = true
			continue
		}
		if s.deskRole(now).tank && j.guard == nil {
			j.guard = s
		}
	}
	if waiting {
		p.waitingParty = true
		return true, nil
	}
	if j.opening.IsZero() {
		j.opening = now.Add(3 * time.Second)
	}
	if !now.Before(j.opening) || j.high-j.low > bartzPartySpan {
		p.formation.journey = nil
	}
	return false, nil
}

func (j *deskJourney) accepts(n *npc, lead *play, now time.Time) bool {
	if !now.Before(j.until) {
		return true
	}
	at := n.location()
	return !j.opening.IsZero() && bartzBand(j.low, j.high, n.data.Level) && distance3(j.anchor, at) <= 600 && distance3(position(lead.selected), at) <= 550
}

// The tank gets the opening command for one tick, never a forced hit.
func (p *huntingParty) deskYield(s *play, n *npc, now time.Time) bool {
	j := p.formation.journey
	if j == nil || j.guard == nil || s == j.guard || !now.Before(j.opening) || botEnemy(n) != nil {
		return false
	}
	guard := j.guard
	return guard.actor.roster() == j.group && guard.health > 0 && guard.visible[n.id] == n && guard.deskRole(now).tank && !guard.controlled(now, false) && guard.game.geo.huntSight(position(guard.selected), n.location())
}
