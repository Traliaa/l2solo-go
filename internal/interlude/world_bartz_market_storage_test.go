package interlude

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// Called only after TestWorldOneTrio has verified the disposable cluster.
func testBartzPeerStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := g.db.ExecContext(ctx, query, args...)
		must(err)
	}
	t.Setenv("L2SOLO_BARTZ_PEER", "1")
	gearDeal := os.Getenv("TEST_TRIO_GEAR_DEAL") == "1"
	if gearDeal {
		t.Setenv("L2SOLO_BARTZ_GEAR_DEAL", "1")
	}
	resale := os.Getenv("TEST_TRIO_RESALE") == "1"
	specialty := os.Getenv("TEST_TRIO_SPECIALTY") == "1"
	moving := os.Getenv("TEST_TRIO_GIRAN_TRAVEL") == "1" || resale
	if resale {
		t.Setenv("L2SOLO_BARTZ_COMPETITION", "")
		t.Setenv("L2SOLO_BARTZ_RESALE", "1")
		t.Setenv("L2SOLO_BARTZ_PRICE_HISTORY", "1")
	}
	compete := os.Getenv("TEST_TRIO_COMPETITION") == "1"
	if os.Getenv("TEST_TRIO_GIRAN_SALE") == "1" {
		t.Setenv("L2SOLO_BARTZ_CHAT", "1")
		t.Setenv("L2SOLO_BARTZ_GIRAN_SALE", "1")
	}
	survey := os.Getenv("TEST_TRIO_SURVEY") == "1"
	if survey {
		t.Setenv("L2SOLO_BARTZ_GIRAN_SURVEY", "1")
	}
	stalls := os.Getenv("TEST_TRIO_STALLS") == "1" || moving || compete
	if compete {
		t.Setenv("L2SOLO_BARTZ_COMPETITION", "1")
		t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "")
	}
	bid := stalls && !moving && os.Getenv("TEST_TRIO_BID") == "1"
	if stalls {
		t.Setenv("L2SOLO_BARTZ_STALLS", "1")
		t.Setenv("L2SOLO_BARTZ_GIRAN", "1")
	} else {
		t.Setenv("L2SOLO_BARTZ_STALLS", "")
	}
	at := point{-71354, 258267, -3104}
	price, rate := int32(1600), int32(80)
	if os.Getenv("L2SOLO_BARTZ_GIRAN") == "1" {
		t.Setenv("L2SOLO_BARTZ_PEER", "")
		at = point{82000, 148600, -3464}
		price, rate = 1800, 90
		tile, err := parseRegion(flatMap(-3464))
		must(err)
		g.geo = &region{tiles: map[[2]int32]*region{{22, 22}: tile}}
	}
	helmet := kitArmor(6, 80)
	helmet.mask, helmet.grade, helmet.price = 64, "NONE", 2000
	if resale {
		helmet.price = 20000
	}
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 6105: helmet}
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	c := g.classes[0]
	c.maxLoad = 10000
	g.classes[0] = c
	w := worldTrio{g: g}
	w.campus.gates = []*npc{{point: point{at.x + 300, at.y, at.z}, data: &npcData{Type: "Gatekeeper"}}}
	if specialty {
		t.Setenv("L2SOLO_BARTZ_GIRAN", "")
		t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "")
		testSpecialtyStorage(t, &w, at)
		return
	}
	if moving {
		t.Setenv("L2SOLO_BARTZ_GIRAN_TRAVEL", "1")
		g.gates = map[int32][]destination{30001: {{Name: "Giran", X: at.x, Y: at.y, Z: at.z, Fee: 1000, Item: 57}}}
		g.gateHTML = "<html>%locations%</html>"
		g.npcs = cells{}
		w.campus.gates = nil
		gates := []int32{at.x - 8000 + 350, at.x + 300}
		if os.Getenv("TEST_TRIO_TRANSFER") == "1" {
			gates = append(gates, at.x-4000+350)
			g.gates[30003] = g.gates[30001]
			g.gates[30001] = []destination{{Name: "Transfer", X: at.x - 4000, Y: at.y, Z: at.z, Fee: 600, Item: 57}}
		}
		for i, x := range gates {
			id := int32(i + 30001)
			n := &npc{id: id, point: point{x, at.y, at.z}, data: &npcData{ID: id, Type: "Teleporter", pages: map[int]string{0: `<html><a action="bypass -h npc_%objectId%_showTeleports NORMAL">Go</a></html>`}}}
			k := cellID(n.point)
			g.npcs[k] = append(g.npcs[k], n)
			w.campus.gates = append(w.campus.gates, n)
		}
		at.x -= 8000
	}
	if moving || survey {
		c.curve = &experienceData{Max: 43, ToLevel: make([]int64, 44)}
		c.gains = map[int]levelGain{}
		for i := 1; i <= 43; i++ {
			c.curve.ToLevel[i] = int64(10000 * i)
			c.gains[i] = levelGain{Level: i, HP: 1000, MP: 400}
		}
		g.classes[0], g.experience = c, c.curve
	}
	users := []string{"w1_starter_4", "w1_starter_5"}
	if compete || survey {
		users = append(users, "w1_starter_6")
	}
	for i, user := range users {
		if moving && !resale && i == 1 {
			break
		}
		if stalls && !resale && i == 1 {
			user = "customer"
		}
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		var id int32
		x := at.x + 80*int32(i)
		if i == 2 {
			x = at.x - 100
		}
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,$3,0,0,0,0,0,$2,$4,$5) RETURNING object_id`, user, x, []string{"Seller", "Buyer", "Rival"}[i], at.y, at.z).Scan(&id))
		exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		if survey && i != 2 {
			exec("UPDATE interlude_characters SET xp=100000 WHERE object_id=$1", id)
		}
		if moving {
			xp := 410000
			if os.Getenv("TEST_TRIO_FREE_GATE") == "1" {
				xp = 400000
			}
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", id, xp)
			cash := 50000
			if resale {
				cash = 100000
			}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,$2)", id, cash)
			if os.Getenv("TEST_TRIO_SQUARE") == "1" {
				raidKitFixture(g)
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,1,1,7)", id)
			}
		}
		if stalls && os.Getenv("TEST_TRIO_SHOT_TRADE") == "1" {
			t.Setenv("L2SOLO_BARTZ_GIRAN", "")
			t.Setenv("L2SOLO_BARTZ_SHOT_TRADE", "1")
			if i == 0 {
				raidKitFixture(g)
				g.defs[1463] = itemDef{slot: -1, grade: "D", stackable: true, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, price: 10, weight: 1}
				g.defs[2510] = itemDef{slot: -1, grade: "D", stackable: true, handler: "SpiritShot", shotSkill: 2061, shotLevel: 1, price: 18, weight: 1}
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,1,1,7)", id)
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1835,3005),($1,1463,130),($1,2510,70)", id)
				exec(`INSERT INTO public.bot_clan_issues(actor,owner_name,leader,clan_name,member_1,member_2,member_3,owner_1,owner_2,owner_3,item_id,object_id,initial_quantity,issued,issued_at)
				SELECT $1,$2,$1+1,'OldClan',$1,$1+1,$1+2,$2,'former_leader','former_member',item_id,object_id,0,70,now()-interval '2 hours'
				FROM interlude_items WHERE character_id=$1 AND item_id=2510`, id, user)
			} else {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
			}
		} else if stalls && os.Getenv("TEST_TRIO_GEAR_TALK") == "1" {
			t.Setenv("L2SOLO_BARTZ_GIRAN", "")
			helmet.grade, helmet.enchant, helmet.marketName = "D", &enchantGear{}, "Iron Helmet"
			g.defs[6105] = helmet
			if i == 0 {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level) VALUES ($1,6105,1,0),($1,6105,1,4)", id)
			} else {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
			}
		} else if stalls && os.Getenv("TEST_TRIO_WORDS") == "1" {
			t.Setenv("L2SOLO_BARTZ_GIRAN", "")
			g.defs[2509] = itemDef{slot: -1, stackable: true, weight: 1, price: 15, handler: "SpiritShot", marketName: "Spiritshot: No Grade"}
			g.defs[3947] = itemDef{slot: -1, stackable: true, weight: 1, price: 35, handler: "BlessedSpiritShot", marketName: "Blessed Spiritshot: No Grade"}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,2509,12),($1,3947,12),($1,57,50000)", id)
		} else if resale {
			t.Setenv("L2SOLO_BARTZ_GIRAN", "")
			if i == 0 {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6105,1),($1,6105,1)", id)
			}
		} else if stalls && i != 1 {
			t.Setenv("L2SOLO_BARTZ_GIRAN", "")
			g.defs[1060] = itemDef{slot: -1, stackable: true, weight: 1, price: 10, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
			if compete {
				d := g.defs[1060]
				d.price = 100
				g.defs[1060] = d
				if !bid {
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
				}
			}
			if os.Getenv("TEST_TRIO_DEMAND") == "1" {
				d := g.defs[1060]
				d.price = 100
				g.defs[1060] = d
			}
			if bid {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,3),($1,57,50000)", id)
			} else {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,80)", id)
			}
		} else if bid {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,12)", id)
		} else if i == 0 {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6105,1),($1,6105,1)", id)
		} else {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
		}
		s := &play{ctx: ctx, game: g, user: user, worldBot: resale || !stalls || i != 1, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		s.publishPeer()
		w.members = append(w.members, s)
		w.parties = append(w.parties, &huntingParty{members: []*play{s}})
	}
	defer w.stopPeerTrade()
	if resale {
		testResaleStorage(t, &w)
		return
	}
	if moving {
		testGiranJourney(t, &w, at)
		if os.Getenv("TEST_TRIO_STREET") == "1" {
			checkStreetStorage(t, &w)
		}
		if os.Getenv("TEST_TRIO_SQUARE") == "1" {
			testSquareDelivery(t, &w, w.members[0])
		}
		return
	}
	seller, buyer := w.members[0], w.members[1]
	must(seller.syncPeers())
	must(buyer.syncPeers())
	if stalls {
		if compete || survey {
			rival := w.members[2]
			must(rival.syncPeers())
			w.members = []*play{seller, rival}
			w.parties = []*huntingParty{w.parties[0], w.parties[2]}
			if survey {
				w.giranStalls.turn = 1
				for _, p := range w.parties {
					if w.localStallCandidate(p, time.Now(), true) == nil {
						t.Fatal("ineligible survey candidate")
					}
				}
			}
			testBartzStallStorage(t, &w, seller, buyer, bid)
			if survey {
				must(rival.loadBags(ctx))
				cash, stock := int32(0), int32(80)
				if bid {
					cash, stock = 50000, 3
				}
				if rival.count(57) != cash || rival.count(1060) != stock || rival.store != nil {
					t.Fatal("survey changed rival stock")
				}
			}
			return
		}
		w.members, w.parties = w.members[:1], w.parties[:1]
		testBartzStallStorage(t, &w, seller, buyer, bid)
		return
	}
	verify := func(s *play, cash, pieces int32) {
		t.Helper()
		var coins, items, held int32
		must(g.db.QueryRowContext(ctx, `SELECT COALESCE(sum(quantity) FILTER (WHERE item_id=57),0),count(*) FILTER (WHERE item_id=6105)
 FROM interlude_items WHERE character_id=$1`, s.actor.id).Scan(&coins, &items))
		for _, v := range s.bag() {
			if v.ItemID == 6105 {
				held++
			}
		}
		if coins != cash || items != pieces || s.count(57) != cash || held != pieces {
			t.Fatal("inventory mismatch", s.user, coins, items, s.count(57), held)
		}
	}
	trade := func(now time.Time) {
		t.Helper()
		must(w.market(now))
		if w.peerTrade.pending == nil || !w.peerTrade.busy(w.parties[0]) || !w.peerTrade.busy(w.parties[1]) || w.peerTrade.busy(&huntingParty{}) {
			t.Fatal("expected only trading parties to pause")
		}
		end := time.Now().Add(4 * time.Second)
		for w.peerTrade.pending != nil {
			if time.Now().After(end) {
				t.Fatal("trade timeout")
			}
			time.Sleep(time.Millisecond)
			must(w.market(now))
		}
	}
	// Force stale offers without mutating either live session. Neither the
	// item nor the payment may transfer until both snapshots match again.
	exec("UPDATE interlude_items SET quantity=49999 WHERE character_id=$1 AND item_id=57", buyer.actor.id)
	now := time.Now()
	trade(now)
	verify(seller, 0, 2)
	verify(buyer, 49999, 0)
	// Fail the last write, after both debits and credits. The sequence
	// advances outside rollback and proves the trade reached this point.
	exec(`CREATE SEQUENCE test_price_attempt;
 CREATE FUNCTION reject_test_sale() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF nextval('test_price_attempt')=1 THEN RAISE EXCEPTION 'test sale rollback'; END IF;
 RETURN NEW;
 END $$;
 CREATE TRIGGER test_peer_rollback BEFORE INSERT ON bot_market_prices
 FOR EACH ROW EXECUTE FUNCTION reject_test_sale()`)
	trade(now.Add(6 * time.Second))
	verify(seller, 0, 2)
	verify(buyer, 49999, 0)
	var attempted bool
	must(g.db.QueryRowContext(ctx, "SELECT is_called FROM test_price_attempt").Scan(&attempted))
	if !attempted {
		t.Fatal("transaction did not reach price write")
	}
	trade(now.Add(12 * time.Second))
	verify(seller, price, 1)
	verify(buyer, 49999-price, 1)
	worn := func() int32 {
		t.Helper()
		for _, h := range buyer.bag() {
			if h.ItemID == 6105 && h.CharacterID == buyer.actor.id && h.EquippedSlot == 6 && h.Quantity == 1 && buyer.actor.view.Load().gear[1] == 6105 {
				return h.ObjectID
			}
		}
		t.Fatal("paid helmet absent from slot or peer view")
		return 0
	}
	var equipped int32
	if gearDeal {
		equipped = worn()
		if equipped <= 0 || buyer.gearUpgrade() != 0 || w.peerTrade.bought[[2]int32{buyer.actor.id, 6105}] != now.Add(12*time.Second+30*time.Minute) {
			t.Fatal("gear receipt", equipped)
		}
	}
	must(w.market(now.Add(time.Minute)))
	if w.peerTrade.pending != nil || !gearDeal && buyer.gearUpgrade() == 0 {
		t.Fatal("duplicate deal or unusable equipment")
	}
	must(seller.loadBags(ctx))
	must(buyer.loadBags(ctx))
	verify(seller, price, 1)
	verify(buyer, 49999-price, 1)
	if gearDeal {
		if worn() != equipped {
			t.Fatal("equipped object changed on reload")
		}
		t.Log("paid CT0 helmet equipped in slot 6 once", equipped)
	}
	var sales int
	must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_market_prices WHERE actor=$1 AND product=6105 AND unit_price=$2 AND rate=$3 AND quantity=1 AND kind='ask'", seller.actor.id, price, rate).Scan(&sales))
	if sales != 1 {
		t.Fatal("recorded sales", sales)
	}
	t.Log("stale offer rejected, failed price write rolled back, two helmets and 49999 adena conserved, sale price", price)
	if os.Getenv("L2SOLO_BARTZ_GIRAN") != "1" {
		return
	}
	// A second product must be quoted by the unit and settled by the stack.
	g.defs[1060] = itemDef{slot: -1, stackable: true, weight: 1, price: 10, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,80)", seller.actor.id)
	must(seller.loadBags(ctx))
	trade(now.Add(70 * time.Second))
	must(seller.loadBags(ctx))
	must(buyer.loadBags(ctx))
	verify(seller, price+90, 1)
	verify(buyer, 49999-price-90, 1)
	must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM bot_market_prices WHERE actor=$1 AND product=1060 AND unit_price=9 AND quantity=10 AND rate=90 AND kind='ask'", seller.actor.id).Scan(&sales))
	if sales != 1 || seller.count(1060) != 70 || buyer.count(1060) != 10 {
		t.Fatal("Giran potion sale", sales, seller.count(1060), buyer.count(1060))
	}
	t.Log("Giran sold 10 potions at 9 each, 70 retained")
}

func testGiranJourney(t *testing.T, w *worldTrio, start point) {
	t.Helper()
	s := w.members[0]
	now := time.Now()
	if os.Getenv("TEST_TRIO_MARKET_TRIP") == "1" {
		// Finish simulated retry windows at real time, before the movement clock starts.
		now = testMarketTripRefusals(t, w, now.Add(-6*time.Minute))
	}
	level := s.base().level
	fee := w.g.gates[30001][0].cost(level, now)
	transfer := len(w.g.gates[30003]) != 0
	if transfer {
		fee += w.g.gates[30003][0].cost(level, now)
	}
	walked, changed := false, false
	for i := 0; i < 450 && s.store == nil; i++ {
		now = now.Add(200 * time.Millisecond)
		if err := w.market(now); err != nil {
			t.Fatal(err)
		}
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		d := distance3(start, position(s.selected))
		walked = walked || d > 0 && d < 350
		changed = changed || d > 3500 && d < 4500
	}
	at := position(s.selected)
	if !walked || transfer != changed || (fee == 0) != (os.Getenv("TEST_TRIO_FREE_GATE") == "1") || !giranCenter(at) || w.giranTravelBusy(w.parties[0]) || s.store == nil || s.store.mode != 1 || s.count(1060) != 80 {
		t.Fatal("Giran arrival", walked, at, s.store, s.base().level, s.count(57), s.count(1060))
	}
	var saved point
	var cash int32
	err := w.g.db.QueryRowContext(t.Context(), `SELECT p.pos_x,p.pos_y,p.pos_z,i.quantity FROM interlude_characters p
	JOIN interlude_items i ON i.character_id=p.object_id WHERE p.object_id=$1 AND i.item_id=57`, s.actor.id).Scan(&saved.x, &saved.y, &saved.z, &cash)
	if err != nil || !giranCenter(saved) || cash != 50000-fee || s.count(57) != cash {
		t.Fatal("gate fare or destination", err, saved, cash, fee)
	}
	t.Log("walked to gate, opened store in Giran", at, "level", level, "transfer", changed, "total fare", fee)
}

func testBartzStallStorage(t *testing.T, w *worldTrio, seller, buyer *play, bid bool) {
	t.Helper()
	if os.Getenv("TEST_TRIO_NEIGHBOURS") == "1" {
		testNeighbourPrices(t, w, seller, buyer)
		return
	}
	if os.Getenv("TEST_TRIO_BAZAAR") == "1" {
		testBazaarMeeting(t, w, seller, buyer, bid)
		return
	}
	if os.Getenv("TEST_TRIO_LAST_OFFER") == "1" {
		testLastOfferStorage(t, w, seller, buyer)
		return
	}
	if os.Getenv("TEST_TRIO_SHOT_TRADE") == "1" {
		testShotTradeStorage(t, w, seller, buyer)
		return
	}
	if os.Getenv("TEST_TRIO_GEAR_TALK") == "1" {
		testGearTalkStorage(t, w, seller, buyer)
		return
	}
	if os.Getenv("TEST_TRIO_WORDS") == "1" {
		testMarketWordsStorage(t, w, seller, buyer, bid)
		return
	}
	totals := os.Getenv("TEST_TRIO_TOTALS") == "1"
	if totals {
		t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	}
	wallet := os.Getenv("TEST_TRIO_WALLET_TALK") == "1"
	if wallet {
		t.Setenv("L2SOLO_BARTZ_WALLET_TALK", "1")
	}
	tradeTalk := os.Getenv("TEST_TRIO_TRADETALK") == "1" || totals || wallet
	visitor := os.Getenv("TEST_TRIO_TRADE_WAIT") == "1"
	if visitor {
		t.Setenv("L2SOLO_BARTZ_TRADE_WAIT", "1")
	}
	link := os.Getenv("TEST_TRIO_MARKET_LINK") == "1"
	if link {
		t.Setenv("L2SOLO_BARTZ_MARKET_LINK", "1")
	}
	balance := os.Getenv("TEST_TRIO_PEER_BALANCE") == "1"
	if balance {
		t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
		t.Setenv("L2SOLO_BARTZ_PEER_BALANCE", "1")
	}
	counter := os.Getenv("TEST_TRIO_COUNTER") == "1"
	if counter {
		t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
		t.Setenv("L2SOLO_BARTZ_COUNTER", "1")
	}
	if tradeTalk || visitor || link || balance || counter {
		t.Setenv("L2SOLO_BARTZ_CHAT", "1")
		t.Setenv("L2SOLO_BARTZ_TRADETALK", "1")
	}
	shift := os.Getenv("TEST_TRIO_SHIFT") == "1"
	if shift {
		t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "1")
		seller.pathDraw = func(n int) int { return n - 1 }
	}
	checkPayment := os.Getenv("TEST_TRIO_STALL_AUDIT") == "1"
	if checkPayment {
		t.Setenv("L2SOLO_BARTZ_STALL_AUDIT", "1")
	}
	after := os.Getenv("TEST_TRIO_AFTER") == "1" || shift || checkPayment || visitor || counter
	if after {
		t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	demand := os.Getenv("TEST_TRIO_DEMAND") == "1"
	if demand {
		seedGiranDemand(t, w, "ask")
	}
	now := time.Now()
	if demand {
		waitGiranDemand(t, w, now)
	}
	must(w.market(now))
	mode := byte(1)
	if bid {
		mode = 3
	}
	if seller.store == nil || seller.store.mode != mode || !bartzStallBusy(w.parties[0]) {
		t.Fatal("bot failed to open store", seller.store)
	}
	survey := os.Getenv("TEST_TRIO_SURVEY") == "1"
	if survey {
		if w.giranStalls.survey.average != 7 || !w.giranStalls.survey.fair || w.members[1].store != nil || w.parties[0].members[0] != seller {
			t.Fatal("survey did not prefer local second candidate", w.giranStalls.survey)
		}
		t.Log("survey 1,10,10: preferred level 10 over first eligible level 1")
	}
	id, obj := seller.actor.id, seller.itemObject(1060)
	book := w.giranStalls.after[id]
	if after && (book == nil || book.wallet != seller.count(57) || book.lines[1060].stock != int64(seller.count(1060)) || book.lines[1060].listed != 10) {
		t.Fatal("opening balances", book)
	}
	view := func() {
		t.Helper()
		must(buyer.syncPeers())
		buyer.target = id
		must(buyer.selectPeer(buyer.peers[id]))
		if buyer.viewedStore != seller.store || buyer.viewedStore == nil {
			t.Fatal("buyer cannot see store")
		}
	}
	order := func(qty, price int32) {
		t.Helper()
		cmd := packet{0x79}.ints(id, 1, obj, qty, price)
		if bid {
			cmd = packet{0x96}.ints(id, 1, buyer.itemObject(1060), 1060, 0, qty, price)
		}
		now = testStoreOrder(t, w, buyer, cmd, now)
	}
	audit := func(kind string, price, rows int32) {
		t.Helper()
		var count, qty int32
		must(w.g.db.QueryRowContext(t.Context(), "SELECT count(*),coalesce(sum(quantity),0) FROM bot_market_prices WHERE actor=$1 AND product=1060 AND kind=$2 AND unit_price=$3", id, kind, price).Scan(&count, &qty))
		if count != rows || qty != 10 {
			t.Fatal("price history", kind, price, count, qty)
		}
	}
	askTotal := func(question, want string) {
		t.Helper()
		viewed := buyer.viewedStore
		seller.bartzReplyAfter = time.Time{} // Simulate the pause between whispers.
		testTradeWhisper(t, w, seller, buyer, now, question, want)
		if buyer.viewedStore != viewed {
			t.Fatal("total opened or changed the trade window")
		}
	}
	if counter {
		askTotal("почём хилки?", "осталось 10 шт.")
		quote := seller.tradeQuestions[0]
		if bid {
			askTotal("Возьмёшь по 9 аден?", "Слишком дорого. Покупаю по 8 аден за штуку.")
		} else {
			askTotal("Отдашь по 8?", "Слишком дёшево. Продаю по 9 аден за штуку.")
		}
		if seller.tradeQuestions[0] != quote || buyer.viewedStore != nil {
			t.Fatal("counter changed quote")
		}
	}
	if balance {
		askTotal("почём хилки?", "осталось 10 шт. по 9 аден")
		quote := seller.tradeQuestions[0]
		askTotal("Хватит 85 аден?", "Не хватает 5 аден. Стоимость — 90 аден.")
		if seller.tradeQuestions[0] != quote || buyer.viewedStore != nil {
			t.Fatal("balance changed quote")
		}
	}
	if link {
		askTotal("Ссылка на хилки?", fmt.Sprintf("(лот %d), 10 шт. по 9 аден.", obj))
	}
	if visitor {
		original := buyer.selected.PosX
		buyer.selected.PosX = seller.selected.PosX + 151
		buyer.publishPeer()
		askTotal("Почему не открывается лавка?", "Подойди ближе. Моя лавка в Гиране, X 82000 Y 148600 Z -3464.")
		buyer.selected.PosX = original
		buyer.publishPeer()
		askTotal("Как открыть лавку?", "Выбери меня и щёлкни ещё раз")
		if buyer.viewedStore != nil || seller.tradeQuestions[0].player != nil || seller.walletTalk != nil {
			t.Fatal("hint started transaction or changed dialogue")
		}
	}
	if wallet {
		askTotal("Сколько адены на скупку?", "Сумма заявок — 80 аден.")
	}
	if totals {
		askTotal("почём хилки?", "осталось 10 шт.")
		want := "Продаю 10 шт. по 9 аден, итого 90 аден."
		if bid {
			want = "Покупаю 10 шт. по 8 аден, итого 80 аден."
		}
		askTotal("за всё?", want)
	}
	view()
	if counter {
		menu := seller.store
		wrong := int32(8)
		if bid {
			wrong = 9
		}
		balances := func() [4]int32 {
			return [4]int32{seller.count(57), buyer.count(57), seller.count(1060), buyer.count(1060)}
		}
		before := balances()
		order(4, wrong)
		must(seller.loadBags(t.Context()))
		must(buyer.loadBags(t.Context()))
		if seller.store != menu || menu.lines[0].qty != 10 || menu.lines[0].price == wrong || book.fills != 0 || balances() != before || buyer.viewedStore != nil {
			t.Fatal("customer counterprice accepted")
		}
		view()
	}
	if checkPayment {
		testStallAuditRollback(t, w, seller, buyer, bid, order)
		if book.fills != 0 || book.spent != 0 || book.receipts != 0 {
			t.Fatal("rollback counted as fill")
		}
		view()
	}
	if shift {
		until := w.giranStalls.active[seller]
		if until.Sub(now) != 14*time.Minute || w.giranStalls.shifts[seller] != seller.store.requests {
			t.Fatal("normal shift deadline", until.Sub(now))
		}
		quote := seller.store
		now = until
		must(w.market(now))
		if seller.store != quote || w.giranStalls.after[id] != book {
			t.Fatal("lost waiting customer or opening snapshot")
		}
		unit, kind := int32(9), "ask"
		if bid {
			unit, kind = 8, "bid"
		}
		order(4, unit)
		if seller.store == nil || seller.store.lines[0].qty != 6 || seller.store.lines[0].price != unit || book.fills != 1 || book.result != giranOpen {
			t.Fatal("shift boundary handoff", seller.store, book)
		}
		order(4, unit) // no fresh view: the same request cannot execute twice
		must(w.market(until.Add(time.Minute - time.Millisecond)))
		if seller.store == nil || w.giranStalls.active[seller] != until {
			t.Fatal("deadline drift")
		}
		end := until.Add(time.Minute)
		must(w.market(end))
		must(seller.loadBags(t.Context()))
		must(buyer.loadBags(t.Context()))
		var rows, units int
		must(w.g.db.QueryRowContext(t.Context(), `SELECT count(*),coalesce(sum(quantity),0) FROM bot_market_prices WHERE actor=$1 AND product=1060 AND kind=$2 AND unit_price=$3`, id, kind, unit).Scan(&rows, &units))
		if rows != 1 || units != 4 || book.result != giranExpired || book.fills != 1 || book.receipts+book.spent != int64(4*unit) ||
			seller.store != nil || seller.sitting || len(w.giranStalls.shifts) != 0 || seller.bazaar.reopen.Sub(end) != 18*time.Minute {
			t.Fatal("shift expiry", rows, units, book, seller.bazaar.reopen.Sub(end))
		}
		items, playerItems, cash := int32(76), int32(4), int32(36)
		if bid {
			items, playerItems, cash = 7, 8, 49968
		}
		if seller.count(1060) != items || buyer.count(1060) != playerItems || seller.count(57) != cash || buyer.count(57) != 50000-cash {
			t.Fatal("shift inventory mismatch", seller.count(1060), buyer.count(1060), seller.count(57), buyer.count(57))
		}
		t.Log("14 minute Giran shift, one partial", kind, "at the deadline, 60s grace and 18m rest")
		return
	}
	if demand {
		if len(seller.store.lines) != 1 || seller.store.lines[0].price != 95 {
			t.Fatal("initial demand price", seller.store)
		}
		seedGiranDemand(t, w, "bid")
		waitGiranDemand(t, w, now.Add(61*time.Second))
		now = now.Add(91 * time.Second)
		must(w.market(now))
		if seller.store == nil || seller.store == buyer.viewedStore || seller.store.lines[0].price != 85 || buyer.viewedStore.lines[0].price != 95 {
			t.Fatal("revised demand price", seller.store)
		}
		order(10, 95)
		if seller.count(1060) != 80 || buyer.count(57) != 50000 {
			t.Fatal("charged stale demand order")
		}
		view()
		order(10, 85)
		must(seller.loadBags(t.Context()))
		must(buyer.loadBags(t.Context()))
		if seller.count(1060) != 70 || buyer.count(1060) != 10 || seller.count(57) != 850 || buyer.count(57) != 49150 || seller.store != nil {
			t.Fatal("demand settlement", seller.count(57), buyer.count(57))
		}
		audit("ask", 85, 1)
		t.Log("ask to bid pressure, 95 to 85, stale order rejected, 80 potions and 50000 adena conserved")
		return
	}
	if len(w.members) == 2 && !survey {
		rival := w.members[1]
		base, step, kind := int32(90), int32(-1), "ask"
		if bid {
			base, step, kind = 80, 1, "bid"
		}
		if seller.store.lines[0].price != base {
			t.Fatal("opening price", seller.store)
		}
		must(rival.syncPeers())
		must(w.market(now.Add(4 * time.Second)))
		if rival.store == nil || rival.store.lines[0].price != base+step {
			t.Fatal("rival quote", rival.store)
		}
		if os.Getenv("TEST_TRIO_GIRAN_SALE") == "1" {
			checkSaleInbox(t, buyer, seller, "")
		}
		must(seller.syncPeers())
		now = now.Add(91 * time.Second)
		must(w.market(now))
		price := base + 2*step
		if seller.store == nil || seller.store.lines[0].price != price || seller.store == buyer.viewedStore {
			t.Fatal("updated quote", seller.store)
		}
		if os.Getenv("TEST_TRIO_GIRAN_SALE") == "1" {
			checkSaleInbox(t, buyer, seller, "[Бот] Скидка на зелье здоровья, теперь по 88 аден. Осталось 10 шт.")
		}
		order(10, base)
		if seller.count(57) != 50000 {
			t.Fatal("stale quote charged")
		}
		view()
		order(10, price)
		must(seller.loadBags(t.Context()))
		must(buyer.loadBags(t.Context()))
		must(rival.loadBags(t.Context()))
		stock, playerStock, playerCash := int32(80), int32(0), int32(50000)
		if bid {
			stock, playerStock, playerCash = 3, 12, 0
		}
		if seller.store != nil || seller.count(57) != 50000-10*step*price || buyer.count(57) != playerCash+10*step*price || seller.count(1060) != stock+10*step || buyer.count(1060) != playerStock-10*step || rival.count(57) != 50000 || rival.count(1060) != stock {
			t.Fatal("competitive sale", seller.store, seller.count(57), buyer.count(57), rival.count(57))
		}
		audit(kind, price, 1)
		t.Log("stale quote rejected, ten potions settled at updated price", kind, base, base+step, price)
		return
	}
	if bid {
		rows := int32(1)
		if after || tradeTalk {
			rows = 2
			order(4, 8)
			if wallet {
				askTotal("А сейчас?", "Сумма заявок — 48 аден.")
				must(seller.loadBags(t.Context()))
				must(buyer.loadBags(t.Context()))
				if seller.count(57) != 49968 || buyer.count(57) != 32 || seller.count(1060) != 7 || buyer.count(1060) != 8 {
					t.Fatal("wallet partial fill")
				}
			} else if totals {
				askTotal("за всё?", "Покупаю 6 шт. по 8 аден, итого 48 аден.")
				askTotal("сколько за 4?", "итого 32 адены.")
			} else if tradeTalk {
				testTradeWhisper(t, w, seller, buyer, now, "хилки есть?", "Покупаю зелье здоровья, осталось 6 шт. по 8 аден")
			}
			if after && (book.fills != 1 || book.spent != 32 || book.receipts != 0 || book.lines[1060].filled != 4 || book.result != giranOpen) {
				t.Fatal("partial buy", book)
			}
			view()
			order(6, 8)
			if after && (book.fills != 2 || book.spent != 80 || book.lines[1060].filled != 10 || book.result != giranFilled ||
				seller.bazaar.reopen.Sub(book.closed) != 90*time.Second || w.peerTrade.bought[[2]int32{id, 1060}].Sub(book.closed) != 30*time.Minute) {
				t.Fatal("closed buy", book)
			}
		} else {
			order(10, 8)
		}
		must(seller.loadBags(t.Context()))
		must(buyer.loadBags(t.Context()))
		if seller.store != nil || seller.sitting || seller.count(1060) != 13 || buyer.count(1060) != 2 || seller.count(57) != 49920 || buyer.count(57) != 80 {
			t.Fatal("bot purchase", seller.store, seller.count(1060), buyer.count(1060), seller.count(57), buyer.count(57))
		}
		audit("bid", 8, rows)
		if wallet {
			seller.bartzReplyAfter = time.Time{}
			before := len(buyer.inbox)
			seller.hearQuestion(packet{0x4a}.ints(buyer.actor.id, 2).text(buyer.actor.name).text("А сейчас?"))
			if seller.walletTalk != nil || len(buyer.inbox) != before || !seller.bartzReplyAfter.IsZero() {
				t.Fatal("closed bid kept wallet conversation")
			}
		}
		if tradeTalk && seller.tradeQuestions[0].player != nil {
			t.Fatal("closed bid kept dialogue")
		}
		t.Log("player sold 10 potions at 8, purchase logged and stall closed")
		return
	}
	order(4, 1)
	if after && book.fills != 0 {
		t.Fatal("counted rejection", book)
	}
	if buyer.count(57) != 50000 || seller.count(1060) != 80 {
		t.Fatal("tampered price accepted")
	}
	view()
	order(4, 9)
	if seller.store == nil || seller.store.lines[0].qty != 6 || buyer.count(1060) != 4 {
		t.Fatal("partial fill", seller.store, buyer.count(1060))
	}
	switch {
	case balance:
		askTotal("Проверить сумму 90", "Осталось только 6 шт. вместо 10.")
	case link:
		askTotal(fmt.Sprintf("(лот %d)", obj), fmt.Sprintf("(лот %d), 6 шт. по 9 аден.", obj))
		if seller.tradeQuestions[0].player != nil || seller.walletTalk != nil {
			t.Fatal("link changed dialogue")
		}
	case totals:
		askTotal("за всё?", "Продаю 6 шт. по 9 аден, итого 54 адены.")
		askTotal("сколько за 4?", "итого 36 аден.")
	case tradeTalk:
		testTradeWhisper(t, w, seller, buyer, now, "почём хилки?", "Продаю зелье здоровья, осталось 6 шт. по 9 аден")
	}
	order(4, 9)
	if buyer.count(1060) != 4 {
		t.Fatal("replayed order")
	}
	if after && (book.fills != 1 || book.receipts != 36 || book.spent != 0 || book.lines[1060].filled != 4 || book.result != giranOpen) {
		t.Fatal("partial sale or replay", book)
	}
	view()
	order(6, 9)
	must(w.market(now.Add(time.Second)))
	must(seller.loadBags(t.Context()))
	must(buyer.loadBags(t.Context()))
	if seller.store != nil || seller.sitting || seller.count(1060) != 70 || buyer.count(1060) != 10 || seller.count(57) != 90 || buyer.count(57) != 49910 {
		t.Fatal("sellout", seller.store, seller.sitting, seller.count(1060), buyer.count(1060), seller.count(57), buyer.count(57))
	}
	audit("ask", 9, 2)
	if link {
		seller.bartzReplyAfter = time.Time{}
		before := len(buyer.inbox)
		seller.hearQuestion(packet{0x4a}.ints(buyer.actor.id, 2).text(buyer.actor.name).text(fmt.Sprintf("(лот %d)", obj)))
		if len(buyer.inbox) != before || !seller.bartzReplyAfter.IsZero() {
			t.Fatal("closed stall confirmed link")
		}
	}
	if tradeTalk && seller.tradeQuestions[0].player != nil {
		t.Fatal("closed ask kept dialogue")
	}
	if after {
		if book.result != giranFilled || book.fills != 2 || book.receipts != 90 || book.lines[1060].filled != 10 ||
			seller.bazaar.reopen.Sub(book.closed) != 30*time.Second {
			t.Fatal("closed sale", book)
		}
		must(w.market(book.closed.Add(29 * time.Second)))
		if seller.store != nil {
			t.Fatal("early repeat")
		}
		must(w.market(book.closed.Add(33 * time.Second)))
		next := w.giranStalls.after[id]
		if seller.store == nil || next == nil || next == book || next.wallet != 90 || next.lines[1060].stock != 70 ||
			next.fills != 0 || next.receipts != 0 || seller.count(1060) != 70 {
			t.Fatal("reopened from actual stock", next)
		}
		must(w.market(next.opened.Add(5 * time.Minute)))
		if next.result != giranExpired || seller.store != nil || seller.bazaar.reopen.Sub(next.closed) != 2*time.Minute {
			t.Fatal("idle timeout", next)
		}
		t.Log("GiranAfter sale receipts 36+54, replacement stock 70, idle timeout backoff")
	}
	t.Log("player bought 4 + 6 potions, rejected price substitution and replay, stall closed, 50000 adena conserved")
}
