package interlude

import "time"

// Optional errands must leave time for hunting even if successive clicks
// keep alternating between two sides of an obstacle.
type qaTravel struct {
	lakinField              bool
	lakinWait               time.Time
	materialQuote           *int32
	lakinHome               bool
	lakinRetry              time.Time
	dionPaid, dionReturn    bool
	trishaTurn              point
	crumaMoving, crumaHome  bool
	crumaField              bool
	crumaWait               time.Time
	crumaNext, crumaRetry   time.Time
	holyRetry, supplyPickup time.Time
	holyRecall              time.Time
	holyOnFoot              bool
	goal                    point
	best                    float64
	deadline                time.Time
	rejected                int
	failures                int
	reason                  string
	npc                     int32
	huntUntil               time.Time
	huntXP                  int64
	lessonRetry             qaLessonRetry

	lastGoal, lastClick, failedField point
	hasClick, hasFailedField         bool
	gateRetry                        map[*npc]time.Time
	recentFields                     [3]qaFailedField
	watchingField                    bool
}

type qaFailedField struct {
	at   point
	when time.Time
}

// A second approach can consume the whole one-minute exclusion of the
// first field. Keep older failures as fallbacks until one QA window passes.
func (q *qaTravel) fieldFailure(at point, now time.Time) (skip, fallback bool) {
	for _, field := range q.recentFields {
		if field.when.IsZero() {
			break
		}
		age := now.Sub(field.when)
		if age < 0 || age >= qaInterval || absDelta(at.z, field.at.z) > 64 || distance3(at, field.at) >= 900 {
			continue
		}
		return age < time.Minute, true
	}
	return false, false
}

func (q *qaTravel) rejectGate(gate *npc, from, dest point, now time.Time) {
	if q.gateRetry == nil {
		q.gateRetry = make(map[*npc]time.Time)
	}
	q.gateRetry[gate] = now.Add(time.Minute)
	q.reason, q.npc = "gate_no_approach", gate.data.ID
	q.failures++
	// Once a gate fails, measure progress toward the field across retries
	// and alternate gates. Re-selecting a gate cannot renew this deadline.
	// An optional lesson already tracks the NPC. Preserve its deadline too.
	q.watchingField = true
	q.stalled(now, from, dest)
}

