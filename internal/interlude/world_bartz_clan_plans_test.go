package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func clanPlanFixture(t *testing.T) (*worldTrio, *huntingParty, *play) {
	t.Helper()
	w, p, l, _ := clanRecruitFixture(t)
	for _, s := range p.members {
		s.bags = map[int32]bag{}
		if s != l {
			s.actor.clan = clanRecord{id: l.actor.id, name: "Wolf", rank: 1}
		}
	}
	p.home = position(l.selected)
	return w, p, l
}

func TestBartzClanPlanMembership(t *testing.T) {
	w, p, l := clanPlanFixture(t)
	var rows []storage.ClanRosterRow
	for _, s := range p.members {
		rows = append(rows, storage.ClanRosterRow{ObjectID: s.actor.id, Name: s.selected.Name, ClassID: s.selected.ClassID, ClanName: "Wolf", Leader: l.actor.id, Rank: 1})
	}
	if !p.clanTeam(l) || !p.matchesClanRoster(l, rows) || p.matchesClanRoster(l, rows[:2]) || p.matchesClanRoster(l, append(rows, storage.ClanRosterRow{ObjectID: 900})) {
		t.Fatal("clan roster size")
	}
	rows[1].ObjectID = 900
	if p.matchesClanRoster(l, rows) {
		t.Fatal("outsider")
	}
	p.members[2].qaPilot = true
	if p.clanTeam(l) {
		t.Fatal("QA member")
	}
	for _, flag := range []string{clanGearFlag, clanTreasuryFlag, clanExpeditionFlag} {
		t.Setenv(flag, "")
		if w.bartzClanWorkEnabled(flag) {
			t.Fatal(flag)
		}
		t.Setenv(flag, "1")
		w.g.server.ID = 2
		if w.bartzClanWorkEnabled(flag) {
			t.Fatal("foreign world", flag)
		}
		w.g.server.ID = 1
	}
}

