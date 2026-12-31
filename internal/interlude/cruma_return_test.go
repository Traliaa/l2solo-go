package interlude

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The archive has no .l2j. Synthetic open slopes test the movement and
// payment handlers, not the physical accessibility of retail map cells.
func crumaReturnTerrain(t *testing.T) *region {
	t.Helper()
	if os.Getenv("QA_CRUMA_GEO") != "" {
		return qaGateTerrain(t, [2]int32{20, 21}, [2]int32{20, 22})
	}
	height := func(x, y, z int32, road []point) int32 {
		for i, v := range road {
			d := max(absDelta(x/16, v.x/16), absDelta(y/16, v.y/16))
			if i == 0 || i == len(road)-1 {
				d = max(0, d-15)
			}
			z = max(z, v.z-16*int32(d))
		}
		return z
	}
	g := &region{tiles: map[[2]int32]*region{}}
	for _, k := range []int32{21, 22} {
		r, err := parseRegion(flatMap(-3024))
		if err != nil {
			t.Fatal(err)
		}
		g.tiles[[2]int32{20, k}] = r
		for x := int32(10752); x < 25088; x += 128 {
			for y := int32(113280); y < 146688; y += 128 {
				if (y>>15)+18 != k {
					continue
				}
				r.offsets[(x/128)*256+(y&32767)/128] = len(r.data)
				r.data = append(r.data, 2)
				for i := range int32(64) {
					a, b := x+(i/8)*16, y+(i%8)*16
					top := height(a, b, max(-3800, -3024-max(0, 143500-b)), qaDionHome[:])
					bottom := height(a, b, -12160, qaCrumaRoad[:])
					if a < 13000 {
						bottom = -12088
					}
					r.data = append(r.data, 2)
					r.data = le.AppendUint16(r.data, uint16(top<<1)|15)
					r.data = le.AppendUint16(r.data, uint16(bottom<<1)|15)
				}
			}
		}
	}
	return g
}

