package interlude

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Read-only spawn lists shared by all parties in a world. NPC positions,
// health and hostility are checked again at the time of each decision.
type courseMap struct {
	normalPaths                                  bool
	qaEquipment                                  bool
	outfits, books                               []qaOutfit
	errands                                      bool
	buyers                                       []*npc
	ingredients                                  map[int32]bool
	stores                                       []townStore
	arena                                        bool
	noble                                        bool
	masters                                      []*npc
	trioThird, populationThird                   bool
	spoil                                        map[int32][]int32
	extended                                     bool
	drops                                        map[int32][]int32
	vendors                                      []vendorItem
	byID                                         map[int32][]*npc
	teachers                                     map[int32][]*npc
	gates                                        []*npc
	knight, racial, trioSecond, populationSecond bool
	grounds                                      map[int32][]*npc
}

func (m *courseMap) index(g *Game) {
	if m.byID != nil {
		return
	}
	m.ingredients = make(map[int32]bool)
	for _, r := range g.recipes {
		m.ingredients[r.Scroll] = true
		for _, v := range r.Materials {
			m.ingredients[v.ID] = true
		}
	}
	m.spoil = make(map[int32][]int32)
	m.drops = make(map[int32][]int32)
	m.grounds = make(map[int32][]*npc)
	m.byID = make(map[int32][]*npc)
	m.teachers = make(map[int32][]*npc)
	for _, group := range g.npcs {
		for _, n := range group {
			if n == nil || n.data == nil {
				continue
			}
			id := n.data.ID
			m.byID[id] = append(m.byID[id], n)
			if n.monster() {
				if huntSpawn(n) {
					if len(m.byID[id]) == 1 {
						for _, v := range n.data.Spoil {
							if v.Chance > 0 && v.Max > 0 {
								m.spoil[v.ID] = append(m.spoil[v.ID], id)
							}
						}
						for _, group := range n.data.Groups {
							for _, item := range group.Items {
								if group.Chance > 0 && item.Chance > 0 && item.Max > 0 {
									m.drops[item.ID] = append(m.drops[item.ID], id)
								}
							}
						}
					}
					m.grounds[n.data.Level] = append(m.grounds[n.data.Level], n)
				}
				continue
			}
			if subclassTeacher(n) != 0 {
				m.masters = append(m.masters, n)
			}
			if n.data.Type == "Merchant" && (!m.qaEquipment || qaMerchantFloor(g.geo, n.location())) {
				m.indexVendor(g, n)
				if hasBypass(n.data.pages[0], "npc_%objectId%_Sell") {
					m.buyers = append(m.buyers, n)
				}
			}
			if len(g.gates[id]) > 0 && (hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") || hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL")) {
				m.gates = append(m.gates, n)
			}
			if !hasBypass(n.data.pages[0], "npc_%objectId%_SkillList") {
				continue
			}
			for _, class := range g.teachers[id] {
				m.teachers[class] = append(m.teachers[class], n)
			}
		}
	}
}

func (s *play) qaKnightHunt(step courseStep) bool {
	if !s.qaPilot || len(step.mobs) == 0 || step.trial != 0 {
		return false
	}
	switch s.selected.ClassID {
	case 5:
		return step.holyBook
	case 0:
		return s.journal[402] == 1 && len(step.mobs) == 1 && step.mobs[0] == 20775
	case 18:
		return s.journal[406] == 1 && slices.Equal(step.mobs, racialObjective(406, 1, s.count).mobs)
	}
	return false
}

func (s *play) qaDirectMob(n *npc, from, to point) bool {
	return s.visible[n.id] == n && distance3(from, to) < 900 && s.game.geo != nil &&
		s.game.geo.huntSight(from, to) && s.game.geo.canMoveToTarget(from, to, geoPolicy{})
}

func (m *courseMap) find(s *play, step courseStep, now time.Time) *npc {
	return m.findTarget(s, step, now, false)
}

// Toma rotates outside the static spawn index. Use the same instance
// as the dwarf dialogue when an autonomous Artisan is sent to him.
func (s *play) courseToma(step courseStep, now time.Time) *npc {
	if step.npc != 30556 || step.trial != 221 && step.trial != 231 || !s.worldBot || s.game.server.ID != 1 ||
		!s.ownsCharacter() || !s.qaPilot && !strings.HasPrefix(s.user, "w1_starter_") || s.game.dwarves == nil || s.game.tomaData == nil {
		return nil
	}
	return s.game.currentToma(now)
}

