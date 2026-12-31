package interlude

import (
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func clanFundFixture(t *testing.T) (*worldTrio, *bartzClanPledge, []warehouseMove, bag) {
	t.Helper()
	t.Setenv(clanBudgetFlag, "")
	t.Setenv("L2SOLO_BARTZ_CLAN_FUND", "1")
	w, _, l, s := clanRecruitFixture(t)
	s.actor.clan = clanRecord{id: l.actor.id, name: "Wolf", rank: 1}
	n := &npc{id: 71, data: &npcData{Type: "Warehouse", ID: 30140, pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_DepositC">Deposit</a></body></html>`}}, point: position(s.selected)}
	n.x += 100
	s.visible[n.id] = n
	w.g.defs = itemDefs{57: {slot: -1, stackable: true}}
	v := held{InterludeItem: storage.InterludeItem{CharacterID: s.actor.id, ObjectID: 300, ItemID: 57, Quantity: 100000, EquippedSlot: -1}, def: w.g.defs[57]}
	s.bags = map[int32]bag{s.actor.id: {v}}
	f := &bartzClanPledge{l, s, n, s.actor.roster(), time.Now()}
	if s.bartzFundKeeper() != n {
		t.Fatal("keeper not visible")
	}
	if ok, err := s.bartzFundMenu(n, f.now); !ok || err != nil {
		t.Fatal("missing warehouse menu", err)
	}
	v.CharacterID = l.actor.id
	return w, f, []warehouseMove{{v.ObjectID, 27323}}, bag{v}
}

func TestBartzClanFundBudget(t *testing.T) {
	for _, tc := range []struct{ cash, level, want int32 }{
		{100000, 20, 27323}, {100000, 19, 0}, {18000, 20, 0}, {21029, 20, 0}, {21030, 20, 1000}, {31030, 40, 1000}, {2147483647, 80, bartzFundCap / 6},
	} {
		if got := bartzFundAmount(tc.cash, tc.level); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	stored := bag{{InterludeItem: storage.InterludeItem{ItemID: 57, Quantity: bartzFundCap - 1000}}, {InterludeItem: storage.InterludeItem{ItemID: 500, Quantity: 1000}}}
	if !bartzFundRoom(stored, 1000) || bartzFundRoom(stored, 1001) || bartzFundRoom(nil, 0) || bartzFundRoom(nil, bartzFundCap/6+1) {
		t.Fatal("treasury cap")
	}
}

func TestBartzClanFundPermit(t *testing.T) {
	for _, reason := range []string{"disabled", "second", "leader player", "donor player", "qa", "foreign account", "owner", "clan", "rank", "member lost", "roster changed", "changed quote", "another item", "multiple", "more", "less", "wrong stack", "stale wallet", "menu", "range", "wrong type", "detached", "personal", "withdraw"} {
		t.Run(reason, func(t *testing.T) {
			w, f, m, q := clanFundFixture(t)
			s, l := f.donor, f.leader
			if !f.permits(s, m, q) {
				t.Fatal("valid contribution rejected")
			}
			if err := s.warehouseTransfer(true, false, m, q); !errors.Is(err, errRefused) {
				t.Fatal("bot reached player transfer")
			}
			switch reason {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_CLAN_FUND", "")
			case "second":
				w.g.server.ID = 2
			case "leader player":
				l.worldBot = false
			case "donor player":
				s.worldBot = false
			case "qa":
				s.qaPilot = true
			case "foreign account":
				l.user = "normal"
				l.selected.OwnerName = l.user
				l.actor.owner = l.user
			case "owner":
				s.bag()[0].CharacterID = l.actor.id
			case "clan":
				s.actor.clan.id = 50
			case "rank":
				s.actor.clan.rank = 0
			case "member lost":
				s.actor.party.Store(nil)
			case "roster changed":
				s.actor.party.Store(&partyRoster{members: f.roster.members})
			case "changed quote":
				q[0].CharacterID = s.actor.id
			case "another item":
				q[0].ItemID = 100
			case "multiple":
				m = append(m, m[0])
			case "more":
				m[0].amount++
			case "less":
				m[0].amount--
			case "wrong stack":
				m[0].object++
			case "stale wallet":
				s.bag()[0].Quantity--
			case "menu":
				s.page = ""
			case "range":
				f.keeper.x += 151
			case "wrong type":
				f.keeper.data.Type = "Merchant"
			case "detached":
				delete(s.visible, f.keeper.id)
			case "personal", "withdraw":
				if err := s.applyWarehouseTransfer(reason == "withdraw", reason == "withdraw", m, q, f); !errors.Is(err, errRefused) {
					t.Fatal("permission reused for other transfer")
				}
				return
			}
			if f.permits(s, m, q) {
				t.Fatal("invalid contribution accepted")
			}
		})
	}
}

func TestBartzClanFundMenuAndCooldown(t *testing.T) {
	w, f, _, _ := clanFundFixture(t)
	s, n := f.donor, f.keeper
	n.data.pages[1] = n.data.pages[0]
	n.data.pages[0] = `<html><body><a action="bypass -h npc_%objectId%_Chat 1">Clan</a></body></html>`
	if ok, err := s.bartzFundMenu(n, f.now); err != nil || !ok {
		t.Fatal("missing linked deposit page", err)
	}
	n.data.pages[0] = `<html><body><a action="bypass -h npc_%objectId%_WithdrawC">Withdraw</a></body></html>`
	if ok, err := s.bartzFundMenu(n, f.now); err != nil || ok {
		t.Fatal("inferred unoffered deposit")
	}
	w.clanWork.paid = map[int32]time.Time{s.actor.id: f.now.Add(30 * time.Minute)}
	s.target = 0
	if p, err := w.tryBartzClanFund(f.now.Add(time.Minute)); p != nil || err != nil || s.target != 0 || s.count(57) != 100000 {
		t.Fatal("paid twice")
	}
}
