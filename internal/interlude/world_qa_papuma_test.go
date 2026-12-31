package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Model the relevant cells of 18_14, block (168,121). The lower shop
// floor ends west of the XML spawn. The higher layer is the roof.
func qaPapumaTile(t *testing.T) *region {
	t.Helper()
	data := flatMap(-216)
	// Adjacent roof cells prevent a synthetic opening around the block.
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			le.PutUint16(data[3*((168+dx)*256+121+dy)+1:], 496)
		}
	}
	i := 3 * (168*256 + 121)
	buf := append(data[:i:i], 2)
	for j := range 64 {
		x, y := j/8, j%8
		roof := byte(15)
		if x == 5 && y == 7 {
			roof = 10
		}
		if x > 2 {
			buf = cell(append(buf, 1), 352, roof)
			continue
		}
		mask := byte(15)
		if x == 2 {
			mask = 14
		}
		if x == 2 && y == 6 {
			mask = 10
		}
		buf = cell(cell(append(buf, 2), 352, roof), -216, mask)
	}
	r, err := parseRegion(append(buf, data[i+3:]...))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestQAPapumaLowerFloor(t *testing.T) {
	s := stockHunter(t, 0, 0)
	t.Cleanup(s.leave)
	from := point{-44008, -115496, -216}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	n := &npc{id: 71, data: &npcData{ID: 30561, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 3056100">`}}, point: point{-43950, -115457, -194}}
	s.visible = map[int32]*npc{71: n}
	s.game.shops = map[int32]storeList{3056100: {NPCs: []int32{30561}, Items: []product{{ID: 1060}}}}
	geo := &region{tiles: map[[2]int32]*region{{18, 14}: qaPapumaTile(t)}}
	s.game.geo = geo
	floor, ok := geo.entrySurface(from)
	if !ok || floor.z != -216 || floor.mask != 15 || distance3(from, n.point) > 74 || !geo.canMoveToTarget(point{-44024, -115496, -216}, from, geoPolicy{}) {
		t.Fatal("lower floor", floor)
	}
	if geo.canMoveToTarget(from, n.point, geoPolicy{}) || geo.canSeeTarget(from, n.point) {
		t.Fatal("wall missing")
	}
	now := time.Now()
	s.qaPilot = true
	if err := s.visitCourse(n, dialog(30561, "npc_71_Buy 3056100"), now); err != nil || s.target != 0 || s.merchant != 0 {
		t.Fatal("QA traded through wall", err)
	}
	// Player command handlers check proximity. Exercise the real menu and
	// an unfunded order, which must stop before any database operation.
	s.qaPilot, s.worldBot = false, false
	click := packet{4}.ints(n.id, 0, 0, 0).bytes(0)
	for _, cmd := range []packet{click, click, packet{0x21}.text("npc_71_Buy 3056100")} {
		if err := s.processAt(s.ctx, cmd, now); err != nil {
			t.Fatal(err)
		}
	}
	if s.serviceNPC() != n || s.merchant != n.id || s.shop != 3056100 || s.selling || len(s.offers(n)) != 1 {
		t.Fatal("player menu unavailable")
	}
	if err := s.processAt(s.ctx, packet{0x1f}.ints(3056100, 1, 1060, 1), now); err != nil || s.count(1060) != 0 || s.count(57) != 0 {
		t.Fatal("unfunded order", err)
	}
}

func TestQAOrcAlternativeShop(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_SHOTS", "0")
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	s := stockHunter(t, 1000, 0)
	t.Cleanup(s.leave)
	s.qaPilot = true
	s.game.classes[44] = s.game.classes[0]
	s.selected.ClassID = 44
	s.game.defs[1835] = itemDef{handler: "SoulShots", shotSkill: 1, stackable: true, price: 8, grade: "NONE"}
	s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 3, ItemID: 11, Quantity: 1, EquippedSlot: 7}, itemDef{slot: 7, grade: "NONE", ss: 1}})
	shop := &npc{id: 72, data: &npcData{ID: 31952, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 3195201">`}}, point: point{85753, -141360, -1528}}
	s.game.shops = map[int32]storeList{3195201: {NPCs: []int32{31952}, Items: []product{{ID: 1060}, {ID: 1835}}}}
	papuma := &npc{id: 71, data: &npcData{ID: 30561, Type: "Merchant", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 3056100">`}}, point: point{-43950, -115457, -194}}
	s.game.shops[3056100] = storeList{NPCs: []int32{30561}, Items: []product{{ID: 1060}, {ID: 1835}}}
	gate := func(id int32, at point) *npc {
		return &npc{id: id, data: &npcData{ID: id, Type: "Teleporter", pages: map[int]string{0: `<a action="bypass npc_%objectId%_showTeleports">`}}, point: at}
	}
	tamil := gate(30576, point{-45264, -112512, -240})
	bilia := gate(31964, point{87048, -143448, -1293})
	s.game.gates = map[int32][]destination{
		30576: {{X: 87478, Y: -142297, Z: -1352, Fee: 13000}},
		31964: {{X: -45158, Y: -112583, Z: -236, Fee: 13000}},
	}
	s.game.npcs = cells{}
	for _, n := range []*npc{shop, papuma, tamil, bilia} {
		k := cellID(n.point)
		s.game.npcs[k] = append(s.game.npcs[k], n)
	}
	data := flatMap(-1528)
	landing := point{87478, -142297, -1329}
	i := 3 * ((landing.x&32767)/128*256 + (landing.y&32767)/128)
	le.PutUint16(data[i+1:], uint16(landing.z))
	tile, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{22, 13}: tile, {18, 14}: qaPapumaTile(t)}}
	m := courseMap{qaEquipment: true}
	m.index(s.game)
	now := time.Now()
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = -42867, -115325, -224
	from := position(s.selected)
	if len(m.byID[30561]) != 1 || len(m.stores) != 1 || m.stores[0].vendor != shop {
		t.Fatal("blocked seller or missing fallback", m.stores)
	}
	p := huntingParty{members: []*play{s}, campus: &m}
	p.trip = p.chooseCourse(now)
	if p.trip == nil || p.trip.target != shop || p.trip.step.list != 3195201 {
		t.Fatal("no alternative", p.trip)
	}
	step := p.trip.step
	r := step.restock
	if r == nil || !r.qaRemote || r.out.gate != tamil || r.back.gate != bilia || r.cart[1].id != 1835 || r.cart[1].count < 1 || !s.qaQuoteValid(&m, step, now) {
		t.Fatal("missing route", r)
	}
	if r.cart[0].price*r.cart[0].count+r.cart[1].price*r.cart[1].count+r.out.fare+r.back.fare > 100 {
		t.Fatal("over budget")
	}
	t.Run("pouch reserve", func(t *testing.T) {
		t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
		money := s.findItem(57)
		defer func() { money.Quantity = 1000 }()
		if s.qaOrcStock(&m, now).restock != nil || s.qaQuoteValid(&m, step, now) {
			t.Fatal("empty trip against shot reserve")
		}
		money.Quantity = 3018
		paid := s.qaOrcStock(&m, now)
		if paid.restock == nil || paid.restock.budget != 18 || paid.restock.cart[1].count != 1 || !s.qaQuoteValid(&m, paid, now) {
			t.Fatal("affordable charge")
		}
		money.Quantity--
		if s.qaQuoteValid(&m, paid, now) || s.qaOrcStock(&m, now).restock != nil {
			t.Fatal("one adena short")
		}
	})
	// Only the first walk may start. Never fake arrival or grant goods.
	s.visible = map[int32]*npc{papuma.id: papuma}
	if busy, err := p.qaTripWalk(shop.point, now); err != nil || !busy || s.qaTravel.goal != tamil.point || !s.qaTravel.hasClick || s.qaTravel.lastGoal != tamil.point || len(s.move.path) == 0 || position(s.selected) != from || s.merchant != 0 || s.count(1835) != 0 || s.count(57) != 1000 {
		t.Fatal("remote purchase", err)
	}
	s.bag()[0].Quantity = 79
	if s.qaQuoteValid(&m, step, now) || s.qaOrcStock(&m, now).restock != nil {
		t.Fatal("insufficient funds")
	}
	s.bag()[0].Quantity = 1000
	back := s.game.gates[31964]
	delete(s.game.gates, 31964)
	if s.qaOrcStock(&m, now).restock != nil {
		t.Fatal("no return flight")
	}
	s.game.gates[31964] = back
	s.qaTravel.rejectGate(tamil, from, shop.point, now)
	if s.qaOrcStock(&m, now).restock != nil {
		t.Fatal("gate retry")
	}
	s.qaShop.remoteUntil = now.Add(qaLimit * qaInterval)
	s.selected.Xp++
	if s.qaOrcStock(&m, now.Add(qaInterval)).restock != nil {
		t.Fatal("remote repeated after XP")
	}
	s.qaShop.remoteUntil = time.Time{}
	s.qaPilot = false
	if s.qaSupplies(&m, now.Add(time.Minute)).restock != nil {
		t.Fatal("ordinary bot selected remote store")
	}
}

func TestQAPeleReturn(t *testing.T) {
	tile, err := parseRegion(flatMap(-1528))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{22, 13}: tile, {18, 14}: qaPapumaTile(t)}}

	for _, tc := range []struct {
		name    string
		from    point
		heading bool
		xp      int64
	}{
		{"terrain", point{85753, -141360, -1528}, true, 900},
		{"counter", point{85753, -141360, -1528}, true, 900},
		{"outbound_disconnect", point{85753, -141360, -1528}, false, 900},
		{"no_quote", point{85753, -141360, -1528}, true, 4100},
		{"missing_menu", point{87000, -143448, -1528}, true, 900},
		{"landed", point{-45145, -112580, -211}, true, 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gate := &npc{id: 71, data: &npcData{ID: 31964, Type: "Teleporter"}, point: point{87048, -143448, -1528}}
			s := qaMidHunter(t, qaPaths[3])
			s.game.geo = geo
			if tc.name == "terrain" {
				dir := os.Getenv("L2SOLO_QA_GEODATA")
				if dir == "" {
					t.Skip("requires CT0 .l2j directory")
				}
				data, err := os.ReadFile(filepath.Join(dir, "22_13.l2j"))
				if err != nil {
					t.Fatal(err)
				}
				land, err := parseRegion(data)
				if err != nil {
					t.Fatal(err)
				}
				s.game.geo = &region{tiles: map[[2]int32]*region{{22, 13}: land, {18, 14}: qaPapumaTile(t)}}
				gate = &npc{id: 71, data: &npcData{ID: 31964, Type: "Teleporter"}, point: point{87048, -143448, -1293}}
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = tc.from.x, tc.from.y, tc.from.z
			s.selected.Xp = tc.xp
			s.game.gates = map[int32][]destination{31964: {{X: -45158, Y: -112583, Z: -236, Fee: 13000}}}
			s.visible = map[int32]*npc{gate.id: gate}
			db := &qaErrandDB{}
			s.game.q = storage.New(db)
			s.errand = &storage.BotErrand{Actor: 1, Vendor: 31952, Shop: 3195201, FieldX: -42867, FieldY: -115325, FieldZ: -224, HeadingBack: tc.heading}
			p := huntingParty{members: []*play{s}, campus: &courseMap{errands: true, gates: []*npc{gate}}}
			now := s.writes.at
			p.resumeErrand(now)
			trip := p.trip
			if trip == nil || !trip.back || trip.target != nil || !trip.step.restock.qaRemote || len(trip.step.commands) != 0 {
				t.Fatal("purchase replay", trip)
			}
			busy, err := p.coursePulse(now)
			if err != nil || position(s.selected) != tc.from || s.merchant != 0 || s.count(1835) != 0 {
				t.Fatal("unexpected transaction", err)
			}
			if tc.name == "landed" {
				if busy || s.errand != nil || p.trip != nil || len(db.calls) != 1 || db.calls[0] != "FinishErrand" || p.home != tc.from {
					t.Fatal("return", db.calls)
				}
				return
			}
			if !busy || p.trip != trip || s.errand == nil || len(db.calls) != 0 {
				t.Fatal("finished in Schuttgart", db.calls)
			}
			switch tc.name {
			case "terrain":
				for clicks := 0; !trip.step.restock.qaReturnBlocked; clicks++ {
					if clicks >= 16 || len(s.move.path) == 0 {
						t.Fatal("stalled", position(s.selected))
					}
					for len(s.move.path) > 0 {
						now = s.move.start.Add(time.Second + time.Duration(len(s.move.path))*time.Second/time.Duration(s.speed()))
						s.advance(now)
						if len(s.move.remaining) > 0 && s.nextSegment(now) == nil {
							t.Fatal("blocked", position(s.selected))
						}
					}
					s.writes.at = now
					if busy, err := p.coursePulse(now); err != nil || !busy {
						t.Fatal("early finish", err)
					}
				}
				if s.qaTravel.reason != "return_declined" || distance3(position(s.selected), gate.point) > 220 || s.errand == nil || s.target != gate.id {
					t.Fatal("did not reach gate menu", s.qaTravel, position(s.selected))
				}
			case "counter", "outbound_disconnect":
				if len(s.move.path) == 0 || s.qaTravel.goal != gate.point || trip.step.restock.qaReturnBlocked {
					t.Fatal("no walk to Bilia")
				}
			case "missing_menu", "no_quote":
				if !trip.step.restock.qaReturnBlocked || s.qaTravel.failures != 1 || s.qaTravel.npc != 31964 {
					t.Fatal("missing refusal", s.qaTravel)
				}
				if busy, err := p.coursePulse(trip.until.Add(time.Minute)); err != nil || !busy || s.qaTravel.failures != 1 || len(db.calls) != 0 || s.errand == nil {
					t.Fatal("replayed failed trip", err)
				}
			}
		})
	}
}

