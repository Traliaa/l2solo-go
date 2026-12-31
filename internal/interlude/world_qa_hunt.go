package interlude

import "time"

// Only the owning QA session samples this window. A historical last_npc
// must never be treated as a live target.
type qaHunt struct {
	window                     huntWindow
	stall                      qaStall
	pursuit                    qaPursuit
	lesson, rank, teacher      int32
	lessons, returns, timeouts int
	lastPos                    point
}

func (a *qaActor) observeHunt(now time.Time, cursor int, previous *courseTrip) {
	s, p, h := a.session.members[0], &a.party, &a.hunt
	h.window.observe(p, now)
	if d := s.qaCrystal.drop; s.qaCrystal.cGrade && d != nil && now.Sub(d.at) >= d.duration {
		s.qaCrystal = qaCrystalRun{}
	}
	if previous != nil && previous != p.trip || p.focus != nil {
		s.qaTravel.resetLeg()
		if !s.qaCrystal.cGrade || p.focus == nil || p.focus.id != s.qaCrystal.source || p.trip != nil {
			s.qaCrystal.source = 0
		}
	}
	if previous != nil && previous != p.trip && previous.step.restock != nil && previous.step.sale == nil {
		s.qaShop.returned(now, s.selected.Xp, previous.back)
		if previous.step.restock.qaRemote {
			s.qaShop.remoteUntil = now.Add(qaLimit * qaInterval)
		}
	}
	if trip := p.trip; trip != nil && trip.step.lesson.ID != 0 {
		if trip != previous || h.lesson != trip.step.lesson.ID {
			h.lessons++
			h.lesson, h.rank = trip.step.lesson.ID, trip.step.lesson.Level
			if trip.target != nil && trip.target.data != nil {
				h.teacher = trip.target.data.ID
			}
		}
	}
	if previous != nil && previous.step.lesson.ID != 0 {
		if previous.back {
			if previous != p.trip {
				h.returns++
			}
		} else if previous != p.trip {
			h.timeouts++
		}
	}
	var focus, rejected int32
	if p.focus != nil {
		focus = p.focus.id
	}
	if cursor != p.response.cursor {
		if n := p.response.missed[cursor].mob; n != nil {
			rejected = n.id
		}
	}
	available := s.qaPilot && s.ownsCharacter() && s.partyReady(now) && !p.resting && !p.waitingParty &&
		p.trip == nil && previous == nil && s.auto == nil && !s.controlled(now, true) &&
		!now.Before(s.bowReady) && !now.Before(s.autoNext) &&
		s.stall == nil && s.store == nil && s.bazaar.visit == nil && s.actor.match.Load() == nil
	idle := available && s.closingOn == nil && len(s.move.path) == 0 && len(s.move.remaining) == 0 && h.lastPos == a.pos
	h.stall.sample(now, idle, focus, rejected)
	if n := p.focus; available && len(p.members) == 1 && a.current.quest == 0 && n != nil &&
		s.closingOn == n && s.target == n.id && s.closingSpell == nil && !s.bowPursuit &&
		s.huntWatch.target == n && !s.huntWatch.started {
		h.pursuit.sample(now, n.id, distance3(position(s.selected), n.location()))
	} else {
		h.pursuit = qaPursuit{}
	}
	h.lastPos = a.pos
}

