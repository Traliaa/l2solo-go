package interlude

import (
	"testing"
	"time"
)

func clanLedgerFixture(t *testing.T) (*worldTrio, *bartzSupplyMove, bag) {
	t.Helper()
	t.Setenv(clanLedgerFlag, "1")
	w, m, stored := clanSupplyFixture(t)
	m.ledger = true
	b := m.mate
	w.g.defs[1] = itemDef{slot: 7, ss: 2, sps: 1}
	weapon := peerPiece(b, 1, 700, 1)
	weapon.EquippedSlot = 7
	b.bags[b.actor.id] = append(b.bag(), weapon)
	for _, id := range []int32{1835, 2509, 17} {
		d := itemDef{slot: -1, stackable: true, weight: 1}
		switch id {
		case 1835:
			d.handler, d.shotSkill = "SoulShots", 2039
		case 2509:
			d.handler, d.shotSkill = "SpiritShot", 2061
		case 17:
			d.arrow = true
		}
		w.g.defs[id] = d
		stored = append(stored, peerPiece(m.lead, id, 1000+id, 300))
	}
	return w, m, stored
}

func TestBartzClanLedgerCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int32
	}{
		{"fighter", 1835}, {"caster", 2509}, {"bow", 17}, {"blessed", 1060}, {"grade", 1060}, {"unknown", 1060}, {"fishing", 1060}, {"unarmed", 1060}, {"loaded", 1060}, {"old stock", 1060}, {"equipped", 1835}, {"D SS", 1463}, {"D SpS", 2510}, {"D arrow", 1341}, {"overgrade", 1060},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m, stored := clanLedgerFixture(t)
			b := m.mate
			weapon := &b.bag()[1].def
			if tc.name == "caster" || tc.name == "blessed" || tc.name == "D SpS" {
				b.selected.ClassID = 12
				w.g.classes[12] = w.g.classes[5]
			}
			switch tc.name {
			case "bow":
				weapon.bow = true
			case "blessed":
				d := w.g.defs[2509]
				d.handler = "BlessedSpiritShot"
				w.g.defs[2509] = d
			case "grade":
				weapon.grade = "D"
			case "unknown":
				weapon.grade = "R"
			case "fishing":
				weapon.nonCombatRod = true
			case "unarmed":
				b.bag()[1].EquippedSlot = -1
			case "loaded":
				b.shots.loaded[1] = 1835
			case "old stock":
				b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1835, 200, 1))
			case "equipped":
				weapon.bow = true
				arrow := peerPiece(b, 17, 200, 1)
				arrow.EquippedSlot = 8
				b.bags[b.actor.id] = append(b.bag(), arrow)
			case "D SS", "D SpS", "D arrow", "overgrade":
				id, base := tc.want, int32(1835)
				weapon.grade = "D"
				if id == 2510 {
					base = 2509
				}
				if id == 1341 {
					base, weapon.bow = 17, true
				}
				if tc.name == "overgrade" {
					id, weapon.grade = 1464, "C"
				}
				d := w.g.defs[base]
				d.grade = weapon.grade
				w.g.defs[id] = d
				stored = append(stored, peerPiece(m.lead, id, 900, 300))
			}
			if got := m.chooseSupply(stored); got != tc.want {
				t.Fatal(got, tc.want)
			}
			m.item = tc.want
			_, amount, err := m.withdrawPlan(stored)
			_, limit := supplyBounds(tc.want)
			if err != nil || amount != limit {
				t.Fatal("withdraw", amount, err)
			}
		})
	}
}

func TestBartzClanLedgerReserve(t *testing.T) {
	_, m, stored := clanLedgerFixture(t)
	m.item = 1835
	stored[1].Quantity = 53
	left, amount, err := m.withdrawPlan(stored)
	if err != nil || amount != 2 || left[1].Quantity != 51 {
		t.Fatal("whole charge", amount, err)
	}
	stored[1].Quantity = 51
	if _, _, err = m.withdrawPlan(stored); err == nil {
		t.Fatal("partial charge")
	}
	b := m.mate
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 706, 1))
	m.item = 1060
	if _, _, err = m.withdrawPlan(stored); err == nil {
		t.Fatal("old stack")
	}
	m.ledger = false
	if _, amount, err = m.withdrawPlan(stored); err != nil || amount != 19 {
		t.Fatal("legacy top-up", err)
	}
}

func TestBartzClanLedgerReceipt(t *testing.T) {
	w, m, stored := clanLedgerFixture(t)
	b, l, p := m.mate, m.lead, m.party
	m.item = 1835
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, m.item, 801, 78))
	r := clanLedgerRow{leader: l.actor.id, object: 801, item: m.item, issued: 100, owner: b.user, clan: l.actor.clan.name, members: p.supplyMembers(), owners: p.supplyOwners(), at: m.now}
	w.clanPlans = bartzClanPlans{}
	if !r.active(m.now) || r.surplus(m) != 0 {
		t.Fatal("early")
	}
	m.now = m.now.Add(5 * time.Minute)
	m.back = r.surplus(m)
	if m.back != 28 {
		t.Fatal("eligibility after restart", m.back)
	}
	from, to, err := m.depositPlan(stored)
	if err != nil || from[0].Quantity != 49970 || from[2].Quantity != 50 || to[1].Quantity != 328 {
		t.Fatal("fee and balance", err)
	}
	for _, change := range []string{"owner", "leader", "clan", "identity", "member", "object", "initial", "returned", "item", "age", "replenished"} {
		t.Run(change, func(t *testing.T) {
			invalid := r
			switch change {
			case "owner":
				invalid.owner = "other"
			case "leader":
				invalid.leader++
			case "clan":
				invalid.clan = "Other"
			case "identity":
				invalid.owners[2] = "other"
			case "member":
				invalid.members[2]++
			case "object":
				invalid.object++
			case "initial":
				invalid.initial = 1
			case "returned":
				invalid.returned = 1
			case "item":
				invalid.item = 17
			case "age":
				invalid.at = m.now.Add(-30 * time.Minute)
			case "replenished":
				invalid.issued = 77
			}
			if invalid.surplus(m) != 0 {
				t.Fatal("invalid eligibility")
			}
		})
	}
}

func TestBartzClanLedgerIndependentFlags(t *testing.T) {
	w, m, _ := clanLedgerFixture(t)
	if ok, err := m.lead.bartzWarehouseMenu(m.keeper, m.action, m.now); !ok || err != nil || !m.ready(w) {
		t.Fatal("keeper", err)
	}
	for _, flag := range []string{clanLedgerFlag, clanSupplyFlag} {
		t.Setenv(flag, "")
		if m.ready(w) {
			t.Fatal(flag)
		}
		t.Setenv(flag, "1")
	}
	w.g.server.ID = 2
	if m.ready(w) {
		t.Fatal("other world")
	}
}
