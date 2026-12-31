package interlude

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

// Only run after TestWorldOneTrio has verified a disposable database.
func logisticsSQL(t *testing.T, w *worldTrio) func(string, ...any) {
	t.Helper()
	return func(query string, args ...any) {
		t.Helper()
		if _, err := w.g.db.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
}

func testClanLedgerStorage(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	ctx := t.Context()
	exec := logisticsSQL(t, w)
	p := w.parties[0]
	l, b := p.members[0], p.members[1]
	leader, actor := l.actor.id, b.actor.id
	ammo := os.Getenv("TEST_TRIO_AMMO")
	item, stock, issued, back := int32(1060), int32(50), int32(20), int32(10)
	if ammo != "" {
		raidKitFixture(w.g)
		stock, issued, back = 300, 100, 50
		weapon := w.g.defs[1]
		weapon.ss = 2
		switch ammo {
		case "ss":
			item = 1835
		case "sps":
			item = 2509
		case "arrow":
			item = 17
			weapon.bow, weapon.weaponType, weapon.mask = true, "BOW", 16384
			w.g.defs[item] = itemDef{slot: -1, grade: "NONE", stackable: true, arrow: true, weight: 1, price: 2}
		default:
			t.Fatal("unknown ammo")
		}
		w.g.defs[1] = weapon
		exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES($1,1,1,7)", actor)
	}
	exec("INSERT INTO interlude_warehouse_items(clan_id,item_id,quantity) VALUES($1,$2,$3)", leader, item, stock)
	reload := func() {
		t.Helper()
		w.clanPlans = bartzClanPlans{}
		w.peerTrade.bought = nil
		for _, s := range p.members {
			if err := s.loadBags(ctx); err != nil {
				t.Fatal(err)
			}
			s.publishPeer()
		}
		for _, s := range p.members {
			if err := s.syncPeers(); err != nil {
				t.Fatal(err)
			}
		}
	}
	tick := func(delay time.Duration, want *huntingParty, fail bool) {
		t.Helper()
		now = now.Add(delay)
		if got, err := scheduledLedgerTick(t, w, now); got != want || (err != nil) != fail {
			t.Fatal("ledger transaction", got == p, err)
		}
	}
	check := func(rows, taken, returned, cash int32) {
		t.Helper()
		var count, total, paid, remaining, wallet, held, linked int32
		err := w.g.db.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(issued),0),coalesce(sum(returned),0),
 (SELECT quantity FROM interlude_warehouse_items WHERE clan_id=$1 AND item_id=$3),
 (SELECT quantity FROM interlude_items WHERE character_id=$2 AND item_id=57),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$2 AND item_id=$3),
 count(*) FILTER(WHERE leader=$1 AND actor=$2 AND item_id=$3 AND initial_quantity=0 AND owner_name=$4 AND clan_name=$5
 AND object_id IN (SELECT object_id FROM interlude_items WHERE character_id=$2 AND item_id=$3)
 AND (returned_at IS NULL)=(returned=0)) FROM public.bot_clan_issues`, leader, actor, item, b.user, l.actor.clan.name).Scan(&count, &total, &paid, &remaining, &wallet, &held, &linked)
		if err != nil || count != rows || linked != rows || total != taken || paid != returned || remaining != stock-taken+returned || wallet != cash || held != taken-returned || b.count(item) != held || b.count(57) != wallet || l.count(item) != 0 {
			t.Fatal("ledger reconciliation", err, count, linked, total, paid, remaining, wallet, held)
		}
	}
	// Existing items must not become eligible through the new ledger.
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,$2,2)", actor, item)
	reload()
	tick(0, nil, false)
	if b.count(item) != 2 {
		t.Fatal("adopted existing stack")
	}
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2 AND quantity=2", actor, item)
	reload()
	check(0, 0, 0, 50000)
	exec("ALTER TABLE bot_clan_issues ADD CONSTRAINT test_no_issue CHECK(issued=0)")
	tick(time.Minute, nil, true)
	check(0, 0, 0, 50000)
	exec("ALTER TABLE bot_clan_issues DROP CONSTRAINT test_no_issue")
	tick(time.Minute, p, false)
	check(1, issued, 0, 50000)
	// Discard all three sessions and all world-loop state. Only the DB
	// receipt, the same character identities and the NPC are reused.
	keeper := l.bartzFundKeeper()
	old := p.members
	for _, s := range old {
		s.leave()
	}
	p = &huntingParty{home: p.home, origin: p.origin}
	w = &worldTrio{g: w.g, parties: []*huntingParty{p}}
	for _, prior := range old {
		s := &play{ctx: ctx, game: w.g, user: prior.user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		if err := s.list(ctx); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range []packet{packet{13}.ints(0), {3}} {
			if err := s.process(ctx, cmd); err != nil {
				t.Fatal(err)
			}
		}
		defer s.leave()
		s.visible = map[int32]*npc{keeper.id: keeper}
		s.publishPeer()
		p.members = append(p.members, s)
	}
	w.members = p.members
	l, b = p.members[0], p.members[1]
	if !p.assemble(now) {
		t.Fatal("clan reassembly")
	}
	reload()
	tick(time.Minute, nil, false)
	check(1, issued, 0, 50000)
	exec("ALTER TABLE bot_clan_issues ADD CONSTRAINT test_no_return CHECK(returned=0)")
	tick(5*time.Minute, nil, true)
	check(1, issued, 0, 50000)
	exec("ALTER TABLE bot_clan_issues DROP CONSTRAINT test_no_return")
	reload()
	tick(time.Minute, p, false)
	check(1, issued, back, 49970)
	reload()
	tick(2*time.Minute, nil, false)
	check(1, issued, back, 49970)
	version, err := goose.GetDBVersion(w.g.db)
	if err != nil {
		t.Fatal(err)
	}
	if version == 70 {
		err = goose.Down(w.g.db, "migrations")
		if err == nil || !strings.Contains(err.Error(), "Archive clan issue history") {
			t.Fatal("expected journal protection", err)
		}
		check(1, issued, back, 49970)
	}
	t.Log("ledger, prior stack excluded, write failures rolled back, new sessions, single return", item, issued, back)
}

func testSpecialtyStorage(t *testing.T, w *worldTrio, at point) {
	t.Helper()
	produce := os.Getenv("TEST_TRIO_PRODUCTION") == "1"
	t.Setenv("L2SOLO_BARTZ_PRODUCTION", os.Getenv("TEST_TRIO_PRODUCTION"))
	ctx := t.Context()
	exec := logisticsSQL(t, w)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := w.g
	g.report.Warsmith = true
	smith := g.classes[0]
	smith.class = 57
	g.classes[57] = smith
	g.kits[57] = json.RawMessage("[]")
	g.defs[1867] = itemDef{slot: -1, stackable: true, price: 100, weight: 1}
	w.campus.ingredients = map[int32]bool{1867: true}
	for i, user := range []string{"w1_starter_4", "w1_starter_5", "w1_starter_6"} {
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6) RETURNING object_id`, user, []string{"Vendor", "Smith", "Third"}[i], []int{0, 57, 0}[i], at.x+int32(i)*80, at.y, at.z).Scan(&id))
		if i == 2 {
			continue
		}
		exec("INSERT INTO interlude_bags(character_id) VALUES($1)", id)
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000),($1,1867,$2)", id, []int{16, 2}[i])
		s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		s.publishPeer()
		w.members = append(w.members, s)
		w.parties = append(w.parties, &huntingParty{members: []*play{s}})
	}
	defer w.stopPeerTrade()
	a, b := w.members[0], w.members[1]
	must(a.syncPeers())
	must(b.syncPeers())
	r := craftRecipe{ID: 99, Level: 1, Kind: "dwarven", Chance: 100, Scroll: 6201, Materials: []craftItem{{1867, 6}}, Output: craftItem{6105, 1}}
	r.Cost.MP = 1
	g.recipes = map[int32]craftRecipe{99: r}
	b.learned = append(b.learned, skillDefinition{ID: 172, DisplayLevel: 1})
	b.botBook = []int32{99}
	if produce {
		exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,172,1)", b.actor.id)
		exec("INSERT INTO interlude_recipes(character_id,recipe_id) VALUES($1,99)", b.actor.id)
		b.botBook = nil
		must(b.process(ctx, packet{0xac}.ints(0)))
		if len(b.botBook) != 1 || b.botBook[0] != r.ID {
			t.Fatal("missing learned recipe", b.botBook)
		}
	}
	mp := b.mp
	exec(`INSERT INTO bot_market_prices(actor,kind,product,unit_price,quantity,rate)
 SELECT object_id,'ask',1867,90,10,90 FROM interlude_characters WHERE owner_name IN ('w1_starter_4','w1_starter_5','w1_starter_6')`)
	now := time.Now()
	settle := func(now time.Time) {
		t.Helper()
		waitGiranDemand(t, w, now)
		end := time.Now().Add(5 * time.Second)
		for w.peerTrade.pending != nil {
			if time.Now().After(end) {
				t.Fatal("material transaction timeout")
			}
			time.Sleep(5 * time.Millisecond)
			must(w.market(now))
		}
	}
	settle(now)
	var listed *privateStore
	if produce {
		listed = b.store
		if listed == nil || listed.mode != 1 || listed.requests == nil || len(listed.lines) != 1 ||
			listed.lines[0].item != 6105 || listed.lines[0].qty != 1 || listed.lines[0].price != 1800 ||
			b.actor.view.Load().store != listed || !bartzStallBusy(w.parties[1]) || !w.parties[1].nextGear.After(now) {
			t.Fatal("manufactured lot", listed, b.count(6105), b.count(1867), mp, b.mp)
		}
	}
	settle(now.Add(time.Minute))
	for _, s := range w.members {
		must(s.loadBags(ctx))
	}
	var fills int
	must(g.db.QueryRowContext(ctx, `SELECT count(*) FROM bot_market_prices WHERE product=1867 AND kind='ask' AND quantity=4 AND unit_price=90 AND rate=90`).Scan(&fills))
	if produce {
		var rows, object int32
		must(g.db.QueryRowContext(ctx, `SELECT count(*),coalesce(max(object_id),0) FROM interlude_items WHERE character_id=$1 AND item_id=6105`, b.actor.id).Scan(&rows, &object))
		if fills != 1 || rows != 1 || object <= 0 || listed.lines[0].object != object || b.store != listed || b.mp != mp-r.Cost.MP ||
			a.count(1867) != 12 || b.count(1867) != 0 || a.count(57) != 50360 || b.count(57) != 49640 || b.count(6105) != 1 {
			t.Fatal("production receipt", fills, rows, object, listed, b.mp, mp, a.count(1867), b.count(1867), a.count(57), b.count(57), b.count(6105))
		}
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('customer','ordinary')")
		buyer := testGearCustomer(t, w, b, object, 1800, now.Add(time.Minute))
		defer buyer.leave()
		must(buyer.loadBags(ctx))
		must(b.loadBags(ctx))
		must(g.db.QueryRowContext(ctx, `SELECT count(*) FROM bot_market_prices WHERE product=6105 AND kind='ask' AND quantity=1 AND unit_price=1800`).Scan(&fills))
		if fills != 1 || b.store != nil || b.count(6105) != 0 || buyer.count(6105) != 1 || b.count(57) != 51440 || buyer.count(57) != 48200 {
			t.Fatal("crafted gear settlement", fills, b.count(6105), buyer.count(6105), b.count(57), buyer.count(57))
		}
		t.Log("paid 360 for four units, spent six ingredients and one MP once, sold one persisted helmet for 1800")
		return
	}
	if fills != 1 || a.count(1867) != 12 || b.count(1867) != 6 || a.count(57) != 50360 || b.count(57) != 49640 || b.count(6105) != 0 {
		t.Fatal("craft shortage", fills, a.count(1867), b.count(1867), a.count(57), b.count(57), b.craftRank(), b.mp)
	}
	t.Log("smith bought four missing materials once for 360, 18 materials and 100000 adena conserved")
}