func (m *courseMap) findTarget(s *play, step courseStep, now time.Time, localOnly bool) *npc {
	var best *npc
	from := position(s.selected)
	distance := math.Inf(1)
	// Keep the nearest fallback for ordinary detours and distant travel.
	preferDirect := localOnly || s.qaKnightHunt(step)
	bestDirect := false
	consider := func(group []*npc) {
		for _, n := range group {
			if step.holyBook && !s.qaHolyCandidate(n, now) {
				continue
			}
			if localOnly && s.visible[n.id] != n {
				continue
			}
			if step.npc == 30556 && s.game.dwarves != nil && n != s.game.currentToma(now) {
				continue
			}
			if n.monster() != (len(step.mobs) > 0) || n.raid != nil && step.trial != 234 && step.trial != 246 || step.unused != 0 && step.unused&n.soulBit == 0 || n.castleGuard || n.castleTower || n.dwarfOwner != 0 && (step.trial == 0 || n.dwarfOwner != s.selected.ObjectID) {
				continue
			}
			to := n.location()
			d := distance3(from, to)
			if s.qaPilot && step.lesson.ID != 0 {
				var ok bool
				d, ok = m.qaLessonDistance(s, n, step.lesson, now)
				if !ok {
					continue
				}
			}
			direct := preferDirect && s.qaDirectMob(n, from, to)
			if (localOnly || bestDirect) && !direct {
				continue
			}
			if direct == bestDirect && (d > distance || d == distance && best != nil && n.id >= best.id) {
				continue
			}
			if n.monster() {
				if n.health(now, 0) <= 0 {
					continue
				}
				n.mu.Lock()
				enemy := n.enemy()
				n.mu.Unlock()
				if enemy != nil && enemy != s.actor {
					continue
				}
			}
			distance, best, bestDirect = d, n, direct
		}
	}
	if toma := s.courseToma(step, now); toma != nil {
		consider([]*npc{toma})
		return best
	}
	if step.trial == 234 || step.trial == 242 || step.trial == 348 {
		for _, n := range s.game.temporaryNPCs(now) {
			if n.data.ID == step.npc || slices.Contains(step.mobs, n.data.ID) {
				consider([]*npc{n})
			}
		}
		if best != nil {
			return best
		}
	}
	if step.trial != 0 {
		if step.trial >= 70 && step.trial <= 98 && s.career != nil {
			for n, id := range s.career.objects {
				if id == step.trial && (n.data.ID == step.npc || slices.Contains(step.mobs, n.data.ID)) && s.careerOwns(n, id, now) {
					consider([]*npc{n})
				}
			}
			if best != nil {
				return best
			}
		}
		for _, n := range s.visible {
			if (n.data.ID == step.npc || slices.Contains(step.mobs, n.data.ID)) && (n.dwarfOwner == s.selected.ObjectID || s.career != nil && s.careerOwns(n, step.trial, now)) {
				consider([]*npc{n})
			}
		}
		if best != nil {
			return best
		}
	}
	switch {
	case step.lesson.ID != 0:
		consider(m.teachers[s.selected.ClassID])
	case step.npc != 0:
		consider(m.byID[step.npc])
	default:
		for _, id := range step.mobs {
			if id == 27045 {
				for _, n := range s.visible {
					if n.data.ID == id {
						consider([]*npc{n})
					}
				}
				// Take an unclaimed summoned leader before hunting more goblins.
				if best != nil {
					return best
				}
			} else {
				consider(m.byID[id])
			}
		}
	}
	return best
}

// A long walk can pass a newly respawned quest mob. Only break the original
// route for a local attack, without extending either deadline.
func (m *courseMap) qaKnightTarget(trip *courseTrip, now time.Time) *npc {
	s, step, target := trip.actor, trip.step, trip.target
	if !s.qaKnightHunt(step) || s.qaDirectMob(target, position(s.selected), target.location()) {
		return target
	}
	if s.selected.ClassID == 0 {
		if s.knight == nil {
			return target
		}
		if _, _, mobs := s.knight.saved.Objective(); !slices.Equal(mobs, step.mobs) {
			return target
		}
	}
	trip.qaScans++
	if next := m.findTarget(s, step, now, true); next != nil && next != target {
		trip.qaSwitches++
		return next
	}
	return target
}

