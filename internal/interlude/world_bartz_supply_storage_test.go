package interlude

import (
	"os"
	"slices"
	"testing"
	"time"
)

// Keep the full LEDGER scenario (rollback, restart, return and fee) but
// exhaust the allowance before the ledger scan. No sleep or DB deadline.
func scheduledLedgerTick(t *testing.T, w *worldTrio, now time.Time) (*huntingParty, error) {
	t.Helper()
	if os.Getenv("TEST_TRIO_SCHEDULE") != "1" {
		return w.tryBartzClanSupply(now)
	}
	t.Setenv(supplyScheduleFlag, "1")
	t.Setenv(clanTreasuryFlag, "1")
	t.Setenv(clanGearFlag, "")
	t.Setenv(clanRestockFlag, "1")
	t.Setenv(clanExpeditionFlag, "")
	base := now
	clock := func() time.Time { at := base; base = now.Add(supplyBudget); return at }
	prev := w.clanPlans.restock
	p, err := w.runBartzClanPlans(now, clock)
	plans := &w.clanPlans
	if plans.schedule.spent != supplyBudget || !plans.supply.next.After(now) || plans.schedule.clock != nil {
		t.Fatal("ledger did not run under exhausted budget", plans.schedule.spent, err)
	}
	if p == nil && err == nil {
		if plans.restock.next != prev.next || plans.restock.turn != prev.turn || plans.restock.deferred != 1 {
			t.Fatal("expected deferred restock with unchanged timer", plans.restock)
		}
		// Treasury and supply are on cooldown. Only the deferred check
		// should run on the next pass, with a fresh allowance.
		supply := plans.supply
		if got, e := w.tryBartzClanPlans(now); e != nil || got != nil || plans.supply != supply || plans.restock.deferred != 0 || !plans.restock.next.After(now) {
			t.Fatal("restock was lost or replayed supply", e, plans.restock)
		}
		t.Log("verified delayed restock and next-pass service after ledger scan")
	}
	return p, err
}

