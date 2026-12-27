package population

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"slices"
	"testing"
)

func TestSiegeReference(t *testing.T) {
	f, err := os.ReadFile("testdata/siege.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	dec := json.NewDecoder(bytes.NewReader(f))
	count, accepted := 0, 0
	for {
		var row struct {
			ID, Price, Rate, Tax, Local, Tribute int64
			Members                              []SiegeMember
			Plan                                 *SiegeRoster
		}
		if err := dec.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		count++
		c := SiegeCastle{ID: row.ID, End: 7200000, Routes: []SiegeRoute{{OuterHP: 500000, SealSeconds: 180}}}
		r, ok := c.roster(SiegeClan{Members: row.Members, Leader: 1, BRank: 3})
		p := row.Plan
		if ok != (p != nil) {
			t.Fatalf("row %d admission %v", count, ok)
		}
		if ok {
			accepted++
			if !slices.EqualFunc(r.Parties, p.Parties, slices.Equal[[]int64]) || !slices.Equal(r.Reserve, p.Reserve) || !slices.Equal(r.Engineers, p.Engineers) || !slices.Equal(r.Reinforcements, p.Reinforcements) {
				t.Fatalf("row %d %+v want %+v", count, r, p)
			}
		}
		income := CastleFinance{Castle: 1, Owner: 1, Tax: row.Rate}.Income(row.Price, CastleFinance{Castle: 5, Owner: 2, Tax: 15})
		if income != (CastleIncome{row.Tax, row.Local, row.Tribute}) {
			t.Fatalf("row %d tax %+v", count, income)
		}
	}
	if count != 72 || accepted == 0 || accepted == count {
		t.Fatal(count, accepted)
	}
	t.Log(count, accepted)
}

func siegeExample() (SiegeClan, SiegeCastle) {
	s := SiegeClan{ID: 7, Alliance: 11, Leader: 1, Autonomous: true, Level: 4, BRank: 3, Enemies: map[int64]bool{9: true}}
	for i := range 27 {
		s.Members = append(s.Members, SiegeMember{ID: int64(i + 1), Bot: true, Level: 65, Weapon: 3, Expertise: 3, Armor: []int{3, 3, 3, 3}, Tank: i == 1, Taunt: i == 1, Heal: i == 2, Healer: i == 2, Buff: i%9 == 0, CanBuff: i%9 == 0})
	}
	c := SiegeCastle{ID: 1, Profile: true, Start: 2880 * siegeMinute, End: 3000 * siegeMinute, ApplicationLead: 1440 * siegeMinute, Routes: []SiegeRoute{{OuterHP: 500000}}}
	return s, c
}

func TestSiegeCampaign(t *testing.T) {
	s, c := siegeExample()
	s.Members[3].EngineSkill = 299
	s.Members[3].Stock = SiegeStock{CanShop: true, SummonItem: 100, SummonCount: 2, UpkeepItem: 100, UpkeepPerStep: 3, Steps: 2, Held: map[int]int{100: 3}}
	enemy := c
	enemy.ID = 2
	enemy.Owner = 9
	allied := c
	allied.Owner = 8
	allied.OwnerAlliance = 11
	if o, ok := s.Enlist([]SiegeCastle{allied, enemy}, 0); !ok || o.Castle != 2 {
		t.Fatal(o)
	}
	o, ok := s.Enlist([]SiegeCastle{enemy, c}, 0)
	if !ok || o.Castle != 1 {
		t.Fatal(o)
	}
	for _, at := range []int64{-1, c.Start - c.ApplicationLead} {
		if _, ok := s.Enlist([]SiegeCastle{c}, at); ok {
			t.Fatal("window")
		}
	}
	c.Registered = map[int64]bool{7: true}
	field := SiegeField{}
	decide := func(minutes int64) SiegeDecision { return o.Advance(c, s, field, c.Start+minutes*siegeMinute) }
	if decide(-121).Phase != "wait" {
		t.Fatal("early")
	}
	needs := decide(-120).Needs
	if !slices.ContainsFunc(needs, func(n SiegeNeed) bool { return n.Member == 1 && n.Item == 2131 && n.Missing == 300 }) {
		t.Fatal("flag")
	}
	d := decide(-20)
	if d.Phase != "assemble" || len(d.Needs) != 1 || d.Needs[0].Missing != 13 || d.Posts[4].Kind != "" {
		t.Fatal(d)
	}
	if d = decide(-3); len(d.Needs) > 0 || d.Posts[4].Kind != "engineer" || d.Posts[1].Kind != "seal" {
		t.Fatal(d)
	}
	c.Battle = true
	field.RallyDeadline = c.Start + 11*siegeMinute
	if decide(10).Phase != "battle" || decide(11).Phase != "withdraw" {
		t.Fatal("grace")
	}
	field.FlagPlaced = true
	if decide(11).Phase != "battle" || decide(120).Phase != "withdraw" {
		t.Fatal("end")
	}
	c.Owner = s.ID
	if decide(12).Phase != "withdraw" {
		t.Fatal("takeover")
	}
}

func TestSiegeGarrison(t *testing.T) {
	s, c := siegeExample()
	c.Owner = s.ID
	c.OwnerAlliance = s.Alliance
	c.HasAttackers = true
	a := s
	a.ID = 8
	a.Members = []SiegeMember{{ID: 40, Bot: true}}
	a.Leader = 40
	clans := []SiegeClan{s, a, a}
	if len(c.Garrison(clans, c.Start)) != 1 {
		t.Fatal("unregistered ally")
	}
	c.Defenders = map[int64]bool{8: true}
	orders := c.Garrison(clans, c.Start)
	if len(orders) != 2 || len(orders[1].Parties) != 1 {
		t.Fatal(orders)
	}
	f := SiegeField{InnerGate: true, LiveTower: true}
	if f.DefensePost(1, 3, false).Kind != "crystal" || f.DefensePost(0, 1, false).Kind != "inner_gate" {
		t.Fatal("posts")
	}
	f.OuterOpen = true
	f.Halls = []int64{1, 2}
	f.Unsealed = []int64{2}
	f.Exposed = []int64{1, 2}
	if orders[1].Advance(c, a, f, c.Start).Posts[40].Artifact != 2 {
		t.Fatal("hall")
	}
	a.Alliance = 0
	if orders[1].Advance(c, a, f, c.Start).Phase != "withdraw" {
		t.Fatal("lost alliance")
	}
}

func TestSiegeReadiness(t *testing.T) {
	s, c := siegeExample()
	c.Pressure = RoutePressure([]SiegeGuard{{70, false, []float64{950, 951}}, {56, true, nil}, {56, false, []float64{951}}})
	c.ID = 3
	c.Dion = SiegePressure{3, 2}
	if c.required() != 27 {
		t.Fatal(c.Pressure)
	}
	c.End = c.Start + 1000
	if _, ok := s.Enlist([]SiegeCastle{c}, 0); ok {
		t.Fatal("impossible breach")
	}
	s.Members[4].EngineSkill = 13
	if _, ok := s.Enlist([]SiegeCastle{c}, 0); !ok {
		t.Fatal("engine")
	}
	s.Members[4].Bot = false
	if _, ok := s.Enlist([]SiegeCastle{c}, 0); ok {
		t.Fatal("mixed clan")
	}
}

func TestSiegeTreasury(t *testing.T) {
	f := CastleFinance{Castle: 1, Owner: 7, Treasury: 20000}
	f, n := f.Settle(1, 0, true)
	if n != 0 || f.Tax != 15 {
		t.Fatal(f)
	}
	f.Battle = true
	if _, n = f.Settle(f.SettleAt, 0, true); n != 0 {
		t.Fatal("active")
	}
	f.Battle = false
	at := f.SettleAt
	f, n = f.Settle(at, math.MaxInt32-100, true)
	if n != 100 || f.Treasury != 19900 {
		t.Fatal(f)
	}
	if _, n = f.Settle(at, 0, true); n != 0 {
		t.Fatal("repeat")
	}
	f, n = f.Settle(f.SettleAt, 0, true)
	if f.Treasury != 10000 || n != 9900 {
		t.Fatal(f)
	}
	f.Owner = 8
	f.Treasury = 30000
	if _, n = f.Settle(at, 0, true); n != 0 {
		t.Fatal("owner")
	}
}

func TestSiegeRefresh(t *testing.T) {
	s, c := siegeExample()
	s.Members[3].EngineSkill = 13
	o, ok := s.Enlist([]SiegeCastle{c}, 0)
	if !ok {
		t.Fatal("registration")
	}
	s.Members[3] = SiegeMember{ID: 80, Bot: true, BotAccount: true}
	fresh := o.Refresh(s)
	ids := slices.Concat(fresh.Parties...)
	if len(ids) != 27 || slices.Contains(ids, 4) || !slices.Contains(ids, 80) || len(fresh.Engineers) != 0 || len(o.Engineers) != 1 {
		t.Fatal(fresh)
	}
	o.FixedRoster = true
	if len(slices.Concat(o.Refresh(s).Parties...)) != 26 {
		t.Fatal("fixed roster")
	}
}
