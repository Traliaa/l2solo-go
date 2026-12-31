package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func qaHuntersPack(t *testing.T, s *play, m *courseMap, n *npc) {
	t.Helper()
	dir := os.Getenv("QA_CRUMA_DATA")
	if dir == "" {
		t.Skip("requires original NPC and store XML")
	}
	var doc struct {
		Rows []struct {
			ID     int32       `xml:"id,attr"`
			Level  int32       `xml:"level,attr"`
			Groups []dropGroup `xml:"dropLists>drop>group"`
		} `xml:"npc"`
	}
	if err := readDataXML(filepath.Join(dir, "stats", "npcs", "20600-20699.xml"), &doc); err != nil {
		t.Fatal(err)
	}
	for _, row := range doc.Rows {
		if row.ID == 20604 {
			n.data.Level, n.data.Groups = row.Level, row.Groups
		}
	}
	if n.data.Level != 44 || len(n.data.Groups) != 12 {
		t.Fatal("missing Lakin")
	}
	n.point = point{122357, 81109, -2583}
	m.byID = map[int32][]*npc{20604: {n}}
	for _, leg := range qaLakinGates {
		gate := qaOriginalGate(t, s, leg.id, fmt.Sprint(leg.id), leg.at)
		m.byID[leg.id] = []*npc{gate}
	}
	g := s.game
	g.shops = map[int32]storeList{}
	g.npcs = cells{}
	d := g.defs[1785]
	d.price = 250
	g.defs[1785] = d
	for id, at := range map[int32]point{30301: {116646, 74820, -2581}, 31669: {117572, 75592, -2648}} {
		shop := &npc{id: id + 100000, point: at, data: &npcData{Type: "Merchant", ID: id}}
		if err := shop.data.loadPages(dir); err != nil {
			t.Fatal(err)
		}
		var list storeList
		if err := readDataXML(filepath.Join(dir, "buylists", fmt.Sprint(id*100)+".xml"), &list); err != nil {
			t.Fatal(err)
		}
		g.shops[id*100] = list
		g.npcs[cellID(at)] = append(g.npcs[cellID(at)], shop)
		m.byID[id] = []*npc{shop}
	}
	if err := g.loadTaxes(dir); err != nil {
		t.Fatal(err)
	}
	for _, route := range qaHuntersShops {
		shop := townStore{m.byID[route.id][0], route.id * 100}
		if v := s.qaLocalOffer(shop, 1785, 15); v.price != 325 {
			t.Fatal("CT0 ore", shop.list, v)
		}
	}
}

