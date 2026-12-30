package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQAMirabelBelowVillage(t *testing.T) {
	s := qaMidHunter(t, qaPaths[1])
	tpl := s.game.classes[19]
	tpl.class = 18
	s.game.classes[18] = tpl
	s.game.report.ElvenPaths = true
	s.selected.ClassID, s.selected.Xp = 18, 1900
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 46873, 51515, -3896
	from := position(s.selected)
	// Synthetic slope with the observed first bridge landing.
	first := point{47768, 52520, -3824}
	data := flatMap(-3864)
	z := int16(first.z)
	le.PutUint16(data[3*((first.x&32767)/128*256+(first.y&32767)/128)+1:], uint16(z))
	land, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	gludio, err := parseRegion(flatMap(-3112))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{21, 19}: land, {19, 21}: gludio}}
	mirabel := &npc{id: 71, data: &npcData{ID: 30146, Type: "Teleporter"}, point: point{46926, 51511, -2976}}
	sorius := &npc{id: 72, data: &npcData{ID: 30327}, point: point{-13440, 122643, -3103}}
	s.game.gates = map[int32][]destination{30146: {{X: -12694, Y: 122776, Z: -3114, Fee: 9200}}}
	m := &courseMap{racial: true, gates: []*npc{mirabel}, byID: map[int32][]*npc{30327: {sorius}}}
	p := huntingParty{members: []*play{s}, campus: m}
	now := time.Now()
	s.errand = &storage.BotErrand{Actor: 1, Vendor: 30150, Shop: 89}
	p.resumeErrand(now)
	if p.trip == nil || !p.trip.back || s.errand == nil {
		t.Fatal("interrupted purchase")
	}
	s.game.q = storage.New(&qaErrandDB{})
	if busy, err := p.coursePulse(now); busy || err != nil || s.errand != nil {
		t.Fatal("return", busy, err)
	}
	trip := p.chooseCourse(now.Add(10 * time.Second))
	if trip == nil || trip.target != sorius || len(trip.step.commands) != 3 || s.journal[406] != 0 {
		t.Fatal("406 priority", trip)
	}
	n, i := m.gate(s, sorius.point, now)
	if n != mirabel || i != 0 || s.qaGateApproach(from, n) != first || position(s.selected) != from {
		t.Fatal("bridge approach")
	}
	s.qaPilot = false
	if s.qaGateApproach(from, n) != n.point {
		t.Fatal("ordinary bot redirected")
	}
}

func TestQAOrcMerchantFloor(t *testing.T) {
	tile, err := parseRegion(flatMap(-232))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{18, 14}: tile}}
	shop := &npc{id: 71, data: &npcData{ID: 30561, Type: "Merchant", pages: map[int]string{0: `<a action="bypass npc_%objectId%_Sell">`}}, point: point{-43950, -115457, -194}}
	if !qaMerchantFloor(geo, shop.point) {
		t.Fatal("valid vendor")
	}
	roof, err := parseRegion(flatMap(352))
	if err != nil {
		t.Fatal(err)
	}
	geo.tiles[[2]int32{18, 14}] = roof
	s := qaMidHunter(t, qaPaths[3])
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = -44010, -116100, -232
	s.game.geo, s.game.npcs = geo, cells{cellID(shop.point): {shop}}
	for _, qa := range []bool{false, true} {
		m := courseMap{qaEquipment: qa}
		m.index(s.game)
		if len(m.byID[30561]) != 1 || (len(m.buyers) == 0) != qa {
			t.Fatal("vendor scope", qa)
		}
	}
	s.qaPilot = true
	now := time.Now()
	p := huntingParty{members: []*play{s}, campus: &courseMap{}, trip: &courseTrip{actor: s, step: courseStep{npc: 30569, lesson: skillLearn{ID: 29, Level: 1}}, until: now}}
	if busy, err := p.coursePulse(now); busy || err != nil || p.trip != nil || !s.qaHunting(now.Add(2*qaInterval)) {
		t.Fatal("lesson retry", err)
	}
}

