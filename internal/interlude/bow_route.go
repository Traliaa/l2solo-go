// Adapted from CT0 CreatureAI.maybeMoveToPawn, AbstractAI.moveToPawn,
// CreatureFollowTaskManager and Creature.moveToLocation. See NOTICE.
package interlude

import (
	"math"
	"time"
)

func (n *npc) isRunning() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.running && n.hp > 0 && !n.resolving
}

// Retain the offset selected at startFollow across direction changes.
// The route ends closer than the attack limit. It never grants a shot.
func (s *play) routeRunningBow(now time.Time, n *npc, to point, offset int32) error {
	from := position(s.selected)
	distance := distance2(from, to)
	gap := max(5, float64(offset)-math.Abs(float64(to.z)-float64(from.z)))
	if s.game.geo != nil && distance > gap && distance3(from, to) < 3000 {
		travel := distance - (gap - 5)
		dx, dy := float64(to.x-from.x), float64(to.y-from.y)
		end := point{from.x + int32(travel*(dx/distance)), from.y + int32(travel*(dy/distance)), to.z}
		s.move.remaining = s.game.geo.destinations(from, end)
		if next := s.nextSegment(now); next != nil {
			s.bowPursuit, s.bowOffset = true, offset
			s.closingOn, s.closingSpell, s.destination = n, nil, to
			s.followCheck = now.Add(500 * time.Millisecond)
			s.bowRepath = now.Add(time.Second)
			return s.send(next)
		}
	}
	s.closingOn, s.closingSpell = nil, nil
	s.bowPursuit, s.bowOffset = false, 0
	return s.send(s.stopMoving(), packet{37})
}
