package interlude

import (
	"testing"
	"time"
)

func ordinaryOrcCareer(t *testing.T, geo *region, from point) *play {
	t.Helper()
	s := qaMidHunter(t, qaPaths[3])
	s.qaPilot = false
	s.user, s.selected.OwnerName, s.actor.owner = "w1_starter_23", "w1_starter_23", "w1_starter_23"
	tpl := s.game.classes[45]
	tpl.class = 44
	s.game.classes[44] = tpl
	s.game.report.OrcPaths = true
	s.selected.ClassID, s.selected.Xp = 44, 1900
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	s.health = 100
	s.game.geo = geo
	return s
}

func TestOrdinaryProfessionCourseRouting(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	from := point{spawnX, spawnY, spawnZ}
	s := ordinaryOrcCareer(t, geo, from)
	n := &npc{id: 71, data: &npcData{ID: 30570, Type: "Trainer"}, point: point{from.x + 500, from.y, from.z}}
	m := &courseMap{racial: true, byID: map[int32][]*npc{30570: {n}}}
	p := huntingParty{members: []*play{s}, campus: m}
	now := time.Now()
	trip := p.chooseCourse(now)
	if trip == nil || !trip.profession || trip.target != n || trip.step.npc != 30570 || len(trip.step.commands) != 2 || s.journal[414] != 0 || s.qaPilot {
		t.Fatal("ordinary orc did not choose real quest travel", trip)
	}
	// The planning pass never performs a quest or changes the character.
	if position(s.selected) != from || s.selected.Xp != 1900 || s.selected.ClassID != 44 {
		t.Fatal("planning mutated the actor")
	}
	s.selected.Xp = 1800
	if s.ordinaryFirstCourse(m) {
		t.Fatal("early profession travel")
	}
	s.selected.Xp = 1900
	s.game.server.ID = 2
	if s.ordinaryFirstCourse(m) {
		t.Fatal("other world affected")
	}
	s.game.server.ID = 1
	s.worldBot = false
	if s.ordinaryFirstCourse(m) {
		t.Fatal("player affected")
	}
}

func TestOrdinaryProfessionNPCApproach(t *testing.T) {
	// Same geometry as the gate ridge regression, but an ordinary bot
	// trying to take an Orc Raider quest via the regular course walker.
	from := point{regionX + 64, regionY + 64, -3728}
	to := point{from.x + 192, from.y, from.z}
	data := flatMap(-3728)
	i := 3 * 256
	buf := append(data[:i:i], 1)
	for j := range 64 {
		z := int16(-3728)
		if j/8 == 1 && j%8 == 4 {
			z += 160
		}
		buf = cell(buf, z, 15)
	}
	geo, err := parseRegion(append(buf, data[i+3:]...))
	if err != nil {
		t.Fatal(err)
	}
	s := ordinaryOrcCareer(t, geo, from)
	n := &npc{id: 71, data: &npcData{ID: 30570, Type: "Trainer"}, point: to}
	m := &courseMap{racial: true, byID: map[int32][]*npc{30570: {n}}}
	p := huntingParty{members: []*play{s}, campus: m}
	now := time.Now()
	p.trip = p.chooseCourse(now)
	if p.trip == nil || !p.trip.profession || geo.canSeeTarget(from, to) {
		t.Fatal("bad fixture", p.trip)
	}
	if at, ok := s.courseGateWaypoint(from, n, true); !ok || at == to || distance3(at, to) > 220 || !geo.canMoveToTarget(from, at, geoPolicy{}) || !geo.canSeeTarget(at, to) {
		t.Fatal("no legal gate approach", at)
	}
	if at, ok := s.courseGateWaypoint(from, n, false); ok || at != to {
		t.Fatal("unrelated field travel changed", at)
	}
	if busy, err := p.qaTripWalk(to, now); err != nil || !busy || !s.qaTravel.hasClick {
		t.Fatal("did not issue course movement", busy, err)
	}
	at := s.qaTravel.lastClick
	if at == to || distance3(at, to) > 220 || !geo.canMoveToTarget(from, at, geoPolicy{}) || !geo.canSeeTarget(at, to) || s.journal[414] != 0 || s.qaPilot || position(s.selected) != from {
		t.Fatal("illegal approach or premature quest credit", at)
	}
}

func TestOrdinaryProfessionGateFallback(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 5, spawnY, spawnZ}
	s := ordinaryOrcCareer(t, geo, from)
	dest := point{from.x + 6000, from.y, from.z}
	gate := &npc{id: 71, data: &npcData{ID: 30001, Type: "Teleporter"}, point: point{regionX - 5, from.y, from.z}}
	s.visible = map[int32]*npc{gate.id: gate}
	m := &courseMap{gates: []*npc{gate}}
	s.game.gates = map[int32][]destination{30001: {{X: dest.x, Y: dest.y, Z: dest.z}}}
	trip := &courseTrip{actor: s, profession: true}
	now := time.Now()
	if n, _ := m.courseGate(s, dest, now, true); n != gate {
		t.Fatal("expected advertised gate", n)
	}
	// The gate lies on an unloaded tile. No travel or payment occurs.
	if err := trip.walk(m, dest, now); err != nil || position(s.selected) != from || s.count(57) != 0 {
		t.Fatal("unexpected teleport", err)
	}
	if n, _ := m.courseGate(s, dest, now, true); n != nil {
		t.Fatal("reselected rejected gate", n)
	}
	if n, _ := m.gate(s, dest, now); n != gate {
		t.Fatal("unrelated field selection affected", n)
	}
	if n, _ := m.courseGate(s, dest, now.Add(time.Minute), true); n != gate {
		t.Fatal("gate not eligible for retry", n)
	}
}

func TestOrdinaryOrcRouteScopeAndDeadline(t *testing.T) {
	tile, err := parseRegion(flatMap(-200))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{18, 14}: tile}}
	from := orcRaiderApproach[len(orcRaiderApproach)-2]
	s := ordinaryOrcCareer(t, geo, from)
	n := &npc{id: 71, data: &npcData{ID: 30570, Type: "Trainer"}, point: orcRaiderMentorLocation}
	now := time.Now()
	trip := &courseTrip{actor: s, target: n, profession: true, until: now.Add(8 * time.Minute),
		orcRouteNext: len(orcRaiderApproach) - 2}
	final := orcRaiderApproach[len(orcRaiderApproach)-1]
	if at, ok := trip.orcProfessionWaypoint(n.point, now); !ok || at != final ||
		!trip.orcRouteJoined || !trip.until.Equal(now.Add(12*time.Minute)) {
		t.Fatal("road did not join", at, trip)
	}
	until := trip.until
	if at, ok := trip.orcProfessionWaypoint(n.point, now.Add(time.Minute)); !ok || at != final || trip.until != until {
		t.Fatal("route extended repeatedly", at, trip)
	}
	trip.back = true
	if _, ok := trip.orcProfessionWaypoint(n.point, now); ok {
		t.Fatal("returning trip redirected")
	}
	trip.back = false
	trip.profession = false
	if _, ok := trip.orcProfessionWaypoint(n.point, now); ok {
		t.Fatal("unrelated trip redirected")
	}
	trip.profession = true
	n.point.x++
	if _, ok := trip.orcProfessionWaypoint(n.point, now); ok {
		t.Fatal("different datapack NPC redirected")
	}
	if position(s.selected) != from || s.selected.Xp != 1900 || s.journal[414] != 0 || s.qaPilot {
		t.Fatal("route mutated character or quest")
	}
}