func (a *qaActor) huntDetails(now time.Time) []any {
	s, p, h := a.session.members[0], &a.party, &a.hunt
	if s.selected == nil {
		return []any{"state", "no_character"}
	}
	from := position(s.selected)
	target := p.focus
	state := "no_focus"
	switch {
	case p.trip != nil:
		target = p.trip.target
		state = "course"
		if p.trip.step.lesson.ID != 0 {
			state = "training"
		}
		if p.trip.back {
			state = "returning"
			target = nil
		}
	case s.health <= 0:
		state = "dead"
	case s.controlled(now, true):
		state = "controlled"
	case p.resting || s.sitting:
		state = "resting"
	case s.picking != 0:
		state = "pickup"
	case len(s.pending) > 0:
		state = "pending"
	case s.auto != nil:
		state = "attacking"
		target = s.auto
	case s.closingOn != nil:
		state = "closing"
		target = s.closingOn
	case len(s.move.path)+len(s.move.remaining) > 0:
		state = "moving"
	case now.Before(s.ready) || now.Before(s.bowReady):
		state = "cooldown"
	case target != nil:
		state = "focused"
	}
	w := h.window
	kind := s.huntShotKind()
	args := []any{"field_level", p.fieldLevel, "weapon", s.dutyHand(), "adena", s.count(57), "charge_item", s.ownedCharge(kind), "charged", s.shots.loaded[kind] != 0, "state", state, "selected", s.target, "hp", int(s.health), "mp", s.mp, "sp", s.selected.Sp,
		"path", len(s.move.path), "segments", len(s.move.remaining), "walk_attempts", s.huntWalk.attempts,
		"field_distance", int(distance3(from, p.home)), "field_found", p.fieldFound, "ticks", w.ticks,
		"moving_ticks", w.moving, "rest_ticks", w.resting, "action_ticks", w.casting, "control_ticks", w.control, "cooldown_ticks", w.cooldown, "no_target", w.none, "assigned", w.assigned, "attacks", w.started,
		"lost_live", w.lostLive, "refusals", h.stall.refusals, "rejected_object", h.stall.rejected}
	args = append(args, "field_x", p.home.x, "field_y", p.home.y, "field_z", p.home.z, "hunt_only", s.qaHunting(now))
	if trip := p.trip; trip != nil && s.qaKnightHunt(trip.step) {
		args = append(args, "trip_local_scans", trip.qaScans, "trip_local_switches", trip.qaSwitches)
	}
	if p.campus != nil && a.current.quest != 0 && a.current.quest == a.path.quest && s.selected.ClassID == a.path.starter {
		step := s.careerStep(p.campus)
		if step.npc != 0 {
			args = append(args, "objective_npc", step.npc)
		} else if len(step.mobs) > 0 {
			args = append(args, "objective_mobs", step.mobs)
		}
	}
	if q := s.qaTravel; q.hasClick {
		args = append(args, "last_goal_x", q.lastGoal.x, "last_goal_y", q.lastGoal.y, "last_goal_z", q.lastGoal.z,
			"last_click_x", q.lastClick.x, "last_click_y", q.lastClick.y, "last_click_z", q.lastClick.z)
	}
	if q := s.qaTravel; q.hasFailedField {
		args = append(args, "failed_field_x", q.failedField.x, "failed_field_y", q.failedField.y, "failed_field_z", q.failedField.z)
		if prev := q.recentFields[1]; !prev.when.IsZero() && now.Sub(prev.when) < qaInterval {
			args = append(args, "previous_failed_field_x", prev.at.x, "previous_failed_field_y", prev.at.y, "previous_failed_field_z", prev.at.z)
		}
	}
	if q := s.qaTravel; q.failures > 0 || !q.deadline.IsZero() {
		args = append(args, "route_failures", q.failures, "last_route_failure", q.reason, "failed_npc", q.npc, "walk_rejected", q.rejected, "walk_goal", q.goal)
	}
	if s.qaArtisan() && (s.journal[216] == 6 || s.journal[221] == 8) {
		var rank int32
		for _, skill := range s.learned {
			if skill.ID == 248 && !skill.disabled {
				rank = skill.DisplayLevel
			}
		}
		args = append(args, "crystallize_rank", rank, "d_crystals", s.count(1458), "rings", s.count(3139), "titan_key", s.count(3030), "crystal_target", s.qaCrystal.item)
	}
	if pair := s.qaPair; len(pair.blocked) > 0 {
		args = append(args, "pair_blocked", len(pair.blocked), "pair_restore", pair.restore.ObjectID)
	}
	if shop := s.qaShop; shop.trips > 0 {
		args = append(args, "shop_trips", shop.trips, "shop_npc", shop.npc, "shop_list", shop.list, "shop_result", shop.result, "shop_failures", shop.failures, "shop_deferred", s.qaHunting(now) || shop.blocked(now, s.selected.Xp))
	}
	if !h.stall.since.IsZero() {
		args = append(args, "idle_seconds", int(now.Sub(h.stall.since).Seconds()))
	}
	if state == "closing" && s.huntWatch.target == target {
		args = append(args, "first_attack_started", s.huntWatch.started)
	}
	if w := h.pursuit; w.target != 0 {
		args = append(args, "closing_object", w.target, "closing_best_distance", int(w.best), "closing_stalled_seconds", int(now.Sub(w.since).Seconds()))
	}
	if target == nil && s.target != 0 {
		if selected := s.visible[s.target]; selected != nil && selected.data != nil {
			args = append(args, "selected_npc", selected.data.ID, "selected_distance", int(distance3(from, selected.location())))
		}
	}
	if target != nil && target.data != nil {
		to := target.location()
		target.mu.Lock()
		hp := target.hp
		target.mu.Unlock()
		args = append(args, "target_npc", target.data.ID, "target_object", target.id, "target_hp", hp, "target_x", to.x, "target_y", to.y, "target_z", to.z,
			"distance", int(distance3(from, to)), "visible", s.visible[target.id] == target)
		if s.game.geo != nil && distance3(from, to) <= 900 {
			args = append(args, "sight", s.game.geo.huntSight(from, to), "direct_walk", s.game.geo.canMoveToTarget(from, to, geoPolicy{}))
		}
	}
	if h.lessons > 0 {
		var learned int32
		for _, v := range s.learned {
			if v.ID == h.lesson {
				learned = v.DisplayLevel
			}
		}
		args = append(args, "teacher", h.teacher, "lesson", h.lesson, "requested_rank", h.rank, "learned_rank", learned,
			"lesson_trips", h.lessons, "lesson_returns", h.returns, "lesson_interrupted", h.timeouts)
	}
	return args
}

