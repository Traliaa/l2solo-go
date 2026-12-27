package population

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestAcquisitionReference(t *testing.T) {
	data, err := os.ReadFile("testdata/acquisition.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(rows) != 120 {
		t.Fatal(len(rows))
	}
	for i, line := range rows {
		var x struct {
			Grade, Mode, Next   int
			Cash, Amount        int64
			Offers              map[int]GearQuote
			Drops               map[int]DropSource
			Bag                 Inventory
			Effort, Kills, Cost float64
			Status, Strategy    string
			Party               bool
		}
		if err := json.Unmarshal(line, &x); err != nil {
			t.Fatal(err)
		}
		h := Hunter{ID: 10, Level: []int{0, 20, 40, 52}[x.Grade]}
		s := Supplies{Wallet: x.Cash, Bag: x.Bag}
		e := EconomyView{Gear: GearView{Candidates: []UpgradeItem{{ID: 100, Grade: x.Grade, Slot: 7}}},
			Routes: &AcquisitionView{AdenaPerKill: 5, Drops: x.Drops, Offers: x.Offers}}
		if x.Mode != 0 {
			e.Recipes = map[int]Recipe{100: {2, Inventory{101: 3}}, 101: {2, Inventory{102: 2}}}
		}
		p := h.PlanEconomy(s, Market{}, e)
		a := p.Acquisition
		if x.Effort == 0 {
			if p.Goal.ID != 0 {
				t.Errorf("%d unreachable %+v", i, p)
			}
			continue
		}
		if p.Goal.ID != 100 || p.Goal.Effort != x.Effort || a.Status != x.Status || a.Strategy != x.Strategy || a.RequiresParty != x.Party || a.ExpectedKills != x.Kills || a.ExpectedEffort != x.Cost || x.Strategy != "market" && (a.Next.Item != x.Next || a.Next.Amount != x.Amount) {
			t.Errorf("row %d got %+v effort %v want %s", i, a, p.Goal.Effort, line)
		}
	}
}

func TestAcquisitionReserveAndReplan(t *testing.T) {
	h := Hunter{ID: 1, Level: 52}
	s := Supplies{Wallet: 200, Bag: Inventory{12: 1}, Rates: SupplyRates{PotionUse: 1}, ListPrice: Inventory{1061: 40}}
	e := EconomyView{Gear: GearView{Candidates: []UpgradeItem{{ID: 10, Grade: 3, Slot: 7, Wish: Wish{Key: "weapon", Price: 999, Priority: 1, ValueHours: 1}}}},
		Recipes: map[int]Recipe{10: {1, Inventory{11: 2, 12: 2}}, 11: {1, Inventory{13: 1}}},
		Routes: &AcquisitionView{AdenaPerKill: 10, Escrow: 20, Keys: map[int][]int{10: {12}}, Offers: map[int]GearQuote{10: {Price: 150, SourceType: "npc"}},
			Drops: map[int]DropSource{12: {Spot: "key", NPC: 1, Yield: .5}, 13: {Spot: "ore", NPC: 2, Yield: .01}}}}
	plan := func() EconomyPlan { return h.PlanEconomy(s, Market{}, e) }
	p := plan()
	if p.Acquisition.Next.Item != 12 || p.Acquisition.Strategy != "craft" || p.Keep[13] != 2 || len(p.Budget.Queue) != 0 {
		t.Fatal(p)
	}
	s.Bag[12]++
	if a := plan().Acquisition; a.Next.Item != 13 || a.Next.Amount != 2 {
		t.Fatal(a)
	}
	s.Bag[13] = 2
	if a := plan().Acquisition; a.Component != 11 || a.Status != "component_ready" {
		t.Fatal(a)
	}
	s.Bag[11] = 2
	if a := plan().Acquisition; a.Status != "ready_to_craft" {
		t.Fatal(a)
	}
	s.Wallet = 210
	p = plan()
	if p.Acquisition.Strategy != "market" || p.Acquisition.Next.Quote.Price != 150 || p.Keep[13] != 0 || len(p.Budget.Queue) != 1 || !p.Budget.Queue[0].Funded || p.Budget.Available != 0 {
		t.Fatal(p)
	}
	if e.Gear.Candidates[0].Effort != 0 || e.Gear.Candidates[0].Wish.Price != 999 {
		t.Fatal("mutated snapshot")
	}
	s.Bag[10] = 1
	if plan().Goal.ID != 0 {
		t.Fatal("repeated goal")
	}
}

func TestBrokenRecipeAndFallback(t *testing.T) {
	h := Hunter{ID: 1, Level: 40}
	e := EconomyView{Recipes: map[int]Recipe{1: {1, Inventory{8: 1}}, 8: {1, Inventory{9: 1}}, 9: {1, Inventory{8: 1}}},
		Routes: &AcquisitionView{AdenaPerKill: 5, Drops: map[int]DropSource{4: {Spot: "field", NPC: 7, Yield: .2}}}}
	for i := 1; i <= 4; i++ {
		e.Gear.Candidates = append(e.Gear.Candidates, UpgradeItem{ID: i, Slot: 7, Grade: 2, Effort: 1})
	}
	p := h.PlanEconomy(Supplies{}, Market{}, e)
	if p.Goal.ID != 4 || p.Acquisition.Next.Drop.NPC != 7 {
		t.Fatal(p)
	}
}

func TestEscrowAndMaterialOrder(t *testing.T) {
	h := Hunter{ID: 1, Level: 52}
	s := supplyFixture()
	s.Economy = &EconomyView{Routes: &AcquisitionView{AdenaPerKill: 1, Escrow: s.Supplies.Wallet}}
	if order, _ := s.plan(h); len(order.Baskets) != 0 {
		t.Fatal(order)
	}
	e := s.Economy
	e.Gear.Candidates = []UpgradeItem{{ID: 10, Grade: 3, Slot: 7}}
	e.Recipes = map[int]Recipe{10: {1, Inventory{20: 2, 30: 2}}}
	e.Routes.InputOrder = map[int][]int{10: {30, 20}}
	q := GearQuote{Price: 12, Count: 2, SourceType: "board", Wish: Wish{Key: "part", ValueHours: 1, Priority: 1}}
	e.Routes.Offers = map[int]GearQuote{20: q, 30: q}
	_, p := s.plan(h)
	if p.Acquisition.Next.Item != 30 || p.Acquisition.Next.Amount != 2 || p.Budget.Gap != "part" || p.Budget.Missing != 24 {
		t.Fatal(p)
	}
}
