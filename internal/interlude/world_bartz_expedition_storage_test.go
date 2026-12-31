package interlude

import (
	"context"
	"os"
	"testing"
	"time"
)

func testStoreOrder(t *testing.T, w *worldTrio, buyer *play, cmd packet, now time.Time) time.Time {
	t.Helper()
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() { done <- buyer.process(ctx, cmd) }()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return now
		case <-ctx.Done():
			t.Fatal("stall timeout")
		case <-time.After(time.Millisecond):
			now = now.Add(10 * time.Millisecond)
			if err := w.market(now); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func testResaleStorage(t *testing.T, w *worldTrio) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := w.g.db.ExecContext(ctx, q, args...); must(err) }
	src, trader := w.members[0], w.members[1]
	must(src.syncPeers())
	must(trader.syncPeers())
	exec(`INSERT INTO player_accounts(username,password_hash) VALUES ('w1_starter_6','ordinary'),('customer','ordinary')`)
	exec(`INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
	VALUES ('w1_starter_6',0,'Third',0,0,0,0,0,82000,148600,-3464)`)
	exec(`INSERT INTO bot_market_prices(actor,kind,product,unit_price,quantity,rate)
	SELECT object_id,'ask',6105,19000,1,95 FROM interlude_characters WHERE owner_name IN ('w1_starter_4','w1_starter_5','w1_starter_6')`)
	now := time.Now()
	end := now.Add(6 * time.Second)
	for !w.giranTravelBusy(w.parties[1]) {
		if time.Now().After(end) {
			t.Fatal("no resale trip", src.count(57), trader.count(57), w.giranTravelBusy(w.parties[0]))
		}
		must(w.market(now))
		time.Sleep(5 * time.Millisecond)
	}
	if src.count(57) != 116000 || trader.count(57) != 84000 || src.findItem(6105) == nil || trader.findItem(6105) == nil {
		t.Fatal("purchase", src.count(57), trader.count(57))
	}
	owned := trader.itemObject(6105)
	site := os.Getenv("TEST_TRIO_SITE") == "1"
	j := w.giranStalls.travel.trips[trader]
	original, deadline, cargo := j.spot, j.until, j.cargo
	if site {
		t.Setenv("L2SOLO_BARTZ_GIRAN_SITE", "1")
		// An ordinary client arrives after the trader reserved a position.
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('visitor','ordinary')")
		exec(`WITH p AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
			VALUES ('visitor',0,'Visitor',0,0,0,0,0,$1,$2,$3) RETURNING object_id)
			INSERT INTO interlude_bags(character_id) SELECT object_id FROM p`, original.x, original.y, original.z)
		v := &play{ctx: ctx, game: w.g, user: "visitor", stream: &stream{Conn: &packetSink{}}}
		must(v.list(ctx))
		must(v.process(ctx, packet{13}.ints(0)))
		must(v.process(ctx, packet{3}))
		defer v.leave()
		v.publishPeer()
	}
	for i := 0; i < 450 && trader.store == nil; i++ {
		now = now.Add(200 * time.Millisecond)
		must(w.market(now))
		must(w.partyTick(now))
	}
	at := position(trader.selected)
	if !giranCenter(at) || trader.store == nil || len(trader.store.lines) != 1 || trader.store.lines[0].object != owned || trader.store.lines[0].price != 19000 {
		t.Fatal("arrival or sale quote", at, trader.store, trader.count(57))
	}
	fee := int32(0)
	for _, gates := range w.g.gates {
		fee += gates[0].cost(41, time.Now())
	}
	if trader.count(57) != 84000-fee {
		t.Fatal("journey cost", trader.count(57), fee)
	}
	if site {
		if j.replacements != 1 || j.until != deadline || j.cargo != cargo || j.mode != 1 ||
			distance3(original, j.spot) < 100 || distance3(at, j.spot) > 30 || trader.store.lines[0] != cargo {
			t.Fatal("occupied site reroute", original, at, j, trader.store)
		}
		t.Log("rerouted around visitor", original, j.spot, "unchanged cargo", owned, "fare", fee)
	}
	b := testGearCustomer(t, w, trader, owned, 19000, now)
	defer b.leave()
	for _, s := range []*play{src, trader, b} {
		must(s.loadBags(ctx))
	}
	var count, sales int
	must(w.g.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM interlude_items WHERE item_id=6105),
	(SELECT count(*) FROM bot_market_prices WHERE product=6105 AND kind='ask' AND quantity=1)`).Scan(&count, &sales))
	if count != 2 || sales != 5 || trader.findItem(6105) != nil || b.findItem(6105) == nil || b.count(57) != 31000 || trader.count(57) != 103000-fee || src.count(57) != 116000 {
		t.Fatal("resale reconciliation", count, sales, src.count(57), trader.count(57), b.count(57))
	}
	t.Log("bought helmet for 16000, sold for 19000, fare", fee, "net", 3000-fee)
}

func testGearCustomer(t *testing.T, w *worldTrio, trader *play, owned, price int32, now time.Time) *play {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := logisticsSQL(t, w)
	at := position(trader.selected)
	var id int32
	must(w.g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
	VALUES ('customer',0,'Customer',0,0,0,0,0,$1,$2,$3) RETURNING object_id`, at.x+80, at.y, at.z).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
	b := &play{ctx: ctx, game: w.g, user: "customer", stream: &stream{Conn: &packetSink{}}}
	must(b.list(ctx))
	must(b.process(ctx, packet{13}.ints(0)))
	must(b.process(ctx, packet{3}))
	b.publishPeer()
	must(b.syncPeers())
	must(trader.syncPeers())
	b.target = trader.actor.id
	must(b.selectPeer(b.peers[b.target]))
	if b.viewedStore != trader.store {
		t.Fatal("store not visible")
	}
	testStoreOrder(t, w, b, packet{0x79}.ints(trader.actor.id, 1, owned, 1, price), now)
	return b
}

