package interlude

import (
	"math"
	"os"
	"slices"
	"time"
)

// FieldDefense.begin/act, retreat only. This is a victim-loop observation
// of settled damage, never a request to enable or resolve a player attack.
type bartzFieldThreat struct {
	source           *participant
	geo              *region
	generation, life uint64
	at               time.Time
	last             *point
}

func fieldRetreat(diff int32, hp float64, support bool) bool {
	// No caution/confidence profile exists on CT0 world sessions.
	return diff > 8 || hp < .40 || support && diff >= -3
}

func (s *play) fieldSource(a *participant) *peerView {
	if !s.worldBot || s.qaPilot || s.localMapBot || s.game.server.ID != 1 || s.game.geo == nil || !s.ownsCharacter() ||
		!s.actor.mapBot || s.actor.here.Load() == nil || s.actor.match.Load() != nil || s.seat != nil || s.inSiege(s.battlefield) ||
		s.arrival != nil || s.errand != nil || s.mount != 0 || s.store != nil || s.stall != nil || s.bazaar.visit != nil || s.fishingSession != nil ||
		a == nil || a.id <= 0 || a.id == s.actor.id || a.mapBot || a.master != nil || a.match.Load() != nil || a.here.Load() == nil ||
		a.world != &s.game.visibility || s.actor.world != a.world || os.Getenv("L2SOLO_BARTZ_FIELD_DEFENSE") != "1" {
		return nil
	}
	if group := s.actor.roster(); group != nil && (a.roster() == group || group.contains(a.id)) {
		return nil
	}
	peer := s.peers[a.id]
	v := a.view.Load()
	from := position(s.selected)
	if peer.actor != a || peer.view == nil || !v.selectable(from) || v.seat != nil || v.generation != peer.view.generation ||
		v.level < 1 || v.level >= maximumPlayerLevel || v.hp <= 0 || distance3(from, v.point) > 1450 || !s.game.geo.canSeeTarget(from, v.point) {
		return nil
	}
	return v
}

func (s *play) bartzFieldHit(a *participant, facts pkContext, now time.Time) {
	if s.health <= 0 {
		s.huntWalk.defense = nil
		return
	}
	if facts.olympiad || facts.bothDueling || facts.bothSieging || facts.eitherPvPZone || facts.targetPvPZone {
		return
	}
	v := s.fieldSource(a)
	self := s.actor.view.Load()
	if v == nil || self == nil || self.dead {
		return
	}
	level, _ := s.qaLevelXP()
	if !fieldRetreat(v.level-level, s.health/max(1, s.base().hp), fieldRole(s) == 2) {
		return
	}
	s.huntWalk.defense = &bartzFieldThreat{source: a, geo: s.game.geo, generation: v.generation, life: self.generation, at: now}
}

// Use only a single direct, validated click. Check every position advance
// will visit, including the end of the leg. No teleport or client override.
func (s *play) fieldEscape(enemy point) (point, bool) {
	g := s.game
	from := position(s.selected)
	dir := math.Atan2(float64(from.y)-float64(enemy.y), float64(from.x)-float64(enemy.x))
	side := 1.
	if s.actor.id%2 != 0 {
		side = -1
	}
	for _, turn := range [...]float64{0, .65, -.65, 1.18, -1.18} {
		a := dir + turn*side
		to := point{from.x + int32(850*math.Cos(a)), from.y + int32(850*math.Sin(a)), from.z}
		floor, ok := g.geo.entrySurface(to)
		if !ok || absDelta(floor.z, from.z) > 55 {
			continue
		}
		to.z = floor.z
		if distance2(to, enemy) <= distance2(from, enemy) || !g.geo.canMoveToTarget(from, to, geoPolicy{}) {
			continue
		}
		steps := g.geo.destinations(from, to)
		if len(steps) != 1 || steps[0] != to {
			continue
		}
		line := g.geo.segment(from, to)
		if len(line) > 0 && g.geo.huntSegmentOK(line) && !slices.ContainsFunc(line, g.bartzDamageAt) {
			return to, true
		}
	}
	return point{}, false
}

func (t *huntingParty) bartzFieldDefense(s *play, now time.Time) (bool, error) {
	e := s.huntWalk.defense
	s.huntWalk.defense = nil
	if e == nil || now.Before(e.at) || now.Sub(e.at) > 20*time.Second || s.game.geo != e.geo || t.trip != nil ||
		t.raid.boss != nil || t.raid.travel != nil || t.raid.plan != nil || t.campus != nil && t.campus.town(position(s.selected)) {
		return false, nil
	}
	v := s.fieldSource(e.source)
	if v == nil || v.generation != e.generation {
		return false, nil
	}
	if self := s.actor.view.Load(); self == nil || self.dead || self.generation != e.life {
		return false, nil
	}
	if e.last != nil {
		if path := s.move.path; len(path) > 0 && &path[len(path)-1] == e.last {
			s.huntWalk.defense = e
			return true, nil
		}
		return false, nil
	}
	for _, mate := range t.members {
		for _, h := range mate.pending {
			if h.heal != nil || h.support != nil || h.spell != nil && partyHeal(h.spell.id) {
				s.huntWalk.defense = e
				return true, nil
			}
		}
	}
	if s.controlled(now, true) || len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.closingOn != nil || s.closingSpell != nil || s.approaching != 0 {
		s.huntWalk.defense = e
		return false, nil
	}
	to, ok := s.fieldEscape(v.point)
	if !ok {
		return false, nil
	}
	if err := s.stopAttack(); err != nil {
		return false, err
	}
	// Do not queue another attack while a previous impact or a heal settles.
	if !s.partyReady(now) {
		s.huntWalk.defense = e
		return true, nil
	}
	from := position(s.selected)
	if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
		return false, err
	}
	path := s.move.path
	if len(path) == 0 || path[len(path)-1] != to {
		return false, nil
	}
	e.last = &path[len(path)-1]
	s.huntWalk.defense = e
	if len(t.members) == 1 {
		t.focus = nil
	}
	return true, nil
}
