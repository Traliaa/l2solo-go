package interlude

import "time"

// Optional errands must leave time for hunting even if successive clicks
// keep alternating between two sides of an obstacle.
type qaTravel struct {
	goal      point
	best      float64
	deadline  time.Time
	rejected  int
	failures  int
	reason    string
	npc       int32
	huntUntil time.Time
	huntXP    int64
}

func (q *qaTravel) resetLeg() {
	q.deadline = time.Time{}
	q.rejected = 0
}

func (q *qaTravel) stalled(now time.Time, from, goal point) bool {
	d := distance3(from, goal)
	if q.deadline.IsZero() || goal != q.goal || d+40 < q.best {
		q.goal, q.best, q.deadline, q.rejected = goal, d, now.Add(time.Minute), 0
	}
	return q.rejected >= 3 || !now.Before(q.deadline)
}

func (s *play) deferQAErrand(trip *courseTrip, now time.Time, reason string) {
	q := &s.qaTravel
	q.reason, q.npc = reason, trip.step.npc
	if trip.target != nil && trip.target.data != nil {
		q.npc = trip.target.data.ID
	}
	q.failures++
	q.resetLeg()
	if trip.step.sale != nil {
		s.nextUnload = now.Add(5 * time.Minute)
	}
}

func (s *play) qaHunting(now time.Time) bool {
	return s.qaPilot && s.selected != nil && s.selected.Xp == s.qaTravel.huntXP && now.Before(s.qaTravel.huntUntil)
}

// The NPC's own cell can be a counter or a different floor. Look for an
// ordinary walking destination in talk range, with visibility from there.
// The actual interaction still goes through coursePulse and visitCourse.
func (r *region) qaTalkPoint(from, to point) (point, bool) {
	var best point
	cost := 1200.0
	for _, radius := range []int32{96, 144} {
		for _, dir := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			at := point{to.x + dir[0]*radius, to.y + dir[1]*radius, to.z}
			layer, ok := r.entrySurface(at)
			if !ok {
				continue
			}
			at.z = layer.z
			d := distance3(from, at)
			if d < 1 || d >= cost || distance3(at, to) > 220 || !r.canMoveToTarget(from, at, geoPolicy{}) || !r.canSeeTarget(at, to) {
				continue
			}
			best, cost = at, d
		}
	}
	return best, cost < 1200
}

func (t *huntingParty) qaOptionalTrip() bool {
	trip := t.trip
	return trip.actor.qaPilot && len(t.members) == 1 && (trip.step.restock != nil || trip.step.lesson.ID != 0)
}

// A solo pilot has nobody waiting at the pre-visit position. On login
// that position can be in town, and the initial home is the race spawn.
func (t *huntingParty) qaResumeHunt(now time.Time) (bool, error) {
	trip := t.trip
	s := trip.actor
	reason := ""
	if v := trip.step.lesson; v.ID != 0 {
		learned := false
		for _, skill := range s.learned {
			if skill.ID == v.ID && skill.DisplayLevel >= v.Level {
				learned = true
				break
			}
		}
		if !learned {
			reason = "lesson_not_learned"
		}
	}
	return t.qaLeaveTown(now, reason)
}

func (t *huntingParty) qaLeaveTown(now time.Time, reason string) (bool, error) {
	trip := t.trip
	s := trip.actor
	// Keep the durable return intent until the position is saved. On
	// failure the session stops with the trip available for recovery.
	if err := s.savePosition(s.ctx); err != nil {
		return true, err
	}
	if err := s.finishErrand(); err != nil {
		return true, err
	}
	if trip.step.sale != nil {
		s.nextUnload = now.Add(2 * time.Minute)
	} else if trip.step.restock != nil {
		s.nextSupply = now.Add(time.Minute)
	}
	if reason != "" {
		s.deferQAErrand(trip, now, reason)
	}
	t.campMob = nil
	s.qaTravel.resetLeg()
	s.qaTravel.huntUntil, s.qaTravel.huntXP = now.Add(5*time.Minute), s.selected.Xp
	s.huntWalk = huntWalk{}
	t.trip = nil
	t.nextCourse = now.Add(10 * time.Second)
	t.fieldLevel, t.fieldFound = 0, false
	t.nextField = time.Time{}
	t.home = position(s.selected)
	return false, nil
}

func (t *huntingParty) qaTripWalk(dest point, now time.Time) (bool, error) {
	trip := t.trip
	s := trip.actor
	if !t.qaOptionalTrip() {
		return true, trip.walk(t.campus, dest, now)
	}
	from := position(s.selected)
	q := &s.qaTravel
	if q.stalled(now, from, dest) {
		reason := "no_approach"
		if q.rejected >= 3 {
			reason = "walk_rejected"
		}
		return t.qaLeaveTown(now, reason)
	}
	if !trip.back && distance3(from, dest) <= 900 {
		if at, ok := s.game.geo.qaTalkPoint(from, dest); ok {
			dest = at
		}
	}
	retry := s.huntWalk.retry
	if err := trip.walk(t.campus, dest, now); err != nil {
		return true, err
	}
	// A nil process error also covers ActionFailed. Count only new
	// waypoint attempts, never the intervening retry ticks or gate visits.
	if s.huntWalk.retry.After(retry) {
		if len(s.move.path)+len(s.move.remaining) == 0 {
			q.rejected++
		} else {
			q.rejected = 0
		}
	}
	return true, nil
}

// Reuse the normal field survey when detours loop without closing the
// distance. No movement, skill or reward is synthesized by this decision.
func (t *huntingParty) qaAvoidField(now time.Time) bool {
	s := t.members[0]
	if !s.qaPilot || len(t.members) != 1 || t.focus != nil || t.trip != nil || !s.partyReady(now) || s.controlled(now, true) || t.underAttack() {
		return false
	}
	from := position(s.selected)
	q := &s.qaTravel
	if !q.stalled(now, from, t.home) {
		return false
	}
	q.failures++
	q.reason, q.npc = "field_no_approach", 0
	q.resetLeg()
	s.huntWalk = huntWalk{}
	t.survey.avoid, t.survey.until = t.home, now.Add(time.Minute)
	t.nextField = now
	t.fieldFound = false
	t.home = from
	return true
}
