package interlude

import (
	"os"
	"slices"
	"time"
)

// FarmContact.local and Road.finish. Only a final field click qualifies.
// advance shortens a path from the front, but a new click to the same
// destination has a different backing array.
type bartzFarmLeg struct {
	field point
	last  *point
}

func (s *play) farmContactEnabled() bool {
	return s.worldBot && !s.qaPilot && !s.localMapBot && s.game.server.ID == 1 &&
		os.Getenv("L2SOLO_BARTZ_FARM_CONTACT") == "1"
}

func (p *huntingParty) rememberFarmLeg(s *play) {
	s.huntWalk.farm = nil
	path := s.move.path
	if !p.fieldFound || p.fieldLevel < 1 || len(path) == 0 || len(s.move.remaining) != 0 || !s.farmContactEnabled() ||
		!s.ownsCharacter() || !s.actor.mapBot || s.actor.roster() != nil || s.arrival != nil || p.trip != nil {
		return
	}
	last := &path[len(path)-1]
	if distance3(*last, p.home) <= 16 {
		s.huntWalk.farm = &bartzFarmLeg{field: p.home, last: last}
	}
}

func closeToFarm(from, field point) bool {
	return distance2(from, field) <= 1550 && absDelta(from.z, field.z) <= 360
}

func farmThreat(n *npc, a *participant, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || n.homePath != nil || n.stone(now) || n.rights.channel != nil ||
		n.victim != nil && n.victim != a || n.enemy() != a {
		return false
	}
	for peer, v := range n.damage {
		if v > 0 && peer != a {
			return false
		}
	}
	for peer, v := range n.hate {
		if v > 0 && peer != a {
			return false
		}
	}
	return true
}

func (p *huntingParty) bartzFarmContact(now time.Time) error {
	if len(p.members) != 1 || p.campus == nil || p.trip != nil || p.focus != nil || !p.fieldFound || p.resting ||
		p.raid.travel != nil || p.raid.boss != nil || p.raid.plan != nil || p.rescueID != 0 {
		return nil
	}
	s := p.members[0]
	leg, path := s.huntWalk.farm, s.move.path
	if leg == nil || !s.farmContactEnabled() || len(path) == 0 || len(s.move.remaining) != 0 ||
		&path[len(path)-1] != leg.last || leg.field != p.home {
		s.huntWalk.farm = nil
		return nil
	}
	a := s.actor
	if !s.ownsCharacter() || !a.mapBot || a.roster() != nil || a.pendingInvite.Load() || !s.partyReady(now) ||
		a.match.Load() != nil || s.inSiege(s.battlefield) || a.offenseUntil.Load() > now.UnixNano() ||
		s.arrival != nil || s.auto != nil || s.closingOn != nil || s.closingSpell != nil || s.approaching != 0 ||
		s.errand != nil || s.managing || s.stall != nil || s.store != nil || s.bazaar.visit != nil ||
		s.mount != 0 || s.seat != nil || s.fishingSession != nil || s.controlled(now, true) {
		return nil
	}
	from := position(s.selected)
	if !closeToFarm(from, p.home) || p.campus.town(from) || s.game.bartzDamageAt(from) || p.bartzFailedField(from, now) {
		return nil
	}
	level := s.base().level
	if level != p.fieldLevel {
		return nil
	}
	var best *npc
	var seenAt point
	limit := 1400.
	for _, n := range s.visible {
		// CT0 defensive targets have a hard ceiling of level + 2.
		if n == nil || n.data == nil || !huntSpawn(n) || !bartzBand(level, level, n.data.Level) || n.data.Level > level+2 ||
			p.claims[n] != nil && p.claims[n] != p || p.response.avoid(n, now) {
			continue
		}
		at := n.location()
		d := distance3(from, at)
		if d > limit || d == limit && best != nil && n.id >= best.id || !farmThreat(n, a, now) ||
			!slices.Contains(p.campus.grounds[n.data.Level], n) || p.campus.town(at) || s.game.bartzDamageAt(at) {
			continue
		}
		// A trace can project an invalid NPC height onto the nearest floor.
		// Apply the same surface tolerance as a regular field survey.
		if surface, ok := s.game.geo.entrySurface(at); !ok || absDelta(at.z, surface.z) > 64 || !p.clearApproach(at) {
			continue
		}
		best, limit, seenAt = n, d, at
	}
	if best == nil || a.roster() != nil || s.visible[best.id] != best || !farmThreat(best, a, now) || best.location() != seenAt {
		return nil
	}
	if err := s.send(s.stopMoving()); err != nil {
		return err
	}
	s.huntWalk = huntWalk{}
	// Keep the encounter site until the normal field survey. Let the usual
	// CT0 pursuit, combat and rewards pipeline handle the attacker.
	p.home, p.fieldFrom, p.focus = from, from, best
	p.nextField = now.Add(30 * time.Second)
	p.response.pullRadius = 1400
	p.response.begin(best, p.members, now)
	return nil
}