// A gate is useful only if the total walking distance actually decreases.
// The ordinary gate menu still verifies destination, price and level.
func (m *courseMap) gate(s *play, to point, now time.Time) (*npc, int) {
	return m.courseGate(s, to, now, false)
}

func (m *courseMap) courseGate(s *play, to point, now time.Time, profession bool) (*npc, int) {
	from := position(s.selected)
	best := distance3(from, to) - 1500
	var gate *npc
	index := 0
	if best < 3000 {
		return nil, 0
	}
	level := s.base().level
	for _, n := range m.gates {
		if (s.qaPilot || profession) && now.Before(s.qaTravel.gateRetry[n]) {
			continue
		}
		approach := distance3(from, n.location())
		if approach >= best {
			continue
		}
		for i, d := range s.game.gates[n.data.ID] {
			if !d.allowed(level) || d.normalCost(level, s.activeSlot > 0, now) > s.count(57) {
				continue
			}
			dest := point{d.X, d.Y, d.Z}
			score := approach + distance3(dest, to)
			if score >= best {
				continue
			}
			if _, ok := s.game.geo.entrySurface(dest); !ok {
				continue
			}
			gate, index, best = n, i, score
		}
	}
	return gate, index
}

func (m *courseMap) walk(s *play, to point, now time.Time) error {
	gate, index := m.gate(s, to, now)
	return s.walkViaGate(to, gate, index, now)
}

func (s *play) walkViaGate(to point, gate *npc, index int, now time.Time) error {
	return s.walkViaCourseGate(to, gate, index, now, false)
}

func (s *play) walkViaCourseGate(to point, gate *npc, index int, now time.Time, profession bool) error {
	if gate != nil {
		from := position(s.selected)
		at, approaching := s.courseGateWaypoint(from, gate, profession)
		if !approaching && distance3(from, at) <= 220 && s.visible[gate.id] == gate {
			err := s.visitGate(gate, index, now)
			// ActionFailed also returns nil. Travel commits the new position
			// synchronously, so a stationary visitor can try a different leg.
			if (s.qaPilot || profession) && err == nil && s.selected != nil && position(s.selected) == from {
				s.qaTravel.rejectGate(gate, from, to, now)
				s.huntWalk = huntWalk{}
			}
			return err
		}
		to = at
	}
	return s.walkProfessionLeg(to, now, profession)
}

func (s *play) visitGate(gate *npc, index int, now time.Time) error {
	cmd := fmt.Sprintf("npc_%d_showTeleports", gate.id)
	if hasBypass(gate.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
		cmd += " NORMAL"
	}
	return s.visitCourse(gate, dialog(gate.data.ID, cmd, fmt.Sprintf("npc_%d_teleport NORMAL %d", gate.id, index)), now)
}

func (s *play) walkCourseLeg(to point, now time.Time) error {
	return s.walkProfessionLeg(to, now, false)
}

// Ordinary first-profession trips reuse the bounded walk planner, without
// enabling QA-only routing, items, rates, or solo-party behaviour.
func (s *play) walkProfessionLeg(to point, now time.Time, profession bool) error {
	from := position(s.selected)
	if s.qaPilot || profession {
		// A short successful turn must not inherit the previous click's
		// rejection count and activate a detour on an open segment.
		if s.qaTravel.hasClick && from == s.qaTravel.lastClick && to != s.qaTravel.lastGoal {
			s.huntWalk = huntWalk{}
		}
		s.qaPlanWalk(from, to, now)
	}
	goal := to
	to, ok := s.huntWalk.waypoint(s.game.geo, from, to, now)
	if !ok {
		return nil
	}
	if s.qaPilot || profession {
		s.qaTravel.lastGoal, s.qaTravel.lastClick, s.qaTravel.hasClick = goal, to, true
	}
	return s.process(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1))
}

type courseTrip struct {
	ivoryWalk      []point
	actor          *play
	step           courseStep
	target         *npc
	until          time.Time
	back           bool
	last           point
	stalled        time.Time
	profession     bool
	orcRouteNext   int
	orcRouteJoined bool

	// Diagnostic counts for this trip only. Neither indicates quest credit.
	qaScans, qaSwitches int
}

