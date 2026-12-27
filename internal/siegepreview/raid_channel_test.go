package siegepreview

import (
	"encoding/json"
	"testing"
)

func TestRaidChannel(t *testing.T) {
	w, tr := raidScene()
	s := w.Squads[7]
	order := w.Battle.Orders[7]
	for i := range 33 {
		if i%9 == 0 {
			order.Parties = append(order.Parties, nil)
		}
		m := s.Clan.Members[3]
		m.ID = int64(16 + i)
		u := *s.Units[10]
		u.Shots = map[int]int{1835: 1000}
		s.Units[m.ID] = &u
		s.Clan.Members = append(s.Clan.Members, m)
		j := len(order.Parties) - 1
		order.Parties[j] = append(order.Parties[j], m.ID)
	}
	w.Battle.Orders[7] = order
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	p := w.Raids[7]
	if len(p.Members) != 9 || e.byID[16].raid != nil {
		t.Fatal("unnecessary helpers", p)
	}
	tr.boss.regen = map[int]float64{10001: p.Review.DPS}
	w.Raids[7] = &RaidPlan{}
	e, err = w.encounter(2000, tr)
	if err != nil {
		t.Fatal(err)
	}
	p = w.Raids[7]
	groups := p.Groups()
	if len(p.Members) != 40 || len(groups) != 5 || len(groups[4]) != 4 || len(p.Review.Stock) != 38 {
		t.Fatal(p)
	}
	if e.byID[7].party(e.byID[16]) || !e.byID[16].party(e.byID[24]) || e.byID[24].party(e.byID[25]) {
		t.Fatal("party boundaries")
	}
	e.raidOrders()
	boss := e.byID[-bossSlot(10001)]
	if p.Command(16, "focus", boss.id) || !p.Command(7, "focus", boss.id) || e.raidTarget(e.byID[16]) != boss {
		t.Fatal("focus", p.Channel)
	}
	if !p.Command(7, "focus", -999) || e.raidTarget(e.byID[16]) == boss || p.Channel.Order != "auto" {
		t.Fatal("foreign target", p.Channel)
	}
	if !p.Command(7, "auto", 0) || e.raidTarget(e.byID[16]) == boss {
		t.Fatal("auto")
	}
	e.byID[16].Actor.Alive = false
	e.byID[17].Actor.Alive = false
	e.raidOrders()
	if p.Stage != "fight" {
		t.Fatal("helper casualties", p)
	}
	if !p.Command(7, "withdraw", 0) {
		t.Fatal(p.Channel)
	}
	e.raidOrders()
	if p.Stage != "withdraw" {
		t.Fatal(p.Stage)
	}
}

func TestRaidInvalidChannel(t *testing.T) {
	w, tr := raidScene()
	p := w.Raids[7]
	p.Members = []int64{7, 8, 9, 10, 11, 12, 13, 14, 15, 7}
	if _, err := w.encounter(1000, tr); err != nil || p.Stage != "failed" || p.Review.Reason != "raid_composition" {
		t.Fatal(p, err)
	}
}

func TestRaidZone(t *testing.T) {
	w, tr := raidScene()
	tr.boss.hours = map[int][2]int{10001: {36, 17}}
	other, _ := raidScene()
	s := other.Squads[7]
	s.Clan.ID = 8
	s.Clan.Leader = 107
	o := other.Battle.Orders[7]
	o.Clan = 8
	o.Leader = 107
	for i, m := range s.Clan.Members {
		u := s.Units[m.ID]
		delete(s.Units, m.ID)
		m.ID += 100
		s.Units[m.ID] = u
		s.Clan.Members[i] = m
		o.Parties[0][i] = m.ID
		u.Actor.Position.X = 99
	}
	w.Squads[8] = s
	w.Battle.Orders[8] = o
	w.Raids[8] = &RaidPlan{}
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	slot := bossSlot(10001)
	g := w.Guards[slot]
	b := e.byID[-slot]
	if g.Raid.Zone.Clan != 8 || w.Raids[7].Stage != "waiting" {
		t.Fatal(g.Raid.Zone, w.Raids)
	}
	rival := e.byID[7]
	e.damage(blow{rival, b, 500}, "hit")
	e.raidImpact(b, rival, Skill{ID: 4182, Level: 2, Effect: "poison", BaseChance: 100, Radius: 200, Duration: 30000})
	if b.HP != 1000 || rival.has("poison") || !e.byID[107].has("poison") || e.zoneAccess(rival, e.byID[-g.Roam.Children[0]]) {
		t.Fatal("zone isolation")
	}
	e.damage(blow{e.byID[107], b, 800}, "hit")
	if !w.Raids[8].Command(107, "withdraw", 0) {
		t.Fatal("withdraw")
	}
	e.raidOrders()
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved World
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	e, err = saved.encounter(15999, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	if saved.Raids[7].Stage != "waiting" {
		t.Fatal("early release")
	}
	e.at = 16000
	e.raidOrders()
	g = saved.Guards[slot]
	if g.Raid.Zone.Clan != 7 || len(g.Raid.Damage) != 0 || g.Unit.HP != 200 {
		t.Fatal("handover", g.Raid)
	}
	e.damage(blow{e.byID[7], e.byID[-slot], 200}, "hit")
	if saved.Raids[7].Stage != "won" || saved.Raids[8].Stage == "won" || g.Raid.Zone.Clan != 0 {
		t.Fatal("winner", saved.Raids)
	}
}