func (q *qaTravel) resetLeg() {
	q.watchingField = false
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
	npcID := trip.step.npc
	if trip.target != nil && trip.target.data != nil {
		npcID = trip.target.data.ID
	}
	// rejectGate has already recorded the failure and the gate ID.
	if reason != "gate_no_approach" {
		q.reason, q.npc = reason, npcID
		q.failures++
	}
	q.resetLeg()
	if lesson := trip.step.lesson; lesson.ID != 0 {
		q.lessonRetry = qaLessonRetry{npc: npcID, skill: lesson.ID, rank: lesson.Level, until: now.Add(qaLimit * qaInterval)}
	}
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
	consider := func(at point) {
		layer, ok := r.entrySurface(at)
		if !ok {
			return
		}
		at.z = layer.z
		d := distance3(from, at)
		if d < 1 || d >= cost || distance3(at, to) > 220 || !r.canMoveToTarget(from, at, geoPolicy{}) || !r.canSeeTarget(at, to) {
			return
		}
		path := r.segment(from, at)
		if len(path) != 0 && r.huntSegmentOK(path) {
			best, cost = at, d
		}
	}
	for _, radius := range []int32{96, 144} {
		for _, dir := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			consider(point{to.x + dir[0]*radius, to.y + dir[1]*radius, to.z})
		}
	}
	// A narrow doorway can lie between the radial samples. Check nearby
	// cell centres on the facing edge of talk range before aiming at the NPC.
	if d := distance2(from, to); cost == 1200 && d > 0 {
		x := to.x + int32(192*float64(from.x-to.x)/d)
		y := to.y + int32(192*float64(from.y-to.y)/d)
		for dx := int32(-2); dx <= 2; dx++ {
			for dy := int32(-2); dy <= 2; dy++ {
				consider(point{(x>>4+dx)*16 + 8, (y>>4+dy)*16 + 8, to.z})
			}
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
	if r := trip.step.restock; r != nil && r.qaRemote && !r.qaHome(position(s.selected)) {
		return t.qaReturnViaBilia(now, r)
	}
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
	if r := trip.step.restock; r != nil && r.qaRemote && !r.qaHome(position(s.selected)) {
		if !trip.back && now.Before(trip.until) {
			trip.back = true
			trip.stalled = time.Time{}
			s.deferQAErrand(trip, now, reason)
			return true, nil
		}
		r.qaReturnBlocked = true
		s.deferQAErrand(trip, now, reason)
		s.qaTravel.npc = 31964
		return true, nil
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
	window := qaInterval
	// A failed walk must not restart the same optional trip in the
	// next watchdog window. XP gains still release the hold immediately.
	if reason != "" && !trip.back && trip.step.sale == nil {
		window = qaLimit * qaInterval
	}
	s.qaTravel.huntUntil, s.qaTravel.huntXP = now.Add(window), s.selected.Xp
	t.qaAnchor(s)
	t.trip = nil
	t.nextCourse = now.Add(10 * time.Second)
	return false, nil
}

func (t *huntingParty) qaTripWalk(dest point, now time.Time) (bool, error) {
	trip := t.trip
	s := trip.actor
	if !t.qaOptionalTrip() {
		if trip.step.holyBook && qaIvoryFloor(dest) {
			if !s.qaCanApproachIvory(dest, now) {
				t.qaFinishHolyTrip(now, true)
				return false, nil
			}
			if via, ok := s.game.geo.qaIvoryTurn(position(s.selected)); ok {
				return true, s.walkCourseLeg(via, now)
			}
			if !qaIvoryFloor(position(s.selected)) {
				gate, index, ok := t.campus.qaIvoryLeg(s, dest, now)
				if !ok {
					t.qaFinishHolyTrip(now, true)
					return false, nil
				}
				return true, s.walkViaGate(dest, gate, index, now)
			}
		}
		if (s.qaPilot || trip.profession) && !trip.back && trip.target != nil && !trip.target.monster() && distance3(position(s.selected), dest) <= 900 {
			if at, ok := s.game.geo.qaTalkPoint(position(s.selected), dest); ok {
				dest = at
			} else if at, ok := s.qaGludioDoor(trip.target); ok {
				dest = at
			}
		}
		return true, trip.walk(t.campus, dest, now)
	}
	from := position(s.selected)
	q := &s.qaTravel
	goal := dest
	var gate *npc
	var index int
	run := trip.step.restock
	if run != nil && run.qaRemote && !trip.back {
		gate, index = run.out.gate, run.out.index
		if gate != nil {
			goal = gate.location()
			if distance3(from, goal) <= 220 && !s.qaQuoteValid(t.campus, trip.step, now) {
				return t.qaLeaveTown(now, "shop_route_changed")
			}
		} else if distance3(from, dest) > 12000 {
			return t.qaLeaveTown(now, "shop_route_lost")
		}
	} else if trip.step.lesson.ID != 0 && !trip.back && t.campus != nil {
		gate, index = t.campus.gate(s, dest, now)
		if gate != nil && !q.watchingField {
			goal = gate.location()
		}
	}
	if q.stalled(now, from, goal) {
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
	if gate != nil {
		if err := s.walkViaGate(dest, gate, index, now); err != nil {
			return true, err
		}
		if now.Before(q.gateRetry[gate]) {
			return t.qaLeaveTown(now, "gate_no_approach")
		}
		if run != nil && run.qaRemote && distance3(position(s.selected), run.out.landing) <= 220 {
			run.out.gate = nil
			q.resetLeg()
		}
	} else if err := trip.walk(t.campus, dest, now); err != nil {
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
func (t *huntingParty) qaAvoidField(now time.Time, gate *npc) bool {
	s := t.members[0]
	if !s.qaPilot || len(t.members) != 1 || t.focus != nil || t.trip != nil || !s.partyReady(now) || s.controlled(now, true) || t.underAttack() {
		return false
	}
	from := position(s.selected)
	q := &s.qaTravel
	// A useful gate may be behind the player relative to the field.
	if q.watchingField && q.goal != t.home {
		q.resetLeg()
	}
	goal := t.home
	if gate != nil && !q.watchingField {
		goal = gate.location()
	}
	if !q.stalled(now, from, goal) {
		return false
	}
	if gate != nil && !q.watchingField {
		q.rejectGate(gate, from, t.home, now)
		s.huntWalk = huntWalk{}
		return true
	}
	q.failures++
	q.reason, q.npc = "field_no_approach", 0
	q.failedField, q.hasFailedField = t.home, true
	copy(q.recentFields[1:], q.recentFields[:])
	q.recentFields[0] = qaFailedField{at: t.home, when: now}
	q.resetLeg()
	s.huntWalk = huntWalk{}
	t.survey.avoid, t.survey.until = t.home, now.Add(time.Minute)
	t.nextField = now
	t.fieldFound = false
	t.home = from
	return true
}

// Only after a successful town restart. Keep the original deadline and
// trade direction. The vendor checks the cart again before accepting it.
func (t *huntingParty) qaAfterRestart(s *play) error {
	s.qaTravel.trishaTurn = point{}
	s.qaTravel.dionReturn, s.qaTravel.dionPaid = false, false
	s.qaTravel.crumaNext = time.Time{}
	if err := s.savePosition(s.ctx); err != nil {
		return err
	}
	t.qaAnchor(s)
	t.campMob = nil
	if trip := t.trip; trip != nil {
		trip.stalled = time.Time{}
		if run := trip.step.restock; run != nil {
			run.out, run.back = townLeg{}, townLeg{}
			if s.errand != nil && s.errand.HeadingBack {
				trip.back = true
			}
		}
	}
	return nil
}

// Keep origin for the racial field radius. Home follows the committed
// session position until chooseField selects a live spawn.
func (t *huntingParty) qaAnchor(s *play) {
	if !s.qaPilot || len(t.members) != 1 || t.members[0] != s {
		return
	}
	t.focus = nil
	t.fieldLevel, t.fieldFound = 0, false
	t.nextField = time.Time{}
	t.home = position(s.selected)
	t.survey = fieldSurvey{}
	s.huntWalk = huntWalk{}
	s.qaTravel.resetLeg()
}

// The generic walker plans exact turns for height changes. A shop wall
// on the same floor also needs turns. Reuse the normal click queue and
// retry clock, and leave the generic fallback intact if no path exists.
func (s *play) qaPlanWalk(from, to point, now time.Time) {
	w := &s.huntWalk
	if now.Before(w.retry) || w.routed && w.goal == to && w.via == from && len(w.remaining) > 0 {
		return
	}
	geo := s.game.geo
	goal := to
	detour := false
	if d := distance2(from, to); d > 2200 {
		goal = point{from.x + int32(1800*float64(to.x-from.x)/d), from.y + int32(1800*float64(to.y-from.y)/d), from.z}
		if z, ok := geo.entrySurface(goal); ok {
			goal.z = z.z
		} else {
			// A straight projection from a village can land on a cliff.
			// Keep the turns to a reachable intermediate cell instead of
			// sending the same long click whenever a short move resets retry.
			via, found := huntDetour(geo, from, to)
			if !found {
				return
			}
			goal, detour = via, true
		}
	} else if absDelta(from.z, to.z) > 64 {
		return
	}
	if !detour && geo.canMoveToTarget(from, goal, geoPolicy{}) {
		return
	}
	path := geo.huntPath(from, goal)
	if len(path) == 0 || path[0] == from || !geo.validHuntRoute(from, goal, path, 64) {
		return
	}
	*w = huntWalk{goal: to, via: from, remaining: path, routed: true}
}