// A disconnect just after Tamil's flight must not restart the order.
// Each fixture starts at an independently calculated Schuttgart landing.
func TestQABiliaLandingEdges(t *testing.T) {
	dir := os.Getenv("L2SOLO_QA_GEODATA")
	if dir == "" {
		t.Skip("requires CT0 .l2j directory")
	}
	geo := &region{tiles: map[[2]int32]*region{}}
	for key, name := range map[[2]int32]string{{22, 13}: "22_13.l2j", {18, 14}: "18_14.l2j"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		geo.tiles[key], err = parseRegion(data)
		if err != nil {
			t.Fatal(err)
		}
	}
	run := &supplyRun{qaRemote: true, field: point{-42867, -115325, -224}}
	for _, at := range qaLandingEdges(t, geo, qaOrcLanding) {
		if !run.qaHome(at) {
			t.Fatal("return not recognised", at)
		}
	}
	for _, at := range qaLandingEdges(t, geo, point{87478, -142297, -1352}) {
		if run.qaHome(at) {
			t.Fatal("premature return", at)
		}
		s := qaMidHunter(t, qaPaths[3])
		s.game.geo = geo
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		s.selected.Xp = 900
		gate := &npc{id: 71, data: &npcData{ID: 31964, Type: "Teleporter"}, point: point{87048, -143448, -1293}}
		s.game.gates = map[int32][]destination{31964: {{X: -45158, Y: -112583, Z: -236, Fee: 13000}}}
		s.errand = &storage.BotErrand{Actor: 1, Vendor: 31952, Shop: 3195201, FieldX: run.field.x, FieldY: run.field.y, FieldZ: run.field.z}
		p := huntingParty{members: []*play{s}, campus: &courseMap{errands: true, gates: []*npc{gate}}}
		now := s.writes.at
		p.resumeErrand(now)
		if p.trip == nil || !p.trip.back || p.trip.target != nil || !p.trip.step.restock.qaRemote {
			t.Fatal("replayed order", at)
		}
		if busy, err := p.coursePulse(now); err != nil || !busy || len(s.move.path) == 0 || s.qaTravel.goal != gate.point {
			t.Fatal("no return click", at, err)
		}
		for len(s.move.path) > 0 {
			now = s.move.start.Add(time.Second + time.Duration(len(s.move.path))*time.Second/time.Duration(s.speed()))
			s.advance(now)
			if len(s.move.remaining) > 0 && s.nextSegment(now) == nil {
				t.Fatal("blocked", at)
			}
		}
		end := position(s.selected)
		if distance3(end, gate.point) > 220 || !geo.canSeeTarget(end, gate.point) || s.errand == nil || s.merchant != 0 {
			t.Fatal("expected Bilia in one click", at, end)
		}
	}
}