// Keep the new navigation scoped to owned, regular world-one starter bots
// on a real career objective. Lessons and shopping keep their existing routes.
func (s *play) ordinaryFirstCourse(m *courseMap) bool {
	if !m.racial || s.qaPilot || !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() || !strings.HasPrefix(s.user, "w1_starter_") {
		return false
	}
	switch s.selected.ClassID {
	case 0, 10, 18, 31, 44, 53:
		return s.base().level >= 19
	}
	return false
}

// A successful town restart invalidates the approach from the old field.
// Leave the planning clock, failed gate cooldowns and party camp intact.
func (t *huntingParty) resetRestartedCourse(s *play) {
	trip := t.trip
	if trip == nil || trip.actor != s || !trip.profession || trip.back || trip.step.restock != nil || trip.step.lesson.ID != 0 ||
		s.qaPilot || !s.worldBot || s.game.server.ID != 1 || !strings.HasPrefix(s.user, "w1_starter_") || !s.ownsCharacter() {
		return
	}
	t.trip = nil
	s.huntWalk = huntWalk{farm: s.huntWalk.farm, defense: s.huntWalk.defense}
	s.qaTravel.hasClick = false
	s.qaTravel.lastClick, s.qaTravel.lastGoal = point{}, point{}
}

func (t *huntingParty) chooseCourse(now time.Time) *courseTrip {
	for _, quest := range []bool{true, false} {
		for i := range t.members {
			index := (t.turn + i) % len(t.members)
			s := t.members[index]
			if !s.partyIdle() || s.auto != nil || s.closingOn != nil || s.needsTrialWeapon() || s.needsKadeshBow(now) {
				continue
			}
			var step courseStep
			profession := false
			if quest {
				if trip := s.nearbyTutorial(t.campus, now); trip != nil {
					t.turn = (index + 1) % len(t.members)
					return trip
				}
				step = s.careerStep(t.campus)
				profession = (step.npc != 0 || len(step.mobs) > 0) && s.ordinaryFirstCourse(t.campus)
				if step.use == 0 && step.npc == 0 && len(step.mobs) == 0 {
					if trip := s.shadowTrip(t.campus, now); trip != nil && (trip.step.shadowField == nil || t.safeDeparture()) {
						t.turn = (index + 1) % len(t.members)
						s.shadowRetry = now.Add(30 * time.Second)
						return trip
					}
					if t.qaHolyRecall(s, now) {
						step.use = 736
					} else {
						if trip := t.qaIvoryTrip(s, now); trip != nil {
							return trip
						}
						step = s.supplyStep(t.campus, now)
					}
				}
			} else {
				if s.qaHunting(now) {
					continue
				}
				step.lesson = s.nextLesson()
			}
			if step.use != 0 && s.count(step.use) > 0 {
				return &courseTrip{actor: s, step: step, until: now.Add(time.Minute)}
			}
			if step.npc == 0 && step.lesson.ID == 0 && len(step.mobs) == 0 {
				continue
			}
			var n *npc
			if step.restock != nil {
				if !t.safeDeparture() {
					continue
				}
				n = step.restock.vendor
			} else {
				n = t.campus.find(s, step, now)
				// A missing quest target must not starve ordinary restocking.
				if n == nil && quest && !now.Before(s.nextSupply) && t.safeDeparture() {
					step = s.supplyStep(t.campus, now)
					profession = false
					if step.restock != nil {
						n = step.restock.vendor
					}
				}
			}
			if n == nil {
				continue
			}
			if s.qaPilot && step.restock != nil && step.sale == nil {
				if s.qaHunting(now) || s.qaShop.blocked(now, s.selected.Xp) {
					continue
				}
				s.qaShop.begin(step)
			}
			if step.key {
				step.commands = []string{fmt.Sprintf("npc_%d_Buy 3000400", n.id)}
			}
			if step.buy.id != 0 || step.restock != nil {
				step.commands = []string{fmt.Sprintf("npc_%d_Buy %d", n.id, step.list)}
			}
			if step.lesson.ID != 0 {
				step.commands = []string{fmt.Sprintf("npc_%d_SkillList", n.id)}
			}
			t.turn = (index + 1) % len(t.members)
			return &courseTrip{actor: s, step: step, target: n, until: now.Add(8 * time.Minute), profession: profession}
		}
	}
	return t.qaHolyTrip(now)
}