func TestBartzClanTreasuryServices(t *testing.T) {
	w, p, l := clanPlanFixture(t)
	now := time.Now()
	keeper := &npc{id: 71, data: &npcData{Type: "Warehouse", ID: 30140, pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_WithdrawC">Withdraw</a></body></html>`}}, point: position(l.selected)}
	master := &npc{id: 72, data: &npcData{Type: "VillageMasterFighter", ID: 30109, pages: map[int]string{0: "<html><body></body></html>"}}, point: position(l.selected)}
	l.visible[71], l.visible[72] = keeper, master
	if ok, err := l.bartzWarehouseMenu(keeper, "WithdrawC", now); !ok || err != nil {
		t.Fatal("withdraw action", err)
	}
	if owner, err := l.warehouseAccess(keeper, true, true); owner != l.actor.id || err != nil {
		t.Fatal("withdraw access", err)
	}
	if err := l.visitCourse(master, dialog(master.data.ID), now); err != nil || !hasBypass(l.page, "ClanRaise 1") {
		t.Fatal("rank action", err, l.page)
	}
	if w.bartzClanParty(p, now, false) != l || l.bartzClanMaster() != master || l.bartzFundKeeper() != keeper {
		t.Fatal("eligibility after both visits")
	}
	keeper.x += 251
	if l.bartzFundKeeper() != nil {
		t.Fatal("remote keeper")
	}
}

func TestBartzClanTreasuryLimits(t *testing.T) {
	w, _, l := clanPlanFixture(t)
	w.g.defs = itemDefs{57: {slot: -1, stackable: true}}
	l.selected.Sp = 100000
	l.bags[l.actor.id] = bag{peerPiece(l, 57, 300, 2418000)}
	stored := bag{peerPiece(l, 57, 500, 150000)}
	need := l.clanShortfall()
	left, err := l.planClanPayment(stored, need)
	if err != nil || need != 100000 || len(left) != 1 || left[0].Quantity != 50000 || stored[0].Quantity != 150000 || l.count(57) != 2418000 {
		t.Fatal("rank 2", need, left, err)
	}
	stored[0].Quantity--
	if _, err = l.planClanPayment(stored, need); err == nil {
		t.Fatal("reserve")
	}
	for _, tc := range []struct{ cash, want int32 }{{2267999, 0}, {2268000, 250000}, {2518000, 0}} {
		l.bag()[0].Quantity = tc.cash
		if l.clanShortfall() != tc.want {
			t.Fatal(tc)
		}
	}
	l.bag()[0].Quantity = 2418000
	l.selected.Sp--
	if l.clanShortfall() != 0 {
		t.Fatal("no SP")
	}
	l.selected.Sp++
	l.actor.clan.rank = 2
	if l.clanShortfall() != 0 {
		t.Fatal("already raised")
	}
}

func TestBartzClanGearGift(t *testing.T) {
	w, p, l := clanPlanFixture(t)
	b := p.members[1]
	cls := w.g.classes[5]
	cls.maxLoad = 10000
	w.g.classes[5] = cls
	h := kitArmor(6, 80)
	h.mask, h.grade, h.price = 64, "NONE", 2000
	w.g.defs = itemDefs{6105: h}
	l.bags[l.actor.id] = bag{peerPiece(l, 6105, 14, 1), peerPiece(l, 6105, 15, 1)}
	l.peers = map[int32]knownPeer{b.actor.id: {actor: b.actor}}
	b.peers = map[int32]knownPeer{l.actor.id: {actor: l.actor}}
	now := time.Now()
	if got, v := w.clanGift(p, l, now); got != b || v.ObjectID != 15 {
		t.Fatal("missing helpful spare", v.ObjectID)
	}
	l.bag()[0].EnchantLevel = 1
	if got, _ := w.clanGift(p, l, now); got != nil {
		t.Fatal("no spare")
	}
	l.bag()[0].EnchantLevel = 0
	w.peerTrade.bought = map[[2]int32]time.Time{{b.actor.id, 6105}: now.Add(time.Minute)}
	if got, _ := w.clanGift(p, l, now); got != nil {
		t.Fatal("duplicate gift")
	}
	clear(w.peerTrade.bought)
	b.bags[b.actor.id] = bag{peerPiece(b, 6105, 17, 1)}
	b.bag()[0].EquippedSlot = 6
	if got, _ := w.clanGift(p, l, now); got != nil {
		t.Fatal("already equipped")
	}
}

func TestBartzClanExpeditionTarget(t *testing.T) {
	t.Setenv(clanExpeditionFlag, "1")
	w, p, l := clanPlanFixture(t)
	n := &npc{id: 74, data: &npcData{Type: "Monster", ID: 20004, Level: 20}, point: position(l.selected), hp: 100}
	n.data.Reward.XP = 500
	n.x += 100
	for _, s := range p.members {
		s.visible[n.id] = n
	}
	now := time.Now()
	if !w.clanObjective(p, n, now) {
		t.Fatal("free monster")
	}
	n.data.Level = 22
	if w.clanObjective(p, n, now) {
		t.Fatal("too strong")
	}
	n.data.Level = 20
	n.victim = &participant{id: 1000}
	if w.clanObjective(p, n, now) {
		t.Fatal("foreign battle")
	}
	n.victim = nil
	w.launchClanRun(p, l, n, now)
	if p.focus != n || w.claims[n] != p || w.clanObjective(p, n, now) {
		t.Fatal("claim")
	}
	w.cancelBartzClanExpedition(now)
	if p.focus != n {
		t.Fatal("cancelled valid run")
	}
	p.members[2].actor.clan = clanRecord{}
	w.cancelBartzClanExpedition(now)
	if p.focus != nil || w.claims[n] != nil || w.clanPlans.run != nil {
		t.Fatal("roster change")
	}
	w.launchClanRun(p, l, n, now)
	other := &npc{}
	p.focus = other
	w.cancelBartzClanExpedition(now.Add(time.Minute))
	if p.focus != other || w.claims[n] != nil {
		t.Fatal("overrode defense")
	}
}