func testRaidSupplies(t *testing.T, w *worldTrio, r *raidParty, now time.Time) {
	t.Helper()
	wantCash, wantShots := int32(99850), int32(50)
	urgent := os.Getenv("TEST_TRIO_URGENT") == "1"
	if urgent {
		wantCash, wantShots = 12000, 10
	}
	until := now.Add(15 * time.Second)
	for ; now.Before(until); now = now.Add(200 * time.Millisecond) {
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		if !r.down.Load() || !r.boss.revive.Equal(until) {
			t.Fatal("early respawn")
		}
		for _, p := range w.parties {
			if p.raid.boss != nil || p.members[0].actor.cc != nil {
				t.Fatal("early pull")
			}
		}
	}
	for _, p := range w.parties {
		if p.raid.plan == nil {
			t.Fatal("lost respawn plan")
		}
		for _, s := range p.members {
			charge := int32(1835)
			if bartzMage(s.selected.ClassID) {
				charge = 2509
			}
			if urgent {
				if err := s.buyRaidSupplies(now); err != nil {
					t.Fatal(err)
				}
				if s.count(charge) != wantShots || s.count(1060) != 5 || s.raidMerchant().lines != 0 {
					t.Fatal("unexpected repeat order or inventory", s.user)
				}
			}
			var cash, potions, shots int32
			err := w.g.db.QueryRowContext(t.Context(), `SELECT coalesce(sum(quantity) FILTER (WHERE item_id=57),0),
			coalesce(sum(quantity) FILTER (WHERE item_id=1060),0),coalesce(sum(quantity) FILTER (WHERE item_id=$2),0)
			FROM interlude_items WHERE character_id=$1`, s.actor.id, charge).Scan(&cash, &potions, &shots)
			if err != nil || cash != wantCash || potions != 5 || shots != wantShots || s.count(57) != cash {
				t.Fatal("raid supplies", s.user, err, cash, potions, shots)
			}
		}
	}
	if os.Getenv("TEST_TRIO_COACH") == "1" && os.Getenv("TEST_TRIO_COALITION") == "1" {
		// A random respawn can split the guards so far apart that one
		// dies before both enter Aggression range. Use normal respawn
		// at the scheduled time with two close but distinct offsets.
		rolls := []int32{100, 0, 105, 0}
		r.refresh(r.boss, until, func(limit int32) int32 {
			v := rolls[0]
			rolls = rolls[1:]
			if v >= limit {
				t.Fatal("invalid guard offset", v, limit)
			}
			return v
		})
		if r.down.Load() || len(rolls) != 0 {
			t.Fatal("expected the scheduled two-guard respawn")
		}
	}
	r.boss.health(until, 0)
	if r.down.Load() {
		t.Fatal("respawn not released")
	}
	t.Logf("paid for five potions and %d charges each, %d adena left before scheduled respawn", wantShots, wantCash)
}