func TestQACGradeLakin(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	s, m, n := qaRingHunt(t)
	g := s.game
	g.geo = qaGateTerrain(t, [2]int32{20, 22}, [2]int32{22, 22}, [2]int32{23, 21}, [2]int32{23, 20})
	qaHuntersPack(t, s, m, n)
	db := qaDropDB(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	qaSupplyTables(exec)
	exec("ALTER TABLE interlude_characters ADD COLUMN pos_x integer,ADD COLUMN pos_y integer,ADD COLUMN pos_z integer,ADD COLUMN heading integer")
	start := qaDionHome[len(qaDionHome)-1]
	exec("INSERT INTO interlude_characters VALUES(1,$1,57,4400,$2,$3,$4,0)", s.user, start.x, start.y, start.z)
	exec("INSERT INTO interlude_training VALUES (1,172,4),(1,248,2)")
	exec("INSERT INTO interlude_recipes VALUES (1,21)")
	for _, v := range s.bag() {
		exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES(1,$1,$2,$3)", v.ItemID, v.Quantity, v.EquippedSlot)
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(1,57,63349)")
	g.db, g.q, g.autoLoot = db, storage.New(db), true
	g.kits = map[int32]json.RawMessage{}
	p := &huntingParty{members: []*play{s}, campus: m}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	resume := func() {
		t.Helper()
		s.target, s.page, s.pageSource = 0, "", nil
		s.qaTravel = qaTravel{}
		s.move = motion{}
		s.botBook = nil
		must(db.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE owner_name=$1", s.user).Scan(&s.selected.PosX, &s.selected.PosY, &s.selected.PosZ))
		must(s.loadBags(ctx))
		must(s.recipeRequest(packet{0xac}.ints(0)))
	}
	pulse := func(want bool) {
		t.Helper()
		s.writes.at = now
		busy, err := p.qaCrumaPulse(s, now)
		if err != nil || busy != want {
			t.Fatal(position(s.selected), busy, err, s.count(57), p.qaSmithMaterial())
		}
		now = now.Add(time.Second)
	}
	resume()
	if p.qaLakinTarget(s, now) != n {
		t.Fatal("target")
	}
	if gate, _ := p.qaLakinFare(s, 0, now); gate != nil {
		t.Fatal("would spend ore budget")
	}
	exec("UPDATE interlude_items SET quantity=27800 WHERE item_id=57")
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(1,1785,14)")
	resume()
	if gate, _ := p.qaLakinFare(s, 0, now); gate != nil {
		t.Fatal("would spend stock reserve")
	}
	exec("DELETE FROM interlude_items WHERE item_id=1785")
	exec("UPDATE interlude_items SET quantity=63350 WHERE item_id=57")
	resume()
	s.selected.Xp = 4200
	if p.qaLakinTarget(s, now) != nil {
		t.Fatal("too early")
	}
	s.selected.Xp = 4800
	if p.qaLakinTarget(s, now) != nil {
		t.Fatal("overlevel")
	}
	s.selected.Xp = 4400
	for i, leg := range qaLakinGates {
		gate := m.byID[leg.id][0]
		s.visible = map[int32]*npc{gate.id: gate}
		before := s.count(57)
		pulse(true)
		at := position(s.selected)
		resume()
		if position(s.selected) != at || distance3(at, leg.to) > 90 || s.count(57) != before-leg.fee {
			t.Fatal("leg", i, at, s.count(57))
		}
	}
	walk := func(split bool) {
		t.Helper()
		pulse(true)
		if len(s.move.path) == 0 {
			t.Fatal("no walk")
		}
		if split {
			now = now.Add(time.Duration(float64(time.Second) * float64(len(s.move.path)) / float64(2*s.speed())))
			s.advance(now)
			at := position(s.selected)
			exec("UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3", at.x, at.y, at.z)
			resume()
			return
		}
		now = now.Add(time.Minute)
		s.advance(now)
	}
	s.visible = map[int32]*npc{n.id: n}
	for i := 0; !s.qaSmithSource(m, n, 883, now); i++ {
		if i > 24 {
			t.Fatal("outward loop", position(s.selected))
		}
		walk(i == 8)
	}
	pulse(false)
	if p.home != n.location() {
		t.Fatal("did not release hunt")
	}
	n.hp = 0
	pulse(false)
	if s.qaTravel.lakinHome {
		t.Fatal("premature return")
	}
	now = now.Add(25 * time.Second)
	n.hp = 100
	pulse(false)
	s.qaStartRing(m, n, now)
	ring := qaLakinRoll(s, n, .00035)
	if qaLakinRoll(s, n, .00036).ID != 0 || ring.ID != 883 || ring.Min != 1 || ring.Max != 1 {
		t.Fatal("jewelry roll")
	}
	v := &pile{item: ring.ID, count: ring.Min, source: n.id, owner: s.actor.id, at: time.Now(), point: n.location(), duration: 5 * time.Minute, token: newDropToken()}
	must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return saveKillDrops(ctx, q, []*pile{v}) }))
	v.saved = true
	s.qaMarkDrop([]*pile{v})
	claim := func() error {
		return s.shareDrop(nil, map[int32]int32{v.item: v.count}, position(s.selected), false, v)
	}
	s.actor.here.Store(&presence{qaLakinRoad[0], s.base().level})
	// The isolated walker omits the session tick. The last published
	// position is still in town and must not qualify for distribution.
	if claim() == nil {
		t.Fatal("remote inventory credit")
	}
	s.actor.here.Store(&presence{position(s.selected), s.base().level})
	must(claim())
	if claim() == nil {
		t.Fatal("duplicate ring")
	}
	must(s.loadBags(ctx))
	must(s.qaCrystallize(time.Now()))
	if s.count(1459) != 41 {
		t.Fatal("missing crystals")
	}
	s.visible = nil
	for i := 0; distance3(position(s.selected), qaLakinRoad[0]) > 170; i++ {
		if i > 24 {
			t.Fatal("return loop", position(s.selected))
		}
		walk(i == 6)
	}
	if s.count(57) != 48750 {
		t.Fatal("travel expenses", s.count(57))
	}
	var old, total int
	must(db.QueryRowContext(ctx, "SELECT count(*) FILTER(WHERE object_id IN(2,3,4)),count(*) FROM interlude_items WHERE item_id=883").Scan(&old, &total))
	if old != 3 || total != 3 {
		t.Fatal("lost old rings", old, total)
	}
	// Use the original local merchant page and tax. An absent Onyx
	// must leave the verified Hally fallback available.
	shop, quote, _ := p.qaLakinVendor(s, 15)
	if shop.vendor == nil || shop.vendor.data.ID != 31669 || quote.price != 325 {
		t.Fatal("Onyx", shop.list, quote)
	}
	delete(m.byID, 31669)
	backup, _, _ := p.qaLakinVendor(s, 15)
	if backup.vendor == nil || backup.vendor.data.ID != 30301 {
		t.Fatal("Hally")
	}
	m.byID[31669] = []*npc{shop.vendor}
	s.visible = map[int32]*npc{shop.vendor.id: shop.vendor}
	for i := 0; s.count(1785) < 15; i++ {
		if i > 10 {
			t.Fatal("ore loop", position(s.selected))
		}
		pulse(true)
		if len(s.move.path) > 0 {
			now = now.Add(time.Minute)
			s.advance(now)
		}
	}
	if s.count(57) != 43875 || s.count(1785) != 15 {
		t.Fatal("ore payment", s.count(57), s.count(1785))
	}
	now = now.Add(time.Minute)
	pulse(false)
	if s.count(57) != 43875 || s.count(1785) != 15 {
		t.Fatal("repeat payment")
	}
	must(s.recipeRequest(packet{0xaf}.ints(21)))
	must(s.loadBags(ctx))
	if s.count(1459) != 40 || s.count(1464) != 476 || s.count(1785) != 0 || s.mp != 0 {
		t.Fatal("craft", s.count(1459), s.count(1464), s.count(1785), s.mp)
	}
}

// Lakin's full 12 groups. Only the eighth random sample varies.
func qaLakinRoll(s *play, n *npc, sample float64) dropEntry {
	i := 0
	drops := n.data.roll(s.base().level, func() float64 {
		i++
		if i == 8 {
			return sample
		}
		return .999
	})
	for _, v := range drops {
		if v.ID == 883 {
			return v
		}
	}
	return dropEntry{}
}
