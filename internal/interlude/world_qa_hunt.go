package interlude

import "time"

// Only the owning QA session samples this window. A historical last_npc
// must never be treated as a live target.
type qaHunt struct {
	window                     huntWindow
	stall                      qaStall
	lesson, rank, teacher      int32
	lessons, returns, timeouts int
	lastPos                    point
}

func (a *qaActor) observeHunt(now time.Time, cursor int, previous *courseTrip) {
	s, p, h := a.session.members[0], &a.party, &a.hunt
	h.window.observe(p, now)
	if previous != nil && previous != p.trip || p.focus != nil {
		s.qaTravel.resetLeg()
	}
	if previous != nil && previous != p.trip && previous.step.restock != nil && previous.step.sale == nil {
		s.qaShop.returned(now, s.selected.Xp, previous.back)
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
	idle := s.qaPilot && s.ownsCharacter() && s.partyReady(now) && !p.resting && !p.waitingParty &&
		p.trip == nil && previous == nil && s.auto == nil && s.closingOn == nil && !s.controlled(now, true) &&
		!now.Before(s.bowReady) && !now.Before(s.autoNext) && len(s.move.path) == 0 && len(s.move.remaining) == 0 &&
		s.stall == nil && s.store == nil && s.bazaar.visit == nil && s.actor.match.Load() == nil && h.lastPos == a.pos
	h.stall.sample(now, idle, focus, rejected)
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
	args := []any{"state", state, "selected", s.target, "hp", int(s.health), "mp", s.mp, "sp", s.selected.Sp,
		"path", len(s.move.path), "segments", len(s.move.remaining), "walk_attempts", s.huntWalk.attempts,
		"field_distance", int(distance3(from, p.home)), "field_found", p.fieldFound, "ticks", w.ticks,
		"moving_ticks", w.moving, "rest_ticks", w.resting, "action_ticks", w.casting, "control_ticks", w.control, "cooldown_ticks", w.cooldown, "no_target", w.none, "assigned", w.assigned, "attacks", w.started,
		"lost_live", w.lostLive, "refusals", h.stall.refusals, "rejected_object", h.stall.rejected}
	if q := s.qaTravel; q.failures > 0 || !q.deadline.IsZero() {
		args = append(args, "route_failures", q.failures, "last_route_failure", q.reason, "failed_npc", q.npc, "walk_rejected", q.rejected, "walk_goal", q.goal)
	}
	if shop := s.qaShop; shop.trips > 0 {
		args = append(args, "shop_trips", shop.trips, "shop_npc", shop.npc, "shop_list", shop.list, "shop_result", shop.result, "shop_failures", shop.failures, "shop_deferred", shop.blocked(now, s.selected.Xp))
	}
	if !h.stall.since.IsZero() {
		args = append(args, "idle_seconds", int(now.Sub(h.stall.since).Seconds()))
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
		args = append(args, "target_npc", target.data.ID, "target_object", target.id, "target_hp", hp,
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

// Re-anchor an idle solo hunt only within walking distance. The next normal
// pulse still applies target priority, visibility, combat and movement rules.
func (a *qaActor) reselectHunt(now time.Time) (string, error) {
	p := &a.party
	if len(p.members) != 1 || p.trip != nil || a.current.quest != 0 {
		return "protected", nil
	}
	s := p.members[0]
	var focus int32
	if p.focus != nil {
		focus = p.focus.id
	}
	w := a.hunt.stall
	if !s.qaPilot || !w.confirmed(now, focus, a.watch.attempts) {
		return "unconfirmed", nil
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
	for _, n := range s.visible {
		if n == nil || n.data == nil || n.id == w.rejected || !huntSpawn(n) || p.response.avoid(n, now) {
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
		if err := clearMissedMob(p.members, old); err != nil {
			return "cancel_failed", err
		}
		r := &p.response
		r.missed[r.cursor] = missedMob{old, old.location(), now.Add(time.Minute)}
		r.cursor = (r.cursor + 1) % len(r.missed)
	}
	p.focus = nil
	p.response.begin(nil, p.members, now)
	p.home = destination
	p.fieldLevel, p.fieldFound = a.current.level, true
	p.nextField = now.Add(30 * time.Second)
	return "local_rescan", nil
}