func TestQAFirstGateFromVillage(t *testing.T) {
	// XML destinations for Roxxy, Mirabel and Jasmine. The objective
	// reported in the course journal is the final NPC, not the next click.
	gludin, err := parseRegion(flatMap(-3040))
	if err != nil {
		t.Fatal(err)
	}
	gludio, err := parseRegion(flatMap(-3112))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{17, 22}: gludin, {19, 21}: gludio}}
	for _, tc := range []struct {
		path     int
		from, to point
		gate     int32
	}{
		{0, point{-87816, 246940, -3704}, point{-82437, 150282, -3129}, 30006},
		{1, point{47043, 51562, -3880}, point{-13440, 122643, -3103}, 30146},
		{2, point{-5706, 14355, -1968}, point{-12791, 123259, -3102}, 30134},
		{4, point{-87010, 249474, -3856}, point{-83172, 155483, -3174}, 30006},
	} {
		s := qaMidHunter(t, qaPaths[tc.path])
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = tc.from.x, tc.from.y, tc.from.z
		s.game.geo = geo
		s.game.gates = map[int32][]destination{
			30006: {{X: -80749, Y: 149834, Z: -3043, Fee: 18000}},
			30146: {{X: -12694, Y: 122776, Z: -3114, Fee: 9200}},
			30134: {{X: -12694, Y: 122776, Z: -3114, Fee: 10000}},
		}
		s.game.npcs = cells{}
		for id, at := range map[int32]point{30006: {-84108, 244604, -3728}, 30146: {46926, 51511, -2976}, 30134: {9670, 15537, -4568}} {
			n := &npc{id: id, data: &npcData{ID: id, Type: "Teleporter", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_showTeleports">`}}, point: at}
			s.game.npcs[cellID(at)] = append(s.game.npcs[cellID(at)], n)
		}
		var m courseMap
		m.index(s.game)
		n, i := m.gate(s, tc.to, time.Now())
		if n == nil || n.data.ID != tc.gate || i != 0 || position(s.selected) != tc.from || s.count(57) != 0 {
			t.Fatal(tc, n, i)
		}
	}
}

func TestQAGateBehindObstacle(t *testing.T) {
	// A ridge between the actor and a nearby gate hides the gate but
	// leaves the south edge of its interaction area reachable.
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
	s := qaMidHunter(t, qaPaths[4])
	s.game.geo = geo
	n := &npc{id: 71, data: &npcData{ID: 30006}, point: to}
	if geo.canSeeTarget(from, to) {
		t.Fatal("missing ridge")
	}
	at, ok := s.qaGateWaypoint(from, n)
	if !ok || at == to || distance3(at, to) > 220 || !geo.canMoveToTarget(from, at, geoPolicy{}) || !geo.canSeeTarget(at, to) {
		t.Fatal("blocked gate", at)
	}
	if _, ok = s.qaGateWaypoint(at, n); ok {
		t.Fatal("failed to stop in sight")
	}
	// Keep the quoted gate while waiting for the next legal click.
	now := time.Now()
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	s.game.gates = map[int32][]destination{30006: {{X: -80749, Y: 149834, Z: -3043, Fee: 18000}}}
	s.huntWalk = huntWalk{from: from, goal: at, retry: now.Add(time.Second)}
	leg := townLeg{gate: n, landing: point{-80749, 149834, -3043}}
	if err := leg.travel(s, to, now); err != nil || leg.gate != n || position(s.selected) != from {
		t.Fatal("discarded shop gate", err)
	}
	s.qaPilot = false
	if at, ok = s.qaGateWaypoint(from, n); ok || at != to {
		t.Fatal("ordinary bot redirected")
	}
}

func TestQAPapumaReadmission(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "0")
	s := qaMidHunter(t, qaPaths[3])
	from := point{-43118, -115499, -224}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	s.selected.Xp = 4000
	n := &npc{id: 71, data: &npcData{ID: 30561, Type: "Merchant", pages: map[int]string{0: `<a action="bypass npc_%objectId%_Sell">`}}, point: point{-43950, -115457, -194}}
	// Model the single roof layer above the XML shop, with nearby ground
	// at the actor's height. A raised perimeter blocks sight from below.
	data := flatMap(-224)
	for x := int32(-1); x <= 1; x++ {
		for y := int32(-1); y <= 1; y++ {
			z := int16(496)
			if x == 0 && y == 0 {
				z = 352
			}
			i := 3 * ((((n.x&32767)>>7)+x)*256 + ((n.y & 32767) >> 7) + y)
			le.PutUint16(data[i+1:], uint16(z))
		}
	}
	tile, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{18, 14}: tile}}
	s.game.npcs = cells{cellID(n.point): {n}}
	m := courseMap{qaEquipment: true}
	m.index(s.game)
	if len(m.byID[30561]) != 1 || len(m.buyers) != 0 {
		t.Fatal("vendor selection")
	}
	if at, ok := s.game.geo.qaTalkPoint(from, n.point); ok {
		t.Fatal("roof approach", at)
	}
	m.drops[6801] = []int32{20322}
	better := discardHelmet()
	better.grade, better.stats = "C", map[string]int32{"pDef": 30}
	s.bags[1] = append(s.bags[1],
		held{storage.InterludeItem{CharacterID: 1, ObjectID: 22, ItemID: 6801, Quantity: 1, EquippedSlot: -1}, discardHelmet()},
		held{storage.InterludeItem{CharacterID: 1, ObjectID: 23, ItemID: 6103, Quantity: 1, EquippedSlot: 6}, better})
	if len(s.lootPlan(&m).Sell) == 0 {
		t.Fatal("missing sale fixture")
	}
	s.errand = &storage.BotErrand{Actor: 1, Vendor: 30561, FieldX: from.x, FieldY: from.y, FieldZ: from.z}
	for _, qa := range []bool{true, false} {
		s.qaPilot = qa
		p := huntingParty{members: []*play{s}, campus: &m}
		p.resumeErrand(time.Now())
		if p.trip == nil || p.trip.back != qa || (p.trip.target == n) == qa || s.errand == nil {
			t.Fatal("sale replay", qa, p.trip)
		}
	}
}