func checkDionReturn(t *testing.T, first *play, reader *sql.DB, root string, data *npcData) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, g := first.ctx, first.game
	dir := filepath.Join(root, "data")
	t.Setenv("QA_CRUMA_DATA", dir)
	must(g.restart.load(root))
	g.geo = crumaReturnTerrain(t)
	if !g.geo.qaRoadOpen(qaDionHome[:]) || !g.geo.qaCrumaOpen() {
		t.Fatal("route terrain", g.geo.qaRoadOpen(qaDionHome[:]), g.geo.qaCrumaOpen())
	}
	points := map[int32]point{}
	for _, file := range []string{"Dion/DionNPCs.xml", "Others/20_21.xml"} {
		var doc spawnList
		must(readDataXML(filepath.Join(dir, "spawns", file), &doc))
		for _, group := range doc.Groups {
			for _, row := range group.NPCs {
				if row.X != nil && row.Y != nil && row.Z != nil && (row.ID != 20214 || *row.X == 20545) {
					points[row.ID] = point{*row.X, *row.Y, *row.Z}
				}
			}
		}
	}
	service := func(id int32, file string) *npc {
		t.Helper()
		rows, err := readXMLNPCBatch(filepath.Join(dir, "stats/npcs", file))
		must(err)
		for _, d := range rows {
			if d.ID == id {
				must(d.loadPages(dir))
				return &npc{id: 100000 + id, point: points[id], data: d}
			}
		}
		t.Fatal("missing service", id)
		return nil
	}
	trisha := qaOriginalGate(t, first, 30059, "30059", points[30059])
	trisha.data = service(30059, "30000-30099.xml").data
	mozella := service(30483, "30400-30499.xml")
	ponti := service(30484, "30400-30499.xml")
	hp := int32(data.Stats.HP.Value)
	target := &npc{id: 87001, data: data, point: points[20214], hp: hp, maxHP: hp, respawn: 35 * time.Second}
	if trisha.point != (point{15631, 142885, -2704}) || !mozella.data.cruma || !ponti.data.cruma || target.point != (point{20545, 116704, -12131}) {
		t.Fatal("services", points[30059], points[20214])
	}
	campus := courseMap{racial: true, qaEquipment: true, knight: true, populationSecond: true, byID: map[int32][]*npc{}, drops: map[int32][]int32{1805: {20214}}}
	g.npcs = cells{}
	for _, n := range []*npc{trisha, mozella, ponti, target} {
		key := cellID(n.point)
		g.npcs[key] = append(g.npcs[key], n)
		campus.byID[n.data.ID] = []*npc{n}
	}
	g.mobiles = []*npc{target}
	path := qaPaths[4]
	id := trioID{user: first.user, name: path.name, id: first.actor.id, class: path.second}
	parent := starterFor(id.class)
	base := g.classes[parent]
	base.points = []point{trisha.point}
	g.classes[parent] = base
	g.active = map[string]bool{id.user: true}
	spawns := g.restart.town(position(first.selected), first.base().race)
	if len(spawns) != 12 || g.restart.townName(position(first.selected), first.base().race) != "dion_castle_town" {
		t.Fatal("Dion spawns", len(spawns))
	}
	end := qaDionHome[len(qaDionHome)-1]
	crossing := qaDionHome[len(qaDionHome)-2]
	outward := qaTravel{trishaTurn: crossing}
	resumed := qaTravel{}
	if outward.onDionReturn(g.geo, crossing) || !resumed.onDionReturn(g.geo, crossing) || !outward.onDionReturn(g.geo, qaDionHome[3]) {
		t.Fatal("Dion direction")
	}
	for _, p := range spawns {
		z, ok := g.geo.entrySurface(p)
		if !ok || !first.qaDionTown(p) || distance2(p, end) <= 1200 {
			t.Fatal("town spawn", p)
		}
		p.z = z.z
		if _, ok := g.geo.qaTrishaStep(p, end); !ok {
			t.Fatal("Trisha walk", p)
		}
	}
	a := qaActor{path: path, id: id}
	a.session = worldTrio{g: g, qa: true, campus: campus, members: []*play{first}, ids: []trioID{id}}
	defer func() {
		if len(a.session.members) > 0 {
			if err := a.session.close(); err != nil {
				t.Error(err)
			}
		}
	}()
	s := first
	balance := int32(51500)
	verify := func() {
		t.Helper()
		var saved point
		var money int32
		must(reader.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z,quantity FROM interlude_characters c JOIN interlude_items i ON i.character_id=c.object_id WHERE c.object_id=$1 AND i.item_id=57", id.id).Scan(&saved.x, &saved.y, &saved.z, &money))
		if money != balance || s.count(57) != balance || saved != position(s.selected) {
			t.Fatal("travel receipt", money, balance, saved, position(s.selected))
		}
	}
	reconnect := func() {
		t.Helper()
		must(a.session.close())
		verify()
		before, scrolls := position(s.selected), s.count(1805)
		must(a.session.open(ctx, []trioID{id}))
		s = a.session.members[0]
		s.combatRoll = first.combatRoll
		if distance3(before, position(s.selected)) > 6 || s.count(57) != balance || s.craftRank() != 4 || s.count(1805) != scrolls {
			t.Fatal("return reentry", before, position(s.selected), s.count(57), s.craftRank(), s.count(1805), scrolls)
		}
		a.party = huntingParty{members: a.session.members, campus: &campus}
		a.party.qaAnchor(s)
		a.snapshot()
	}
	now := time.Now()
	landing := point{17225, 114173, -3440}
	if first.qaMaterialGate(30059, landing, 2300, 0, now) != 9 || first.qaMaterialGate(30059, landing, 2300, balance, now) != -1 || first.qaMaterialGate(30059, landing, 2301, 0, now) != -1 {
		t.Fatal("fare or reserve")
	}
	if _, ok := (&region{tiles: map[[2]int32]*region{}}).qaTrishaStep(spawns[0], end); ok {
		t.Fatal("missing geodata")
	}
	tick := func() {
		t.Helper()
		cursor, prior := a.party.response.cursor, a.party.trip
		must(a.party.pulse(now))
		a.snapshot()
		a.observeHunt(now, cursor, prior)
		now = now.Add(200 * time.Millisecond)
	}
	first.takeDamageAt(first.health, now)
	reconnect()
	tick()
	if !s.qaDionTown(position(s.selected)) || s.health != s.base().hp*.65 {
		t.Fatal("town", position(s.selected), s.health)
	}
	verify()
	reconnect()
	// Exercise both directions at the same cell. The setup detour uses
	// ordinary movement clicks on the synthetic slopes, never a relocation.
	if os.Getenv("QA_CRUMA_GEO") == "" {
		finish := func(to point) {
			t.Helper()
			now = now.Add(time.Minute)
			s.advance(now)
			if p := position(s.selected); p != to {
				t.Fatal("walk ended", p, to)
			}
		}
		walk := func(to point) {
			t.Helper()
			if !g.geo.qaWalkSegment(position(s.selected), to) {
				t.Fatal("unsafe setup walk", position(s.selected), to)
			}
			ok, err := s.qaMaterialMove(to, now)
			must(err)
			if !ok {
				t.Fatal("no setup movement", to)
			}
			finish(to)
		}
		for position(s.selected) != end {
			step, ok := g.geo.qaTrishaStep(position(s.selected), end)
			if !ok {
				t.Fatal("no setup leg")
			}
			walk(step)
		}
		walk(crossing)
		walk(qaDionHome[len(qaDionHome)-3])
		pulse := func(want bool) {
			t.Helper()
			must(s.process(s.ctx, packet{0xac}.ints(0)))
			busy, err := a.party.qaDionPulse(s, now)
			must(err)
			if busy != want {
				t.Fatal("Dion pulse", position(s.selected), busy, s.qaShotScroll(), s.qaTravel.dionReturn, s.qaTravel.trishaTurn)
			}
		}
		pulse(true)
		finish(crossing)
		reconnect()
		if !s.qaTravel.dionReturn || s.selected.QaDionLeg != -1 {
			t.Fatal("lost inbound", s.selected.QaDionLeg)
		}
		pulse(true)
		finish(end)
		// Reopen at the end of the last click before the planner sees arrival.
		reconnect()
		pulse(false)
		until := now.Add(5 * time.Minute).UnixMilli()
		reconnect()
		if s.qaTravel.dionReturn || s.qaTravel.crumaNext.UnixMilli() != until {
			t.Fatal("lost return deadline", s.qaTravel.crumaNext, until)
		}
		now = time.UnixMilli(until - 1)
		pulse(false)
		reconnect()
		if s.qaTravel.crumaNext.UnixMilli() != until {
			t.Fatal("renewed delay")
		}
		now = time.UnixMilli(until)
		walk(crossing)
		walk(point{2*crossing.x - end.x, 2*crossing.y - end.y, -3024})
		pulse(true)
		finish(crossing)
		reconnect()
		if s.selected.QaDionLeg != 1 || s.qaTravel.onDionReturn(g.geo, crossing) || !s.qaTravel.crumaNext.IsZero() {
			t.Fatal("lost outbound", s.selected.QaDionLeg, s.qaTravel.trishaTurn, s.qaTravel.crumaNext)
		}
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	draws := 0
	townStart := position(s.selected)
	walked, paid, entered, insideWalk := false, false, false, false
	for i := 0; i < 1100; i++ {
		before := position(s.selected)
		tick()
		pos := position(s.selected)
		switch {
		case !paid && distance3(pos, mozella.point) < 200:
			if !walked || distance3(before, trisha.point) > 220 {
				t.Fatal("Trisha range", before)
			}
			fee := g.gates[30059][9].normalCost(44, false, now.Add(-200*time.Millisecond))
			if fee != 2300 && fee != 1150 {
				t.Fatal("Trisha fee", fee)
			}
			balance -= fee
			paid = true
			verify()
			reconnect()
			if s.selected.QaDionLeg != 0 || s.selected.QaDionUntilMs != 0 {
				t.Fatal("stale paid leg")
			}
		case !entered && distance3(pos, ponti.point) < 200:
			if !paid || distance3(before, mozella.point) > 250 {
				t.Fatal("Mozella range", before)
			}
			entered = true
			verify()
			reconnect()
		case !paid && !walked && distance2(townStart, pos) > 400:
			walked = true
			reconnect()
		case entered && !insideWalk && distance3(pos, ponti.point) > 500:
			insideWalk = true
			reconnect()
			// Same x1 XML group and boundary as prepareCrumaLoot. This time
			// the recipe candidate succeeds after the initial miss before death.
			s.dropRoll = func() float64 {
				draws++
				if draws == 10 {
					return .000392
				}
				return .999999
			}
		}
		if s.count(57) != balance {
			t.Fatal("duplicate fare", s.count(57), balance)
		}
		if insideWalk && s.qaTravel.crumaField && s.target == target.id && target.hp < hp {
			hits := 1
			for j := 0; j < 450 && target.hp > 0; j++ {
				prev := target.hp
				tick()
				if target.hp < prev {
					hits++
				}
			}
			// The killing tick publishes the commit to the participant.
			// Disconnect before the next life tick copies it into selected.
			award := s.actor.progress.Load()
			var savedXP int64
			var savedSP int32
			must(reader.QueryRowContext(ctx, "SELECT xp,sp FROM interlude_characters WHERE object_id=$1 AND owner_name=$2", id.id, s.user).Scan(&savedXP, &savedSP))
			if hits < 2 || target.hp != 0 || !target.revive.After(now) || draws != 10 || s.count(1805) != 1 || award == nil || award.Xp != savedXP || award.Sp != savedSP || savedXP != xp+4056 || savedSP != sp+264 {
				t.Fatal("eastern Excuro", hits, target.hp, draws, s.count(1805), savedXP-xp, savedSP-sp, s.health)
			}
			reconnect()
			if s.count(1805) != 1 || s.selected.Xp != savedXP || s.selected.Sp != savedSP {
				t.Fatal("lost reward", s.count(1805), s.selected.Xp-xp, s.selected.Sp-sp)
			}
			must(s.smithCraft())
			if s.count(1805) != 0 || len(s.botBook) != 1 || s.botBook[0] != 21 {
				t.Fatal("first registration", s.count(1805), s.botBook, s.shopIdle(), s.qaCRecipe().ID)
			}
			reconnect()
			must(s.smithCraft())
			var books, scrolls int
			must(reader.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM interlude_recipes WHERE character_id=$1 AND recipe_id=21),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=1805)`, id.id).Scan(&books, &scrolls))
			if books != 1 || scrolls != 0 || s.count(1805) != 0 || s.count(1464) != 0 || len(s.botBook) != 1 || s.botBook[0] != 21 || s.selected.Xp != xp+4056 || s.selected.Sp != sp+264 {
				t.Fatal("recipe after return", books, scrolls, s.botBook, s.selected.Xp-xp, s.selected.Sp-sp)
			}
			must(a.session.close())
			verify()
			return
		}
	}
	t.Fatal("return stalled", position(s.selected), walked, paid, entered, insideWalk, s.qaShotScroll(), s.target, len(s.visible), a.party.trip != nil, s.qaMiss != nil, target.hp, hp, s.qaTravel.crumaField, s.qaTravel.dionReturn, now.Before(s.qaTravel.crumaNext), s.qaHunting(now))
}

func TestQAMaterialWalkClock(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.writes = nil
	s.health = 100
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = geo
	from := position(s.selected)
	for _, offset := range []time.Duration{-time.Minute, time.Minute} {
		now := time.Now().Add(offset)
		start := position(s.selected)
		goal := point{from.x + 600, from.y, from.z}
		ok, err := s.qaMaterialMove(goal, now)
		if err != nil || !ok || !s.move.start.Equal(now) {
			t.Fatal("walk start", ok, err, s.move.start.Sub(now))
		}
		s.advance(now.Add(200 * time.Millisecond))
		if d := distance2(start, position(s.selected)); d < 1 || d > float64(s.speed())/5+1 {
			t.Fatal("walk distance", d)
		}
		s.stopMoving()
	}
}
