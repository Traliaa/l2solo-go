package population

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func TestEconomyReference(t *testing.T) {
	f, err := os.Open("testdata/economy.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	scan := bufio.NewScanner(f)
	n := 0
	for scan.Scan() {
		var x struct {
			ID, Nominal, Wallet, Available int64
			Item, Enchant, Level, Goal     int
			Rate, Roll, Money              float64
			V                              Valuation
			Point, Action, Gap             string
			Wishes                         []Wish
			Funded                         []string
			Covered                        bool
			Candidates                     []UpgradeItem
		}
		if err := json.Unmarshal(scan.Bytes(), &x); err != nil {
			t.Fatal(err)
		}
		n++
		l := Loot{Item: x.Item, Base: 1001, Enchant: x.Enchant, ShopPrice: 1300}
		r := dispositionRoll(x.ID, x.Item, x.Point)
		if r != x.Roll || l.nominal(x.ID, x.Rate) != x.Nominal || x.V.decide(4, 500, .001, r) != x.Action {
			t.Errorf("%d price %d roll %v action %s expected %d %v %s", n, l.nominal(x.ID, x.Rate), r, x.V.decide(4, 500, .001, r), x.Nominal, x.Roll, x.Action)
		}
		b := moneyQueue(x.Wishes, x.Wallet, 150, .001)
		var funded []string
		for _, w := range b.Queue {
			if w.Funded {
				funded = append(funded, w.Key)
			}
		}
		if b.Available != x.Available || b.Gap != x.Gap || b.MoneyPrice != x.Money || !slices.Equal(funded, x.Funded) {
			t.Errorf("%d queue %+v want %s %d %v", n, b, x.Gap, x.Available, x.Funded)
		}
		h := Hunter{ID: x.ID, Level: x.Level}
		gear := GearView{Candidates: x.Candidates}
		if x.Covered {
			gear.Owned = []UpgradeItem{{ID: 101, Slot: 7, Grade: 1}}
		}
		if got := h.upgrade(gear, nil); got.ID != x.Goal {
			t.Errorf("%d goal %d want %d", n, got.ID, x.Goal)
		}
	}
	if scan.Err() != nil || n != 48 {
		t.Fatal(n, scan.Err())
	}
}

func TestSavingsAndCraft(t *testing.T) {
	h := Hunter{ID: 11, Level: 21}
	s := Supplies{Bag: Inventory{80: 1, 81: 8, 82: 3, 83: 1, 84: 1, 1458: 4, 736: 1, 1540: 1, 1835: 1, 57: 90, 5789: 1}, Wallet: 90}
	g := UpgradeItem{ID: 100, Slot: 7, Grade: 1, Base: 190000, PAtk: 20, Effort: 4, Wish: Wish{Key: "sword", Price: 150, Priority: 1, ValueHours: .1}}
	e := EconomyView{Gear: GearView{Candidates: []UpgradeItem{g}}, Floor: .01, Recipes: map[int]Recipe{
		100: {1, Inventory{80: 4}}, 80: {2, Inventory{81: 2}}, 81: {1, Inventory{80: 1}}},
		Production: Inventory{81: 1}, PlannedProduction: Inventory{81: 2}, Reserved: Inventory{82: 1}, Wishes: []Wish{{Key: "cheap", Price: 10, ValueHours: 2}}}
	for _, id := range []int{80, 81, 82, 83, 84, 1458, 736, 1540, 1835, 57, 5789} {
		e.Loot = append(e.Loot, Loot{Instance: int64(id), Item: id, Kind: "Other.Material", Base: 101, Amount: s.Bag[id], Tradable: true, Market: Valuation{Reference: 100}, Learnable: id == 83, Equipped: id == 84})
	}
	p := h.PlanEconomy(s, Market{}, e)
	if p.Goal.ID != 100 || p.Keep[80] != 4 || p.Keep[81] != 6 || p.Budget.Gap != "sword" || p.Budget.Missing != 60 || p.Budget.Protected != 90 || p.Budget.Queue[1].Funded {
		t.Fatal(p)
	}
	if !slices.Equal(p.Sell, []SaleLine{{81, 81, 0, 2, 50}, {82, 82, 0, 2, 50}}) {
		t.Fatal(p.Sell)
	}
	s.Wallet = 190
	p = h.PlanEconomy(s, Market{}, e)
	if p.Budget.Gap != "" || !p.Budget.Queue[0].Funded || p.Budget.Available != 30 || s.Bag[81] != 8 {
		t.Fatal(p)
	}
	s.Bag[100] = 1
	if h.PlanEconomy(s, Market{}, e).Goal.ID != 0 {
		t.Fatal("owned goal")
	}
}

func TestEconomyVisit(t *testing.T) {
	for _, fail := range []bool{true, false} {
		h := Hunter{ID: 17, Level: 21}
		s := supplyFixture()
		s.Supplies.Wallet = 0
		s.Supplies.Bag[500] = 1
		s.Economy = &EconomyView{Slots: 40, Limit: 80, Loot: []Loot{{Instance: 123, Item: 500, Kind: "Other.Spellbook", Amount: 1, Base: 4000, Tradable: true}}}
		now := time.Unix(200, 0)
		v := Visit{}
		trip := v.Step(now, h, s)
		if trip.Action != "walk" {
			t.Fatal(trip)
		}
		s.Travel.AtTown, s.Travel.AtCounter, s.Ack = true, true, trip.Token
		sale := v.Step(now, h, s)
		if sale.Action != "sell" || len(sale.Sell) != 1 || sale.Sell[0].Instance != 123 || sale.Sell[0].Unit != 2000 {
			t.Fatal(sale)
		}
		if v.Step(now.Add(time.Minute), h, s).Action != "wait" || s.Supplies.Wallet != 0 {
			t.Fatal("stale receipt")
		}
		s.Ack, s.Failed = sale.Token, fail
		now = now.Add(time.Minute)
		if fail {
			if v.Step(now, h, s).Event != "goal_failed:visit" || v.Step(now, h, s).Action == "sell" {
				t.Fatal("failed sale replay")
			}
			continue
		}
		s.Supplies.Bag[500] = 0
		s.Supplies.Wallet = 100
		if v.Step(now, h, s).Action != "wait" {
			t.Fatal("early buy")
		}
		buy := v.Step(now.Add(4*time.Second), h, s)
		if buy.Action != "buy" || len(buy.Buy.Lines) != 1 || buy.Buy.Lines[0].Amount != 2 {
			t.Fatal(buy)
		}
		s.Ack = buy.Token
		s.Supplies.Wallet = 0
		if v.Step(now.Add(9*time.Second), h, s).Action != "resume_hunt" {
			t.Fatal("hunt")
		}
	}
}

func TestCleanupAndFunding(t *testing.T) {
	h := Hunter{ID: 2, Level: 21}
	s := supplyFixture()
	e := EconomyView{Slots: 40, Limit: 80, Retry: true, Loot: []Loot{{Item: 800, Instance: 1, Kind: "Other.Spellbook", Amount: 20, Base: 100, Tradable: true, Stackable: true}}, Wishes: []Wish{{Key: "gear", Price: 5000, Priority: 1, ValueHours: 1}}}
	s.Economy = &e
	s.Supplies.Bag[800] = 20
	order, p := s.plan(h)
	if p.Cleanup != "" || len(order.Baskets) != 1 || s.Market.Offers[0].Protected != 0 {
		t.Fatal(p, order)
	}
	for _, l := range order.Baskets[0].Lines {
		if l.Item == 736 {
			t.Fatal("optional scroll spent savings")
		}
	}
	e.Loot[0].Stackable = false
	_, p = s.plan(h)
	if p.Cleanup != "npc_only_inventory" {
		t.Fatal(p)
	}
	e.Slots = 81
	_, p = s.plan(h)
	if p.Cleanup != "inventory_capacity" {
		t.Fatal(p)
	}
}

func TestLootGuardsAndCaster(t *testing.T) {
	h := Hunter{ID: 1, Level: 20, Role: "mage"}
	s := Supplies{Bag: Inventory{700: 1, 701: 1, 702: 1, 703: 1, 704: 1, 1060: 3, 1061: 4, 1539: 1}, Rates: SupplyRates{PotionUse: 3}}
	e := EconomyView{Gear: GearView{Candidates: []UpgradeItem{
		{ID: 1, Slot: 7, Grade: 1, PAtk: 50, Effort: 4}, {ID: 2, Slot: 14, Grade: 1, MAtk: 50, Effort: 4}}},
		StarterLoot: Inventory{704: 1},
		Loot: []Loot{
			{Instance: 1, Item: 700, Kind: "Other.Spellbook", Amount: 1, Tradable: true},
			{Instance: 2, Item: 701, Kind: "Other.Recipe", Amount: 1, Tradable: true, Learnable: true},
			{Instance: 3, Item: 702, Kind: "Other.Quest", Amount: 1, Tradable: true, NPCOnly: true, Base: 10},
			{Instance: 4, Item: 703, Kind: "Other.Spellbook", Amount: 1, Base: 500},
			{Instance: 5, Item: 704, Kind: "Armor.Heavy", Grade: 2, Amount: 1, Tradable: true, Base: 500, Market: Valuation{Reference: 50}},
		}}
	p := h.PlanEconomy(s, Market{}, e)
	if p.Goal.ID != 2 || p.Keep[1539] != 1 || p.Keep[1061] != 2 || p.Keep[1060] != 0 || !slices.Equal(p.Sell, []SaleLine{{1, 700, 0, 1, 1}}) {
		t.Fatal(p)
	}
}