func testClanPlansStorage(t *testing.T, w *worldTrio, guest *play, now time.Time) {
	t.Helper()
	for _, name := range []string{"TREASURY", "GEAR", "EXPEDITION"} {
		t.Setenv("L2SOLO_BARTZ_CLAN_"+name, "1")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := w.g.db.ExecContext(ctx, q, args...); must(err) }
	p := w.parties[0]
	lead := p.members[0]
	id := lead.actor.id
	bartzMasterFixture(lead)
	n := &npc{id: 810021, point: position(lead.selected), data: &npcData{ID: 30140, Type: "Warehouse", pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_WithdrawC">Withdraw</a></body></html>`}}}
	n.y += 100
	lead.visible[n.id] = n
	exec("INSERT INTO interlude_warehouse_items(clan_id,item_id,quantity) VALUES($1,57,200000)", id)
	check := func(rank, sp, cash, bank int32) {
		t.Helper()
		var a, b, c, d int32
		must(w.g.db.QueryRowContext(ctx, `SELECT c.rank,p.sp,i.quantity,h.quantity FROM interlude_clans c
		JOIN interlude_characters p ON p.object_id=c.leader JOIN interlude_items i ON i.character_id=c.leader
		JOIN interlude_warehouse_items h ON h.clan_id=c.leader WHERE c.leader=$1 AND i.item_id=57 AND h.item_id=57`, id).Scan(&a, &b, &c, &d))
		if a != rank || b != sp || c != cash || d != bank || lead.count(57) != cash {
			t.Fatal("clan balances", a, b, c, d, lead.count(57))
		}
	}
	// A member not present in the bot roster prevents autonomous spending.
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", guest.actor.id, id)
	if got, err := w.tryBartzClanTreasury(now); err != nil || got != nil {
		t.Fatal("mixed clan", err)
	}
	check(1, 100000, 2418000, 200000)
	exec("DELETE FROM interlude_members WHERE member=$1 AND clan=$2", guest.actor.id, id)
	// Refuse the rank update after the warehouse write in this disposable DB.
	exec("ALTER TABLE interlude_clans ADD CONSTRAINT test_rank_guard CHECK (rank <= 1)")
	now = now.Add(2 * time.Minute)
	if got, err := w.tryBartzClanTreasury(now); err == nil || got != nil {
		t.Fatal("expected rank constraint failure", err)
	}
	check(1, 100000, 2418000, 200000)
	exec("ALTER TABLE interlude_clans DROP CONSTRAINT test_rank_guard")
	now = now.Add(2 * time.Minute)
	if got, err := w.tryBartzClanTreasury(now); err != nil || got != p {
		t.Fatal("raise with treasury", err, lead.actor.clan)
	}
	check(2, 0, 18000, 100000)
	for _, s := range p.members {
		must(s.socialTick())
		s.publishPeer()
	}
	for _, s := range p.members {
		must(s.syncPeers())
	}
	now = now.Add(2 * time.Minute)
	kit := os.Getenv("TEST_TRIO_CLAN_KIT") == "1"
	if kit {
		t.Setenv(clanKitFlag, "1")
	}
	if got, err := w.tryBartzClanGear(now); err != nil || got != p {
		t.Fatal("gear transfer", err, w.bartzClanParty(p, now, false) == lead, len(w.peerLots(lead, now)), p.clanTeam(lead))
	}
	var helmets, owners int
	must(w.g.db.QueryRowContext(ctx, "SELECT count(*),count(DISTINCT character_id) FROM interlude_items WHERE item_id=6105").Scan(&helmets, &owners))
	if helmets != 2 || owners != 2 || lead.findItem(6105) == nil {
		t.Fatal("helmet ownership", helmets, owners)
	}
	if kit {
		testClanKitStorage(t, w, now)
	}
	check(2, 0, 18000, 100000)
	t.Log("mixed clan refused, rank 2 funded with 100000 treasury adena, two helmets conserved")
	if os.Getenv("TEST_TRIO_CLAN_RECOVERY") == "1" {
		t.Run("Recovery", func(t *testing.T) { testClanRecoveryStorage(t, w, now) })
		check(2, 0, 18000, 100000)
	}
	mob := &npc{id: 810025, point: position(lead.selected), data: &npcData{ID: 20101, Type: "Monster", Level: 20}, hp: 300, maxHP: 300}
	mob.x += 320
	mob.data.Reward.XP = 900
	for _, s := range p.members {
		s.visible = map[int32]*npc{mob.id: mob}
	}
	now = now.Add(2 * time.Minute)
	if os.Getenv("TEST_TRIO_CLAN_SIEGE_WINDOW") == "1" {
		now = testClanSiegeWindowStorage(t, w, mob, now)
	}
	if os.Getenv("TEST_TRIO_CLAN_REVIEW") == "1" {
		now = testClanReviewStorage(t, w, mob, now)
	}
	if got, err := w.tryBartzClanExpedition(now); err != nil || got != p || p.focus != mob || w.claims[mob] != p {
		t.Fatal("clan hunt", err, p.priority(mob, now))
	}
	testClanEscortStorage(t, w, guest, mob, now)
	w.cancelBartzClanExpedition(now.Add(time.Minute))
	if w.clanPlans.run != nil || p.focus != nil || w.claims[mob] != nil {
		t.Fatal("expired clan hunt")
	}
	check(2, 0, 18000, 100000)
}
