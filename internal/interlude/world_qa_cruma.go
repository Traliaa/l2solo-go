package interlude

import (
	"fmt"
	"slices"
	"time"
)

// Walk from Ponti toward the eastern 20214 spawn in Others/20_21.xml.
// The last turn stops short of the room. Ordinary hunting owns combat.
var qaCrumaRoad = [...]point{
	{17720, 113912, -11672}, {17784, 115528, -11824}, {17848, 117144, -12072},
	{17896, 117192, -12072}, {18824, 117192, -12160}, {19752, 116872, -12080}, {20152, 116792, -12080},
}

func (t *huntingParty) qaExcuro(s *play, now time.Time) *npc {
	if s.base().level > 44 || t.qaSmithMaterial() != 1805 || !slices.Contains(t.campus.drops[1805], int32(20214)) {
		return nil
	}
	end := qaCrumaRoad[len(qaCrumaRoad)-1]
	for _, n := range t.campus.byID[20214] {
		if !huntSpawn(n) || n.data.Level != 41 || n.point != (point{20545, 116704, -12131}) {
			continue
		}
		if !t.qaFreeSource(n, now) {
			continue
		}
		at := n.location()
		skip, retry := s.qaTravel.fieldFailure(at, now)
		if !skip && !retry && absDelta(end.z, at.z) <= 64 && distance3(end, at) <= 900 && s.game.geo.canSeeTarget(end, at) && s.game.geo.canMoveToTarget(end, at, geoPolicy{}) {
			return n
		}
	}
	return nil
}

func (r *region) qaCrumaOpen() bool {
	for i := 1; i < len(qaCrumaRoad); i++ {
		a, b := qaCrumaRoad[i-1], qaCrumaRoad[i]
		if !r.qaWalkSegment(a, b) || !r.qaWalkSegment(b, a) {
			return false
		}
	}
	return true
}

func (r *region) qaCrumaTurn(from point, home bool) (point, bool) {
	road := qaCrumaRoad
	if home {
		slices.Reverse(road[:])
	}
	// A landing is jittered by travelNear. A kill may end off the road.
	if !home && distance3(from, road[0]) <= 210 && r.qaWalkSegment(from, road[1]) {
		return road[1], true
	}
	if home && from.x > road[1].x && distance3(from, road[0]) <= 900 && absDelta(from.z, road[0].z) <= 64 && r.qaWalkSegment(from, road[1]) {
		return road[1], true
	}
	i := r.qaRoadIndex(from, road[:])
	if i < 1 || i >= len(road) || !r.qaWalkSegment(from, road[i]) {
		return point{}, false
	}
	return road[i], true
}

// Optional only during safe, idle solo hunting. No target reservation.
func (t *huntingParty) qaCrumaPulse(s *play, now time.Time) (bool, error) {
	if !s.qaPilot || len(t.members) != 1 || t.campus == nil || t.trip != nil || !s.qaWarsmith() || s.qaSavingForTrial() || !s.partyReady(now) || s.auto != nil || s.closingOn != nil || s.controlled(now, true) {
		return false, nil
	}
	from := position(s.selected)
	surface := distance3(from, point{17296, 114176, -3439}) <= 250
	outside := from.x >= 15000 && from.x <= 24800 && from.y >= 113600 && from.y <= 144000 && from.z >= -4100 && from.z <= -2100
	underground := from.x >= 16800 && from.x <= 21200 && from.y >= 113600 && from.y <= 118200 && from.z >= -12300 && from.z <= -11500
	if !t.safeDeparture() {
		return false, nil
	}
	q := &s.qaTravel
	if len(s.move.path)+len(s.move.remaining) > 0 {
		return q.crumaMoving, nil
	}
	q.crumaMoving = false
	if now.Before(q.crumaRetry) {
		return false, nil
	}
	g := s.game.geo
	if !underground && !q.dionReturn && slices.Contains(s.botBook, int32(21)) {
		if busy, err := t.qaLakinPulse(s, now); busy || err != nil {
			return busy, err
		}
	}
	if !outside && !underground && !s.qaDionTown(from) {
		return false, nil
	}
	if !underground && (!surface || q.dionReturn) {
		return t.qaDionPulse(s, now)
	}
	if surface {
		if now.Before(q.crumaNext) || s.qaHunting(now) || t.qaExcuro(s, now) == nil {
			if q.dionPaid || s.qaShotScroll() == 1805 && distance3(from, crumaOutside) < 170 {
				q.dionPaid = false
				q.dionReturn = true
			}
			return t.qaDionPulse(s, now)
		}
		for _, n := range t.campus.byID[30483] {
			if n.data.cruma && s.visible[n.id] == n && s.crumaReturnAvailable() && g.qaCrumaOpen() {
				q.crumaNext = now.Add(qaInterval)
				q.crumaHome = false
				q.crumaField, q.crumaWait = false, time.Time{}
				err := s.visitCourse(n, dialog(30483, crumaEnter), now)
				if distance3(position(s.selected), from) > 1000 {
					q.dionPaid = false
				}
				return true, err
			}
		}
		return false, nil
	}
	// Recompute from the current bag and position after a disconnect.
	target := t.qaExcuro(s, now)
	// Excuro respawns in 35 seconds. Only stay after a confirmed
	// approach. A contested or dead spawn cannot extend the window.
	end := qaCrumaRoad[len(qaCrumaRoad)-1]
	if target == nil && !q.crumaHome && q.crumaField && distance3(from, end) <= 1200 && s.base().level <= 44 && t.qaSmithMaterial() == 1805 {
		if q.crumaWait.IsZero() {
			q.crumaWait = now.Add(45 * time.Second)
		}
		if now.Before(q.crumaWait) {
			t.home, t.fieldFrom = end, from
			t.fieldLevel, t.fieldFound, t.nextField = s.base().level, true, q.crumaWait
			return false, nil
		}
	}
	home := target == nil || q.crumaHome
	if home {
		q.crumaField, q.crumaWait = false, time.Time{}
		if !q.crumaHome && q.crumaNext.IsZero() && s.qaShotScroll() != 1805 && s.count(1805) == 0 && !slices.Contains(s.botBook, int32(21)) {
			return false, nil
		}
		for _, n := range t.campus.byID[30484] {
			if n.data.cruma && s.visible[n.id] == n && distance3(from, n.location()) <= 230 {
				q.crumaRetry = now.Add(10 * time.Second)
				err := s.visitCourse(n, dialog(30484, fmt.Sprintf("npc_%d_%s", n.id, crumaExit)), now)
				if distance3(position(s.selected), crumaOutside) < 100 {
					t.fieldLevel = 0
					q.crumaHome = false
					q.dionReturn = true
					q.crumaRetry = time.Time{}
					q.crumaNext = now.Add(qaInterval)
				}
				return true, err
			}
		}
	} else if s.qaSmithSource(t.campus, target, 1805, now) {
		q.crumaField, q.crumaWait = true, time.Time{}
		// Do not retain a distant field centre through priorityWithin.
		// No forced target. Ordinary claims, hostility and combat still apply.
		t.home, t.fieldFrom = target.location(), from
		t.fieldLevel, t.fieldFound, t.nextField = s.base().level, true, now.Add(10*time.Second)
		return false, nil
	} else if distance3(from, end) < 10 {
		home = true
	}
	to, ok := g.qaCrumaTurn(from, home)
	if !ok {
		return false, nil
	}
	busy, err := s.qaMaterialMove(to, now)
	if busy {
		q.crumaHome = home
	}
	return busy, err
}