// Re-anchor an idle hunt or replace an unproductive melee pursuit. The next
// normal pulse still applies target priority, visibility and combat rules.
func (a *qaActor) reselectHunt(now time.Time) (string, error) {
	p := &a.party
	waitingForLevel := a.current.level == 19 && a.current.class == a.path.starter &&
		a.current.quest == a.path.quest && a.current.goal.proof
	if len(p.members) != 1 || p.trip != nil || a.current.quest != 0 && !waitingForLevel {
		return "protected", nil
	}
	s := p.members[0]
	var focus int32
	if p.focus != nil {
		focus = p.focus.id
	}
	w := a.hunt.stall
	closing := a.current.quest == 0 && a.hunt.pursuit.confirmed(now, focus, a.watch.attempts)
	if !s.qaPilot || !closing && !w.confirmed(now, focus, a.watch.attempts) {
		return "unconfirmed", nil
	}
	if closing {
		if s.closingOn != p.focus || s.target != focus || s.auto != nil || s.closingSpell != nil || s.bowPursuit ||
			s.huntWatch.target != p.focus || s.huntWatch.started || p.priority(p.focus, now) != 1 {
			return "busy", nil
		}
		w.rejected = focus
	}
	if !s.ownsCharacter() || !s.partyReady(now) || s.actor.roster() != nil || p.underAttack() || s.health < .4*s.base().hp ||
		s.target != 0 && s.target != w.rejected {
		return "busy", nil
	}
	from := position(s.selected)
	probe := huntingParty{members: p.members, home: from, fieldLevel: a.current.level, fieldFound: true}
	var best *npc
	var destination point
	bestDistance := 901.
	if closing {
		// Avoid swapping between two similarly distant moving targets.
		bestDistance = min(a.hunt.pursuit.best, distance3(from, p.focus.location())) - 80
	}
	for _, n := range s.visible {
		if n == nil || n.data == nil || n.id == w.rejected || !huntSpawn(n) || p.response.avoid(n, now) || p.claims[n] != nil && p.claims[n] != p {
			continue
		}
		to := n.location()
		d := distance3(from, to)
		if d > 900 || d > bestDistance || d == bestDistance && best != nil && n.id >= best.id {
			continue
		}
		n.mu.Lock()
		alive := n.hp > 0
		n.mu.Unlock()
		if !alive || probe.priority(n, now) != 1 || !s.game.geo.huntSight(from, to) || !s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
			continue
		}
		best, bestDistance, destination = n, d, to
	}
	if best == nil {
		return "no_local_alternative", nil
	}
	if old := s.visible[w.rejected]; old != nil {
		if closing {
			if err := s.processAt(s.ctx, packet{0x37}.short(0), now); err != nil {
				return "cancel_failed", err
			}
			if s.closingOn != nil || s.target != 0 {
				return "busy", nil
			}
		} else if err := clearMissedMob(p.members, old); err != nil {
			return "cancel_failed", err
		}
		r := &p.response
		r.missed[r.cursor] = missedMob{old, old.location(), now.Add(time.Minute)}
		r.cursor = (r.cursor + 1) % len(r.missed)
	}
	p.focus = nil
	if closing {
		p.focus = best
	}
	p.response.begin(p.focus, p.members, now)
	p.home = destination
	p.fieldLevel, p.fieldFound = a.current.level, true
	p.nextField = now.Add(30 * time.Second)
	if closing {
		return "closing_rescan", nil
	}
	return "local_rescan", nil
}
