package interlude

import (
	"testing"
	"time"
)

func TestQACourseTomaRotation(t *testing.T) {
	t.Run("QA221", func(t *testing.T) { checkTomaCourse(t, true, 221) })
	t.Run("starter221", func(t *testing.T) { checkTomaCourse(t, false, 221) })
	t.Run("starter231", func(t *testing.T) { checkTomaCourse(t, false, 231) })
}

func checkTomaCourse(t *testing.T, pilot bool, quest int) {
	s := qaMidHunter(t, qaPaths[4])
	if !pilot {
		s.qaPilot = false
		s.user, s.selected.OwnerName, s.actor.owner = "w1_starter_24", "w1_starter_24", "w1_starter_24"
	}
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo, s.health = geo, 100
	s.visible = make(map[int32]*npc)
	s.game.dwarves = &dwarfPack{}
	s.game.report.Warsmith = true
	s.game.tomaData = &npcData{ID: 30556, Type: "Folk"}
	s.selected.Xp = 3700
	s.journal[quest] = 1
	items := []int32{warsmithPath.proofs[0], 3246, 3258, 3259, 3260, 3261}
	if quest == 231 {
		s.selected.Xp = 3900
		items = []int32{warsmithPath.proofs[0], warsmithPath.proofs[1], 2864, 2871}
	}
	xp := s.selected.Xp
	for _, id := range items {
		var item held
		item.ItemID, item.Quantity, item.EquippedSlot = id, 1, -1
		s.bags[1] = append(s.bags[1], item)
	}
	m := &courseMap{racial: true, populationSecond: true}
	m.index(s.game)
	p := huntingParty{members: []*play{s}, campus: m}
	now := time.Now()
	old := s.game.currentToma(now.Add(-30*time.Minute + time.Second))
	if step := s.careerStep(m); step.trial != quest || step.npc != 30556 || len(m.byID[30556]) != 0 {
		t.Fatal("expected dynamic quest objective", step)
	}
	if !s.partyIdle() || s.qaNeedsTrialWeapon() {
		t.Fatal("bot is not ready to travel")
	}
	p.trip = p.chooseCourse(now)
	if p.trip == nil || p.trip.target != old || p.trip.step.trial != quest {
		t.Fatal("missing temporary Toma in course", p.trip)
	}
	until := p.trip.until
	from := position(s.selected)
	p.trip.stalled = now.Add(10 * time.Second)
	p.trip.last = from
	stale := p.trip.stalled
	s.visible[old.id] = old
	now = now.Add(time.Second)
	next := s.game.currentToma(now)
	if busy, err := p.coursePulse(now); err != nil || !busy || p.trip == nil || p.trip.target != next || next == old || p.trip.until != until || p.trip.stalled != stale {
		t.Fatal("rotation must replace only the destination", busy, err, p.trip)
	}
	if s.journal[quest] != 1 || s.count(3256) != 0 || position(s.selected) != from || s.qaTravel.hasClick || s.selected.Xp != xp {
		t.Fatal("premature click or quest progress")
	}
	if again := p.chooseCourse(now); again == nil || again.target != next {
		t.Fatal("retry after rotation")
	}
	s.worldBot = false
	if m.find(s, p.trip.step, now) != nil {
		t.Fatal("player selected for autonomous route")
	}
	s.worldBot, s.game.server.ID = true, 2
	if m.find(s, p.trip.step, now) != nil {
		t.Fatal("route escaped world one")
	}
}
