package interlude

import (
	"testing"
	"time"
)

func clanSupplyFixture(t *testing.T) (*worldTrio, *bartzSupplyMove, bag) {
	t.Helper()
	t.Setenv(clanSupplyFlag, "1")
	w, p, l := clanPlanFixture(t)
	b := p.members[1]
	cls := w.g.classes[5]
	cls.maxLoad = 10000
	w.g.classes[5] = cls
	w.g.defs = itemDefs{57: {slot: -1, stackable: true}, 1060: {slot: -1, stackable: true, price: 50, weight: 5, potion: &potionEffect{Power: 2}}}
	n := &npc{id: 71, data: &npcData{Type: "Warehouse", ID: 30140, pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_WithdrawC">Withdraw</a><a action="bypass -h npc_%objectId%_DepositC">Deposit</a></body></html>`}}, point: position(l.selected)}
	n.x += 100
	l.visible[n.id], b.visible[n.id] = n, n
	l.peers = map[int32]knownPeer{b.actor.id: {actor: b.actor}}
	b.peers = map[int32]knownPeer{l.actor.id: {actor: l.actor}}
	b.bags[b.actor.id] = bag{peerPiece(b, 57, 350, 50000)}
	m := &bartzSupplyMove{party: p, lead: l, mate: b, visitor: l, keeper: n, action: "WithdrawC", now: time.Now()}
	return w, m, bag{peerPiece(l, 1060, 500, 50)}
}

func TestBartzClanSupplyEligibility(t *testing.T) {
	for _, reason := range []string{"off", "world", "qa", "guest", "clan", "leader", "peer", "remote", "page", "rank", "enough", "cooldown"} {
		t.Run(reason, func(t *testing.T) {
			w, m, _ := clanSupplyFixture(t)
			l, b, n := m.lead, m.mate, m.keeper
			if ok, err := l.bartzWarehouseMenu(n, m.action, m.now); err != nil || !ok || !m.ready(w) {
				t.Fatal("withdraw action", err)
			}
			switch reason {
			case "off":
				t.Setenv(clanSupplyFlag, "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "guest":
				m.party.members[2].worldBot = false
			case "clan":
				m.party.members[2].actor.clan = clanRecord{}
			case "leader":
				l.actor.clan.leader = false
			case "peer":
				delete(l.peers, b.actor.id)
			case "remote":
				n.x += 200
			case "page":
				l.page = ""
			case "rank":
				l.actor.clan.rank = 0
			case "enough":
				b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 102, 5))
			case "cooldown":
				w.clanPlans.issued = map[int32]bartzClanIssue{b.actor.id: {until: m.now.Add(time.Minute)}}
			}
			if m.ready(w) {
				t.Fatal("accepted invalid request")
			}
		})
	}
}

func TestBartzClanSupplyLimits(t *testing.T) {
	_, m, stored := clanSupplyFixture(t)
	for _, tc := range []struct{ stock, own, amount int32 }{{50, 0, 20}, {50, 4, 16}, {50, 5, 0}, {21, 0, 11}, {11, 0, 1}, {10, 0, 0}} {
		b := m.mate
		b.bags[b.actor.id] = b.bag()[:1]
		if tc.own > 0 {
			b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 212, tc.own))
		}
		stored[0].Quantity = tc.stock
		left, amount, err := m.withdrawPlan(stored)
		if tc.amount == 0 {
			if err == nil {
				t.Fatal("unnecessary issue", tc)
			}
			continue
		}
		if err != nil || amount != tc.amount || left[0].Quantity != tc.stock-amount || stored[0].Quantity != tc.stock || b.count(1060) != tc.own {
			t.Fatal("supply plan", tc, amount, err)
		}
	}
}

func TestBartzClanSupplyProtection(t *testing.T) {
	for _, reason := range []string{"other", "split", "enchant", "weight", "slots", "leader load", "owner", "blocked"} {
		t.Run(reason, func(t *testing.T) {
			w, m, stored := clanSupplyFixture(t)
			b := m.mate
			switch reason {
			case "other":
				stored[0].ItemID = 57
			case "split":
				stored = append(stored, peerPiece(m.lead, 1060, 501, 50))
			case "enchant":
				stored[0].EnchantLevel = 1
			case "weight":
				b.bag()[0].def.weight = 1
			case "slots":
				for i := int32(1); i < 80; i++ {
					b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 4000+i, 600+i, 1))
				}
			case "leader load":
				h := peerPiece(m.lead, 57, 211, 10000)
				h.def.weight = 1
				m.lead.bags[m.lead.actor.id] = bag{h}
			case "owner":
				stored[0].CharacterID = b.actor.id
			case "blocked":
				d := w.g.defs[1060]
				d.noTrade = true
				w.g.defs[1060] = d
			}
			if _, _, err := m.withdrawPlan(stored); err == nil {
				t.Fatal(reason)
			}
		})
	}
}

func TestBartzClanSupplyReturn(t *testing.T) {
	w, m, stored := clanSupplyFixture(t)
	l, b, p := m.lead, m.mate, m.party
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 303, 18))
	record := bartzClanIssue{leader: l.actor.id, object: 303, issued: 20, after: 20, clan: l.actor.clan.name, members: p.supplyMembers(), check: m.now.Add(5 * time.Minute), until: m.now.Add(30 * time.Minute)}
	w.clanPlans.issued = map[int32]bartzClanIssue{b.actor.id: record}
	if s, _ := w.supplyMember(p, l, m.keeper, m.now); s != nil {
		t.Fatal("premature return")
	}
	m.now = record.check
	m.visitor, m.action, m.back = b, "DepositC", 8
	if ok, err := b.bartzWarehouseMenu(m.keeper, m.action, m.now); err != nil || !ok || !m.ready(w) {
		t.Fatal("deposit action", err)
	}
	from, to, err := m.depositPlan(stored)
	if err != nil || from[0].Quantity != 49970 || from[1].Quantity != 10 || to[0].Quantity != 58 || b.count(57) != 50000 || b.count(1060) != 18 || stored[0].Quantity != 50 {
		t.Fatal("return and fee", err)
	}
	for _, test := range []struct{ object, qty, cash int32 }{{303, 10, 50000}, {304, 18, 50000}, {303, 21, 50000}, {303, 18, 18029}} {
		b.bag()[1].ObjectID, b.bag()[1].Quantity, b.bag()[0].Quantity = test.object, test.qty, test.cash
		if s, _ := w.supplyMember(p, l, m.keeper, m.now); s != nil {
			t.Fatal(test)
		}
	}
	b.bag()[0].Quantity = 50000
	record.issued = 0
	w.clanPlans.issued[b.actor.id] = record
	if s, _ := w.supplyMember(p, l, m.keeper, m.now); s != nil {
		t.Fatal("duplicate return")
	}
}
