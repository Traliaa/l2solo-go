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

func checkTomaCourse(t *testing.T, pilot bool, quest int32) {
	user := "w1_starter_24"
	if pilot {
		user = qaPaths[4].login
	}
	g := &Game{}
	g.server.ID = 1
	g.dwarves = &dwarfPack{}
	g.tomaData = &npcData{ID: 30556, Type: "Folk"}
	s := &play{game: g, worldBot: true, qaPilot: pilot, user: user, inside: true,
		selected: &character{ObjectID: 1, OwnerName: user}, visible: make(map[int32]*npc)}
	s.actor, s.health = &participant{id: 1, owner: user}, 1
	m := &courseMap{}
	m.index(g)
	// Navigation consumes an already chosen objective. Do not construct
	// character progression or execute a quest command to reach this step.
	step := dwarfVisit(quest, 30556, "")
	now := time.Now()
	old := g.currentToma(now.Add(-30*time.Minute + time.Second))
	target := m.find(s, step, now)
	if target != old || len(m.byID[30556]) != 0 {
		t.Fatal("missing temporary Toma in course", target)
	}
	until, stale := now.Add(8*time.Minute), now.Add(10*time.Second)
	from := position(s.selected)
	p := huntingParty{members: []*play{s}, campus: m, trip: &courseTrip{actor: s, step: step, target: target, until: until, last: from, stalled: stale}}
	s.visible[old.id] = old
	now = now.Add(time.Second)
	next := g.currentToma(now)
	if busy, err := p.coursePulse(now); err != nil || !busy || p.trip == nil || p.trip.target != next || next == old || p.trip.until != until || p.trip.stalled != stale {
		t.Fatal("rotation must replace only the destination", busy, err, p.trip)
	}
	if s.journal[quest] != 0 || len(s.bag()) != 0 || position(s.selected) != from || s.qaTravel.hasClick || s.selected.Xp != 0 {
		t.Fatal("premature click or quest progress")
	}
	if again := m.find(s, step, now); again != next {
		t.Fatal("retry after rotation")
	}
	s.worldBot = false
	if m.find(s, step, now) != nil {
		t.Fatal("player selected for autonomous route")
	}
	s.worldBot, g.server.ID = true, 2
	if m.find(s, step, now) != nil {
		t.Fatal("route escaped world one")
	}
}
