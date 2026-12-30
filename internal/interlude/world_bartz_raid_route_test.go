package interlude

import (
	"testing"
	"time"
)

func routeHunters(t *testing.T) (*worldTrio, *raidParty, *npc, bartzSeat) {
	t.Helper()
	w, b := raidTravelWorld(t, 1, -6500)
	w.g.defs = itemDefs{57: {slot: -1, stackable: true}}
	b.boss.data.Level, b.guards[0].data.Level = 41, 41
	gate := addRaidGateFixture(w.g, position(w.members[0].selected))
	for _, s := range w.members {
		c := w.g.classes[s.selected.ClassID]
		c.curve = &experienceData{Max: 43, ToLevel: make([]int64, 44)}
		for i := 1; i <= 43; i++ {
			c.curve.ToLevel[i] = int64(i)
			c.gains[i] = levelGain{HP: 100, MP: 100}
		}
		w.g.classes[s.selected.ClassID] = c
		s.selected.Xp = 41
		s.bags = map[int32]bag{s.actor.id: {peerPiece(s, 57, s.actor.id+1000, 100000)}}
		s.visible[gate.id] = gate
	}
	w.beginHunts()
	seat, ok := w.massSeat(w.parties[0], time.Now())
	if !ok {
		t.Fatal("unready trio")
	}
	return w, b, gate, seat
}

func TestBartzRaidRouteAdmission(t *testing.T) {
	for _, mode := range []string{"paid", "price", "reserve", "free", "menu", "template", "hidden", "range", "wrong item", "wrong level", "bad floor", "too far", "danger", "trade", "local", "qa", "foreign", "planned", "already attempted"} {
		t.Run(mode, func(t *testing.T) {
			w, b, n, seat := routeHunters(t)
			m := seat.raid.medic
			d := &w.g.gates[n.data.ID][0]
			switch mode {
			case "price":
				d.Fee = 10001
			case "reserve":
				m.bag()[0].Quantity = 15999
			case "free":
				m.selected.Xp = 40
			case "menu":
				n.data.pages = nil
			case "template":
				w.g.gateHTML = ""
			case "hidden":
				delete(m.visible, n.id)
			case "range":
				m.selected.PosX += 100
			case "wrong item":
				d.Item = 5575
			case "wrong level":
				d.Min = 42
			case "bad floor":
				d.Z += 300
			case "too far":
				d.X += 1000
			case "danger":
				w.g.damageArea = &damageArea{territory: territory{Min: d.Z - 10, Max: d.Z + 10, Nodes: []xy{{d.X - 10, d.Y - 10}, {d.X + 10, d.Y - 10}, {d.X + 10, d.Y + 10}, {d.X - 10, d.Y + 10}}}}
			case "trade":
				w.peerTrade.pending = &peerTransfer{seller: m}
			case "local":
				m.localMapBot = true
			case "qa":
				m.qaPilot = true
			case "foreign":
				b.boss.damage = map[*participant]int64{{id: 99}: 1}
			case "planned":
				w.claims[b.boss] = &huntingParty{}
			case "already attempted":
				seat.party.raid.routeBoss = b.boss
			}
			before := m.count(57)
			offer := w.raidRoute(seat, []*npc{b.boss}, time.Now())
			if (offer != nil) != (mode == "paid") || m.count(57) != before || m.target != 0 {
				t.Fatal("gate preflight", offer != nil)
			}
		})
	}
}

func TestBartzRaidRouteRefresh(t *testing.T) {
	w, b, n, seat := routeHunters(t)
	now := time.Now()
	d := w.g.gates[n.data.ID][0]
	d.Fee = 600
	w.g.gates[n.data.ID] = append(w.g.gates[n.data.ID], d)
	l := w.raidRoute(seat, []*npc{b.boss}, now)
	if l == nil || l.index != 1 {
		t.Fatal("missed cheaper fare")
	}
	w.g.gates[n.data.ID][1].Fee = 700
	if l.preflight(w, now) {
		t.Fatal("accepted changed route")
	}
	w.g.gates[n.data.ID][1] = d
	seat.raid.tank.bag()[0].Quantity = 15000
	if l.preflight(w, now) {
		t.Fatal("would spend personal reserve")
	}
}
