package interlude

import (
	"testing"
	"time"
)

func TestOrdinaryCourseRestart(t *testing.T) {
	for _, mode := range []string{"approach", "expired", "missing", "refused", "different world", "unowned", "regular course", "return"} {
		t.Run(mode, func(t *testing.T) { checkCourseRestart(t, mode) })
	}
}

func TestOrdinaryCourseAwaitingRaise(t *testing.T) {
	checkCourseRestart(t, "raising")
}

func checkCourseRestart(t *testing.T, mode string) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	town := point{spawnX, spawnY, spawnZ}
	g := &Game{}
	g.server.ID = 1
	g.geo = geo
	g.restart = restartMap{towns: map[string][]point{"talking_island_town": {town}}}
	c := fixtureRoster()[0]
	c.mods = &statMods{}
	c.hp = 100
	g.classes, g.mods = roster{0: c}, c.mods
	user := "w1_starter_4"
	from := point{town.x + 400, town.y, town.z}
	s := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: user, worldBot: true, inside: true,
		selected: &character{OwnerName: user, ObjectID: 1, PosX: from.x, PosY: from.y, PosZ: from.z}, visible: make(map[int32]*npc), cell: cellID(from)}
	s.enter()
	defer s.leave()
	target := &npc{id: 71, data: &npcData{ID: 30332, Type: "Folk"}, point: point{from.x + 1600, from.y, from.z}}
	now := time.Now()
	m := &courseMap{racial: true, byID: map[int32][]*npc{30332: {target}}}
	step := dialog(30332, "Script")
	trip := &courseTrip{actor: s, step: step, profession: true, target: m.find(s, step, now), until: now.Add(8 * time.Minute)}
	p := &huntingParty{members: []*play{s}, campus: m, trip: trip, home: from, nextCourse: now.Add(10 * time.Second)}
	if mode == "raising" {
		helper := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: "w1_starter_5", worldBot: true, inside: true,
			selected: &character{OwnerName: "w1_starter_5", Name: "Medic", ObjectID: 2, PosX: from.x, PosY: from.y, PosZ: from.z}, visible: make(map[int32]*npc), cell: cellID(from)}
		helper.enter()
		defer helper.leave()
		p.members = append(p.members, helper)
		if !p.assemble(now) {
			t.Fatal("missing party")
		}
	}
	if busy, err := p.coursePulse(now); err != nil || !busy || len(s.move.path) == 0 || !s.qaTravel.hasClick {
		t.Fatal("no approach", busy, err)
	}
	now = now.Add(time.Second)
	s.advance(now)
	if position(s.selected) == from || len(s.move.path) == 0 {
		t.Fatal("not walking")
	}
	s.monsterDamage(s.health, now, func(int32) int32 { return 0 })
	if s.health > 0 || len(s.move.path) != 0 {
		t.Fatal("expected death on route")
	}
	firstPlan := p.nextCourse
	switch mode {
	case "raising":
		// Model only an already pending impact. No skill is taught or resolved.
		helper := p.members[1]
		helper.target = s.actor.id
		helper.pending = []impact{{at: now.Add(time.Second), heal: &skillDefinition{ID: 1016}, support: func(time.Time) error { return errRefused }}}
	case "expired":
		now = trip.until
	case "missing":
		delete(m.byID, 30332)
	case "refused":
		g.restart = restartMap{}
	case "different world":
		g.server.ID = 2
	case "unowned":
		s.selected.OwnerName = "other"
	case "regular course":
		trip.profession = false
	case "return":
		trip.back = true
	}
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	if mode == "raising" {
		if s.health > 0 || !p.members[1].raising() || p.trip != trip || p.trip.target != target || p.nextCourse != firstPlan || !s.qaTravel.hasClick || s.huntWalk.retry.IsZero() {
			t.Fatal("lost route while waiting for resurrection")
		}
		return
	}
	if mode == "refused" {
		if s.health > 0 || p.trip != trip || !s.qaTravel.hasClick {
			t.Fatal("cancelled before restart")
		}
		return
	}
	if s.health <= 0 || distance3(position(s.selected), town) > 80 {
		t.Fatal("no town restart")
	}
	if mode != "approach" && mode != "expired" && mode != "missing" {
		if p.trip != trip || !s.qaTravel.hasClick {
			t.Fatal("unrelated route cancelled")
		}
		return
	}
	if p.trip != nil || s.qaTravel.hasClick || !s.huntWalk.retry.IsZero() || p.nextCourse != firstPlan || p.home != from {
		t.Fatalf("stale route after restart: trip=%t click=%t retry=%v", p.trip != nil, s.qaTravel.hasClick, s.huntWalk.retry)
	}
	if now.Before(firstPlan) {
		if busy, err := p.coursePulse(now); err != nil || busy || p.nextCourse != firstPlan || len(s.move.path) != 0 {
			t.Fatal("early departure", busy, err)
		}
		now = firstPlan
	}
	if busy, err := p.coursePulse(now); err != nil || busy || p.trip != nil || len(s.move.path) != 0 || !p.nextCourse.After(now) || s.selected.Xp != 0 || len(s.bag()) != 0 || s.journal[402] != 0 {
		t.Fatal("stale destination after planning", busy, err)
	}
}