// One party member owns the current errand. Only that character attacks
// a quest monster so the normal kill hook can credit its actual finisher.
func (t *huntingParty) coursePulse(now time.Time) (bool, error) {
	if t.campus == nil {
		return false, nil
	}
	if t.trip == nil {
		if now.Before(t.nextCourse) {
			return false, nil
		}
		t.nextCourse = now.Add(10 * time.Second)
		t.trip = t.chooseCourse(now)
		if t.trip != nil && t.trip.step.lesson.ID != 0 {
			// After restoring a session, home is still the spawn. The other
			// hunters guard their actual camp while the trainee is away.
			if t.fieldLevel == 0 && len(t.members) > 1 {
				t.home = t.rendezvous(t.trip.actor)
			}
			t.trip.until = now.Add(2 * time.Minute)
		}
		if t.trip == nil {
			return false, nil
		}
	}
	trip := t.trip
	s := trip.actor
	if t.campus.errands && trip.step.restock != nil && s.errand == nil && s.inside {
		if err := s.startErrand(trip.step); err != nil {
			return true, err
		}
	}
	if run := trip.step.restock; s.inside && s.qaPilot && run != nil && run.qaReturnBlocked {
		// Preserve the saved errand for readmission. The QA watchdog
		// still observes the unchanged objective and stops at 3/3.
		return true, nil
	}
	if trip.step.holyBook && (!s.inside || !now.Before(trip.until) || !s.qaNeedsHolyBook() || s.qaSavingForTrial()) {
		t.qaFinishHolyTrip(now, s.inside && !now.Before(trip.until))
		return false, nil
	}
	if !s.inside || !now.Before(trip.until) {
		if s.inside && t.qaOptionalTrip() {
			return t.qaLeaveTown(now, "deadline")
		}
		return t.stopCourse(now)
	}
	if len(s.trialKills) > 0 || len(s.pathKills) > 0 || s.knight != nil && len(s.knight.pending) > 0 {
		return true, nil
	}
	if len(s.pending) > 0 || len(s.move.path) > 0 || len(s.move.remaining) > 0 || now.Before(s.ready) {
		return true, nil
	}
	from := position(s.selected)
	if trip.ivoryWalk != nil && s.controlled(now, true) {
		// Root blocks movement. Keep the original deadline, without retrying clicks.
		trip.stalled = time.Time{}
		return true, nil
	}
	if trip.stalled.IsZero() || distance3(from, trip.last) > 40 || s.auto != nil {
		trip.last = from
		trip.stalled = now.Add(20 * time.Second)
	} else if !now.Before(trip.stalled) {
		if trip.step.holyBook {
			t.qaFinishHolyTrip(now, true)
			return false, nil
		}
		if t.qaOptionalTrip() {
			return t.qaLeaveTown(now, "stationary")
		}
		return t.stopCourse(now)
	}
	if trip.ivoryWalk != nil {
		return t.qaIvoryPulse(now)
	}
	if trip.back {
		if t.qaOptionalTrip() {
			return t.qaResumeHunt(now)
		}
		// A solo quest has no camp to rejoin. Re-evaluate the authoritative
		// next objective from this position instead of walking to an old spawn.
		if s.qaPilot && len(t.members) == 1 {
			t.trip = nil
			t.qaAnchor(s)
			t.nextCourse = now.Add(10 * time.Second)
			return false, nil
		}
		dest := t.home
		if trip.step.shadowField != nil {
			dest = *trip.step.shadowField
		}
		if run := trip.step.restock; run != nil {
			dest = run.field
		}
		if trip.step.lesson.ID != 0 {
			dest = t.rendezvous(s)
		}
		if distance3(from, dest) < 240 {
			if trip.step.restock != nil {
				if s.errand != nil {
					if err := s.savePosition(s.ctx); err != nil {
						return true, err
					}
				}
				if err := s.finishErrand(); err != nil {
					return true, err
				}
				if t.allowed(t.campMob, now) {
					t.focus = t.campMob
					t.response = t.campResponse
				}
				t.campMob = nil
				if trip.step.sale != nil {
					s.nextUnload = now.Add(2 * time.Minute)
				} else {
					s.nextSupply = now.Add(time.Minute)
				}
				t.nextCourse = now.Add(10 * time.Second)
			}
			if trip.step.lesson.ID != 0 {
				t.nextCourse = now.Add(time.Minute)
				t.fieldLevel = 0
			}
			t.trip = nil
			return false, nil
		}
		return true, trip.walk(t.campus, dest, now)
	}
	n := trip.target
	if current := s.courseToma(trip.step, now); current != nil && current != n {
		// Discard the old destination, never renew either deadline.
		trip.target = current
		return true, nil
	}
	if n == nil {
		t.trip = nil
		if trip.step.use == 736 && s.qaPilot {
			if !t.qaHolyRecall(s, now) {
				return false, nil
			}
			s.qaTravel.holyRecall = now.Add(qaInterval)
			t.fieldLevel = 0
			before := s.count(736)
			err := s.processAt(s.ctx, packet{0x14}.ints(s.findItem(736).ObjectID, 0), now)
			if s.count(736) < before {
				s.qaTravel.holyOnFoot = true
			}
			return true, err
		}
		if v := s.findItem(trip.step.use); v != nil {
			return true, s.process(s.ctx, packet{0x14}.ints(v.ObjectID, 0))
		}
		return true, nil
	}
	if n.monster() {
		if s.auto == nil && s.closingOn == nil && (!trip.step.holyBook || n.health(now, 0) > 0) {
			n = t.campus.qaKnightTarget(trip, now)
			trip.target = n
		}
		if n.data.ID == 29020 && trip.step.trial == 234 {
			if s.count(4673) > 0 {
				if s.auto != nil || s.closingOn != nil {
					return true, s.action(packet{0x37}.short(0), now)
				}
				return true, t.continueCourse(now)
			}
			if s.dutyHand() != 4665 {
				t.trip = nil
				t.nextCourse = now
				return true, nil
			}
		}

		if trip.step.trial >= 70 && trip.step.trial <= 98 && s.career != nil && s.career.saga.Hits == 15 && s.journal[trip.step.trial] == 17 {
			if s.auto != nil || s.closingOn != nil {
				return true, s.action(packet{0x37}.short(0), now)
			}
			return true, t.continueCourse(now)
		}
		if n.health(now, 0) <= 0 {
			if s.auto != nil || s.closingOn != nil {
				return true, s.action(packet{0x37}.short(0), now)
			}
			return true, t.continueCourse(now)
		}
		n.mu.Lock()
		enemy := n.enemy()
		n.mu.Unlock()
		// A delayed credit can finish the objective before our next decision.
		// Another hunter claiming the respawn must not redirect us to camp.
		if enemy != s.actor && s.auto == nil && s.closingOn == nil && trip.profession &&
			trip.step.trial == 0 && len(trip.step.mobs) > 0 && !s.localMapBot && s.activeSlot == 0 &&
			s.ordinaryFirstCourse(t.campus) {
			// Q410 can also switch species without changing quest stage.
			step := s.careerStep(t.campus)
			if step.npc != 0 || len(step.mobs) > 0 && !slices.Contains(step.mobs, n.data.ID) {
				return true, t.continueCourse(now)
			}
		}
		if enemy != nil && enemy != s.actor {
			if trip.step.holyBook {
				t.qaFinishHolyTrip(now, false)
				return false, nil
			}
			// A different hunter can engage the selected mob during our walk.
			// Stay on this assignment only when the current objective still
			// matches and a free, visible replacement is directly reachable.
			if trip.profession && !s.localMapBot && s.activeSlot == 0 && s.auto == nil && s.closingOn == nil &&
				s.ordinaryFirstCourse(t.campus) && len(trip.step.mobs) > 0 && trip.step.trial == 0 &&
				slices.Equal(s.careerStep(t.campus).mobs, trip.step.mobs) {
				if next := t.campus.findTarget(s, trip.step, now, true); next != nil && next != n {
					trip.target = next
					return true, nil
				}
			}
			trip.back = true
			return true, s.action(packet{0x37}.short(0), now)
		}
		if s.auto != nil || s.closingOn != nil {
			return true, nil
		}
		if s.visible[n.id] == n && distance3(from, n.location()) < 900 {
			if s.qaPilot && trip.step.crystal != 0 && s.qaCrystal.receipt.ObjectID == 0 {
				s.qaCrystal = s.qaCrystalTarget(t.campus, n, trip.step.crystal)
			}
			if s.bartzSpoilEnabled() && t.bartzSpoilers(now).pick(n) == s {
				if busy, err := s.markSpoil(now, n); busy || err != nil {
					trip.stalled = time.Time{}
					return true, err
				}
			}
			err := s.engageMob(n, now)
			if s.auto == n || s.closingOn == n || len(s.pending) > 0 || now.Before(s.bowReady) {
				trip.stalled = time.Time{}
			} else if maxWait := now.Add(3 * time.Second); trip.stalled.After(maxWait) {
				trip.stalled = maxWait
				// The ordinary attack path already tried to go around cover.
				// Scan once when shortening the deadline, never on every retry.
				if err == nil && trip.profession && !s.qaPilot && s.worldBot && s.game.server.ID == 1 && s.ownsCharacter() &&
					strings.HasPrefix(s.user, "w1_starter_") && trip.step.trial == 0 && s.target == n.id &&
					len(s.move.path)+len(s.move.remaining) == 0 && !s.qaDirectMob(n, from, n.location()) {
					if next := t.campus.findTarget(s, trip.step, now, true); next != nil {
						trip.target = next
					}
				}
			}
			return true, err
		}
	} else if s.visible[n.id] == n && distance3(from, n.location()) <= 220 && s.game.geo.canSeeTarget(from, n.location()) {
		actorID := s.selected.ObjectID
		prev := s.selected.ClassID
		if trip.step.restock != nil {
			if err := s.markReturning(); err != nil {
				return true, err
			}
		}
		if s.qaPilot && trip.step.restock != nil && trip.step.sale == nil {
			defer s.qaShop.finishVisit(s, trip.step, s.shopCounts(trip.step))
		}
		if err := s.visitCourse(n, trip.step, now); err != nil {
			return true, err
		}
		if s.selected == nil {
			t.trip = nil
			t.nextCourse = now.Add(10 * time.Second)
			if len(s.chars) != 1 || s.chars[0].OwnerName != s.user || s.chars[0].ObjectID != actorID {
				return true, errRefused
			}
			for _, msg := range []packet{packet{13}.ints(0), {3}} {
				if err := s.process(s.ctx, msg); err != nil {
					return true, err
				}
			}
			if !s.ownsCharacter() {
				return true, errRefused
			}
			s.publishPeer()
			t.fieldLevel = 0
			return true, nil
		}
		if prev != s.selected.ClassID {
			if err := s.resumeTraining(s.ctx); err != nil {
				return true, err
			}
			s.publishPeer()
		}
		return true, t.continueCourse(now)
	}
	return t.qaTripWalk(n.location(), now)
}

