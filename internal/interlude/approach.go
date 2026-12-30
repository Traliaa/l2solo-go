// CT0 CreatureAI.maybeMoveToPawn, PlayerAI.thinkPickUp / thinkAttack.
// Collision radii apply in the horizontal plane. The terrain trace still
// has to reach the destination layer.
package interlude

import (
	"log/slog"
	"math"
	"time"
)

func distance2(a, b point) float64 {
	return math.Hypot(float64(a.x)-float64(b.x), float64(a.y)-float64(b.y))
}

func (s *play) stopMoving() packet {
	c := s.selected
	s.move.clickTail = nil
	s.move.path = nil
	s.move.remaining = nil
	return packet{0x47}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, c.Heading)
}

func (s *play) pickupRange() float64 {
	return 36 + s.game.classes[s.selected.ClassID].radius[s.selected.Sex]
}

func (s *play) withinPickupRange(to point) bool {
	from := position(s.selected)
	if distance2(from, to) > s.pickupRange() {
		return false
	}
	if s.game.geo == nil {
		return from.z == to.z
	}
	return s.game.geo.canMoveToTarget(from, to, geoPolicy{})
}

func (s *play) approach(to point, limit float64, attack bool, now time.Time) packet {
	from := position(s.selected)
	geo := s.game.geo
	if geo == nil {
		return nil
	}
	path := geo.destinations(from, to)
	sight := geo.canSeeTarget
	if attack && s.worldBot {
		sight = geo.huntSight
	}
	if attack && s.worldBot && !geo.validHuntRoute(from, to, path, limit) {
		path = geo.huntPath(from, to)
		if len(path) == 0 || distance2(path[len(path)-1], to) > limit {
			return nil
		}
	}
	if attack && !s.worldBot && (len(path) == 0 || distance2(path[len(path)-1], to) > limit) {
		// Short clipped moves can miss the normal 30-unit pathfinding threshold.
		if detour := geo.findPath(from, to, true); len(detour) > 0 {
			path = detour
		} else {
			slog.Debug("CT0 attack blocked", "from", from, "target", to, "reason", "no geodata route")
			return nil
		}
	}
	if len(path) == 0 {
		return nil
	}
	last := len(path) - 1
	prev := from
	if last > 0 {
		prev = path[last-1]
	}
	// Stop at the first reachable point in range on the last segment.
	for _, pt := range geo.segment(prev, path[last]) {
		if distance2(pt, to) <= limit && (attack && sight(pt, to) || !attack && geo.canMoveToTarget(pt, to, geoPolicy{})) {
			path[last] = pt
			break
		}
	}
	s.move.remaining = path
	return s.nextSegment(now)
}

// attackLimit is inclusive for approach and the final pre-shot check.
// CreatureAI uses integer template radii and Creature.isInsideRadius2D
// compares strictly. PlayerTemplate inherits collisionMale for this purpose.
func (s *play) attackLimit(t template, n *npc, w *attackSkill) float64 {
	reach := t.reach
	if w != nil {
		reach = w.reach
	} else if s.bag().hasBow() {
		limit := float64(reach) + math.Trunc(t.radius[0]) + math.Trunc(float64(float32(n.data.Radius.Value)))
		return math.Nextafter(limit, math.Inf(-1))
	}
	return float64(reach) + t.radius[s.selected.Sex] + n.data.Radius.Value
}

func (s *play) attackOrFollow(now time.Time, n *npc, t template, weapon int32, w *attackSkill) error {
	if s.actor != nil && n != nil && n.monster() && len(s.pending) == 0 && n.health(now, 0) > 0 {
		from, to := position(s.selected), n.location()
		limit := s.attackLimit(t, n, w)
		// Bots also need a path around cover inside attack range.
		if distance2(from, to) > limit || s.worldBot && s.game.geo != nil && !s.game.geo.huntSight(from, to) {
			if err := s.stopAttack(); err != nil {
				return err
			}
			bow := w == nil && s.bag().hasBow()
			if bow && n.isRunning() {
				return s.routeRunningBow(now, n, to, max(10, t.reach-100))
			}
			if next := s.approach(to, limit, true, now); next != nil {
				s.bowOffset = 0
				s.bowPursuit = bow
				s.closingOn, s.closingSpell, s.destination = n, w, to
				s.followCheck = now.Add(500 * time.Millisecond)
				return s.send(next)
			}
			return s.send(s.stopMoving(), packet{37})
		}
		if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
		}
		if now.Before(s.ready) && s.auto == nil {
			s.bowPursuit = false
			s.bowOffset = 0
			s.closingOn, s.closingSpell, s.destination = n, w, to
			s.followCheck = now.Add(500 * time.Millisecond)
			return nil
		}
	}
	return s.begin(now, n, t, weapon, w)
}

func (s *play) followTick(now time.Time) error {
	n := s.closingOn
	if s.health <= 0 || s.visible[s.target] != n || n.health(now, 0) == 0 {
		s.bowPursuit, s.bowOffset = false, 0
		s.closingOn, s.closingSpell = nil, nil
		return s.send(s.stopMoving(), packet{37})
	}
	// CreatureFollowTaskManager checks attack targets every 500 ms.
	moving := len(s.move.path) > 0 || len(s.move.remaining) > 0
	if moving && s.worldBot && !s.bowPursuit && !now.Before(s.ready) && n.location() != s.destination {
		from, to := position(s.selected), n.location()
		t, _, weapon := s.attributes()
		if distance2(from, to) <= s.attackLimit(t, n, s.closingSpell) && s.game.geo != nil && s.game.geo.huntSight(from, to) {
			spell := s.closingSpell
			s.closingOn, s.closingSpell = nil, nil
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
			return s.begin(now, n, t, weapon, spell)
		}
	}
	if moving {
		if now.Before(s.followCheck) {
			return nil
		}
		s.followCheck = now.Add(500 * time.Millisecond)
		if n.location() == s.destination {
			return nil
		}
	} else if now.Before(s.ready) {
		return nil
	}
	spell := s.closingSpell
	t, _, weapon := s.attributes()
	to := n.location()
	// CreatureAI.maybeMoveToPawn grants 100 extra units only on
	// reevaluation during follow. Keep the route and subsequent shots
	// at normal range. begin rechecks position and sight before payment.
	if to != s.destination && s.bowPursuit && spell == nil && s.bag().hasBow() {
		// The follow manager drops distant targets before moveToPawn throttles rerouting.
		if s.bowOffset > 0 && distance3(position(s.selected), to) >= 3000 {
			s.bowPursuit, s.bowOffset = false, 0
			s.closingOn = nil
			return s.send(s.stopMoving(), packet{37})
		}
		shot := t
		shot.reach += 100
		if distance2(position(s.selected), to) > s.attackLimit(shot, n, nil) {
			if s.bowOffset > 0 {
				if moving && now.Before(s.bowRepath) {
					return nil
				}
				return s.routeRunningBow(now, n, to, s.bowOffset)
			}
		} else if !now.Before(s.ready) {
			s.closingOn, s.bowPursuit, s.bowOffset = nil, false, 0
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
			return s.begin(now, n, shot, weapon, nil)
		}
	}
	s.bowPursuit, s.bowOffset = false, 0
	s.closingOn, s.closingSpell = nil, nil
	// Never replay a clipped path to an unchanged destination.
	if to != s.destination {
		return s.attackOrFollow(now, n, t, weapon, spell)
	}
	return s.begin(now, n, t, weapon, spell)
}