// Only called from TestWorldOneTrio on its isolated, migrated database.
func raidKitFixture(g *Game) {
	g.defs[1] = itemDef{slot: 7, mask: 128, weaponType: "SWORD", price: 500, ss: 1, sps: 1, grade: "NONE", stats: map[string]int32{"pAtk": 100, "mAtk": 100, "pAtkSpd": 379, "pAtkRange": 40}}
	g.defs[1060] = itemDef{slot: -1, stackable: true, weight: 1, price: 10, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
	for id, handler := range map[int32]string{1835: "SoulShots", 2509: "SpiritShot"} {
		g.defs[id] = itemDef{slot: -1, grade: "NONE", price: 2, handler: handler, shotSkill: 2039, shotLevel: 1, stackable: true}
	}
	for id := int32(1864); id <= 1869; id++ {
		g.defs[id] = itemDef{slot: -1, stackable: true, price: 100, weight: 1}
	}
}

func verifyRaidKitStorage(t *testing.T, w *worldTrio, now time.Time, guards int) {
	t.Helper()
	for _, s := range w.members {
		if err := s.autoCollect(now); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range w.members {
		if err := s.syncPartyLoot(); err != nil {
			t.Fatal(err)
		}
		if err := s.loadBags(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(s.bag(), func(v held) bool { return v.ItemID == 1 && v.EquippedSlot == 7 }) {
			t.Fatal("missing equipped weapon", s.user)
		}
	}
	for _, first := range []int32{1864, 1867} {
		var qty, items, recipients int
		err := w.g.db.QueryRowContext(t.Context(), `SELECT coalesce(sum(quantity),0),count(DISTINCT item_id),count(DISTINCT character_id)
		FROM interlude_items WHERE item_id BETWEEN $1 AND $2`, first, first+2).Scan(&qty, &items, &recipients)
		expected := 3
		if first == 1864 && guards == 2 {
			expected = 6
		}
		if err != nil || qty != expected || items != 3 || recipients != 3 && (expected != 6 || recipients != 6) {
			t.Fatal("raid drops", first, qty, items, recipients, err)
		}
		var winners int
		for _, s := range w.members {
			if s.count(first)+s.count(first+1)+s.count(first+2) == int32(expected/recipients) {
				winners++
			}
		}
		if winners != recipients {
			t.Fatal("unexpected recipient", first, winners)
		}
	}
	t.Log("weapons equipped, drops and recipients verified for boss and guards")
}

func testClanFundStorage(t *testing.T, w *worldTrio, guest *play, now time.Time) {
	t.Helper()
	if os.Getenv("TEST_TRIO_CLAN_ROLES") == "1" {
		testClanRolesStorage(t, w, now)
		return
	}
	t.Setenv(clanBudgetFlag, os.Getenv("TEST_TRIO_CLAN_BUDGET"))
	if os.Getenv("TEST_TRIO_CLAN_CREW") == "1" {
		now = testClanCrewStorage(t, w, guest, now)
	}
	p := w.parties[0]
	lead, member := p.members[0], p.members[1]
	if got, err := w.tryBartzClanRecruit(now); err != nil || got != p || member.actor.clan.id != lead.actor.id || member.actor.clan.leader {
		t.Fatal("bot admission", err, member.actor.clan)
	}
	n := &npc{id: 810021, point: position(member.selected), data: &npcData{ID: 30140, Type: "Warehouse", pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_DepositC" msg="1039">Deposit</a></body></html>`}}}
	n.x += 100
	member.visible = map[int32]*npc{n.id: n}
	t.Setenv(clanGuardFlag, os.Getenv("TEST_TRIO_CLAN_GUARD"))
	if os.Getenv("TEST_TRIO_CLAN_GUARD") == "1" {
		checkClanFundGuard(t, w, member, guest, now)
		now = now.Add(6 * time.Second)
	}
	wantDeposit, wantWallet := 27323, int32(72647)
	if os.Getenv("TEST_TRIO_CLAN_BUDGET") == "1" {
		// 100000 minus 18000 living reserve, 30 fee and 5400 for level 20.
		wantDeposit, wantWallet = 12761, 87209
		checkStaleClanBudget(t, lead, member, n, now)
	}
	t.Setenv(clanBotsOnlyFlag, os.Getenv("TEST_TRIO_CLAN_BOTS_ONLY"))
	if os.Getenv("TEST_TRIO_CLAN_BOTS_ONLY") == "1" {
		checkClanBotsOnlyStorage(t, w, member, guest, now)
		now = now.Add(16 * time.Second)
	}
	// Fail the warehouse insert after debiting the donor's bag. Sequence
	// increments survive rollback and prove the test reached the write.
	if _, err := w.g.db.ExecContext(t.Context(), `CREATE SEQUENCE fund_attempt;
	CREATE FUNCTION reject_deposit() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
	IF nextval('fund_attempt')=1 THEN RAISE EXCEPTION 'test deposit rollback'; END IF;
	RETURN NEW;
	END $$;
	CREATE TRIGGER test_fund_rollback BEFORE INSERT ON interlude_warehouse_items
	FOR EACH ROW EXECUTE FUNCTION reject_deposit()`); err != nil {
		t.Fatal(err)
	}
	if got, err := w.tryBartzClanFund(now.Add(time.Second)); err == nil || got != nil {
		t.Fatal("expected warehouse failure", err)
	}
	var paid int
	var attempted bool
	if err := w.g.db.QueryRowContext(t.Context(), `SELECT is_called,(SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=57) FROM fund_attempt`, member.actor.id).Scan(&attempted, &paid); err != nil || !attempted || paid != 100000 || member.count(57) != 100000 {
		t.Fatal("partial deposit or fee", attempted, paid, member.count(57), err)
	}
	if got, err := w.tryBartzClanFund(now.Add(20 * time.Second)); err != nil || got != p {
		t.Fatal("deposit", err, member.count(57))
	}
	if got, err := w.tryBartzClanFund(now.Add(5 * time.Minute)); err != nil || got != nil {
		t.Fatal("duplicate deposit", err)
	}
	if err := member.loadBags(t.Context()); err != nil {
		t.Fatal(err)
	}
	var count, balance, outsiders int
	err := w.g.db.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM interlude_members WHERE clan=$1),
	(SELECT coalesce(sum(quantity),0) FROM interlude_warehouse_items WHERE clan_id=$1 AND item_id=57),
	(SELECT count(*) FROM interlude_members WHERE member=$2)`, lead.actor.id, guest.actor.id).Scan(&count, &balance, &outsiders)
	if err != nil || count != 2 || balance != wantDeposit || member.count(57) != wantWallet || outsiders != 0 || guest.actor.clan.id != 0 {
		t.Fatal("clan balances", err, count, balance, member.count(57), outsiders)
	}
	t.Logf("one bot admitted, player excluded, rollback verified, deposit %d, wallet %d, fee 30, no repeat", balance, member.count(57))
}