func (t *huntingParty) continueCourse(now time.Time) error {
	trip := t.trip
	s := trip.actor
	if trip.step.holyBook {
		t.qaFinishHolyTrip(now, false)
		return nil
	}
	if trip.step.lesson.ID == 0 && trip.step.restock == nil && trip.step.shadowField == nil {
		// Chained quest kills skip the normal equipment pass. Yield once
		// before planning a weapon-gated fight. A refused UseItem keeps
		// the usual upgradeGear retry interval and cannot open a new trip.
		if trip.step.trial != 0 && (s.needsTrialWeapon() || s.needsKadeshBow(now)) {
			t.trip = nil
			t.nextCourse, t.nextGear = now, now
			return nil
		}
		step := s.careerStep(t.campus)
		if n := t.campus.find(s, step, now); !step.key && n != nil && (n != trip.target || !slices.Equal(step.commands, trip.step.commands)) {
			trip.target, trip.step = n, step
			trip.orcRouteNext, trip.orcRouteJoined = 0, false
			trip.stalled = time.Time{}
			trip.until = now.Add(8 * time.Minute)
			return nil
		}
	}
	trip.stalled = time.Time{}
	trip.back = true
	if trip.step.lesson.ID != 0 {
		trip.until = now.Add(2 * time.Minute)
	}
	return nil
}
