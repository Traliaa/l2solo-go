package interlude

import (
	"slices"
	"time"
)

const (
	holyBookID  = 3053
	holyGolemID = 20565
)

// Always rebuild the objective from the actual character. In particular,
// an acquired rank consumes its book and must not start another hunt.
func (s *play) qaNeedsHolyBook() bool {
	if !s.qaPilot || !s.worldBot || !s.ownsCharacter() || s.selected.ClassID != 5 || s.count(holyBookID) > 0 {
		return false
	}
	t := s.base()
	if t.level < 40 || t.level >= 50 || slices.ContainsFunc(t.skills, func(d skillDefinition) bool { return d.ID == 262 }) {
		return false
	}
	for _, v := range t.training {
		if v.ID == 262 && v.Level == 1 && v.NPC && !v.Auto && v.Required <= t.level && v.Cost > 0 && v.Def.DisplayLevel == 1 && combatBook(v) && qaHolyBlessing(t, v.Def) {
			return true
		}
	}
	return false
}

func (m *courseMap) holyRouteAvailable() bool {
	return m != nil && len(m.teachers[5]) > 0 && len(m.byID[holyGolemID]) > 0 && slices.Contains(m.drops[holyBookID], int32(holyGolemID))
}

// A single optional pull, after quests, supplies and affordable lessons.
// Only an indexed ordinary drop qualifies. No spawn or loot is created.
func (t *huntingParty) qaHolyTrip(now time.Time) *courseTrip {
	if len(t.members) != 1 || t.campus == nil {
		return nil
	}
	s, m := t.members[0], t.campus
	if !s.qaPilot || s.game.server.ID != 1 || !s.qaNeedsHolyBook() || now.Before(s.qaTravel.holyRetry) || s.qaHunting(now) ||
		!s.partyIdle() || s.auto != nil || s.closingOn != nil || s.qaSavingForTrial() || !t.safeDeparture() ||
		!m.holyRouteAvailable() ||
		!s.canReceivePile(&pile{item: holyBookID, count: 1}) {
		return nil
	}
	if s.qaHolyPile(now) != 0 {
		return nil
	}
	if q := s.careerStep(m); q.npc != 0 || q.use != 0 || len(q.mobs) > 0 {
		return nil
	}
	step := courseStep{mobs: []int32{holyGolemID}, holyBook: true}
	n := m.find(s, step, now)
	if n == nil || !s.qaCanApproachIvory(n.location(), now) {
		return nil
	}
	if to := n.location(); qaIvoryFloor(to) && !qaIvoryFloor(position(s.selected)) {
		if _, _, ok := m.qaIvoryLeg(s, to, now); !ok || !m.qaOrenLessons(s, to) {
			return nil
		}
	}
	return &courseTrip{actor: s, step: step, target: n, until: now.Add(4 * time.Minute)}
}

func (s *play) qaHolyCandidate(n *npc, now time.Time) bool {
	if !huntSpawn(n) || n.data.ID != holyGolemID || n.data.Level != 42 {
		return false
	}
	at := n.location()
	if skip, retry := s.qaTravel.fieldFailure(at, now); skip || retry {
		return false
	}
	surface, ok := s.game.geo.entrySurface(at)
	return ok && absDelta(surface.z, at.z) <= 64
}

// Yield to normal loot delivery, recovery and trainer selection at the
// current location. A failed approach must not monopolize every pulse.
func (t *huntingParty) qaFinishHolyTrip(now time.Time, failed bool) {
	if failed {
		t.trip.actor.qaTravel.holyRetry = now.Add(qaInterval)
	}
	t.trip = nil
	t.nextCourse = now.Add(2 * time.Second)
	t.fieldLevel = 0
}

// Failed automatic deliveries can reappear as ordinary owned drops.
// A recovered token may lack a source NPC. The pickup handler rechecks
// the current ground object and performs the only inventory write.
func (s *play) qaHolyPile(now time.Time) int32 {
	if !s.qaPilot || !s.game.autoLoot || len(s.seen) == 0 || !s.qaNeedsHolyBook() {
		return 0
	}
	return s.qaOwnedPile(now, holyBookID)
}

func (s *play) qaOwnedPile(now time.Time, item int32) int32 {
	if item == 0 || s.game.geo == nil {
		return 0
	}
	from := position(s.selected)
	best, distance := int32(0), 801.
	for id, d := range s.seen {
		if d == nil || d.item != item || item == 883 && d != s.qaCrystal.drop || d.raidDrop || d.owner != s.actor.id || now.Sub(d.at) < 500*time.Millisecond || now.Sub(d.at) >= d.duration || !s.canReceivePile(d) {
			continue
		}
		dist := distance3(from, d.point)
		if dist > 800 || dist > distance || dist == distance && id >= best || !s.game.geo.canMoveToTarget(from, d.point, geoPolicy{}) {
			continue
		}
		best, distance = id, dist
	}
	return best
}

func (t *huntingParty) qaPickupSupply(now time.Time) (bool, error) {
	if len(t.members) != 1 || t.trip != nil && !t.trip.step.holyBook {
		return false, nil
	}
	s := t.members[0]
	if !s.qaPilot || !s.game.autoLoot || s.selected == nil || len(s.seen) == 0 {
		return false, nil
	}
	item := int32(holyBookID)
	if s.selected.ClassID != 5 {
		if t.trip != nil {
			return false, nil
		}
		item = s.qaShotScroll()
		if s.qaCrystal.cGrade && s.qaCrystal.drop != nil && s.qaCSpare() {
			item = 883
		}
		if item == 0 {
			return false, nil
		}
	}
	if s.picking != 0 {
		return s.seen[s.picking] != nil && s.seen[s.picking].item == item, nil
	}
	if now.Before(s.qaTravel.supplyPickup) || s.auto != nil || s.closingOn != nil || !s.partyReady(now) || len(s.move.path)+len(s.move.remaining) > 0 {
		return false, nil
	}
	if item == holyBookID && !s.qaNeedsHolyBook() {
		return false, nil
	}
	id := s.qaOwnedPile(now, item)
	if id == 0 || s.controlled(now, false) || !t.safeDeparture() {
		return false, nil
	}
	s.qaTravel.supplyPickup = now.Add(3 * time.Second)
	err := s.processAt(s.ctx, packet{4}.ints(id, 0, 0, 0).bytes(0), now)
	return err != nil || s.picking != 0 || s.count(item) > 0 || s.seen[id] == nil, err
}
