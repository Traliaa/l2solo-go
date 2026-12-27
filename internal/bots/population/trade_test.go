package population

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

func TestTradeReference(t *testing.T) {
	data, err := os.ReadFile("testdata/trade.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(rows) != 72 {
		t.Fatal(len(rows))
	}
	for _, row := range rows {
		var x struct {
			ID, Ask, Bid, Money, Cost, Count, Remainder int64
			Mu, K, Sold                                 float64
			F                                           Forecast
			Trader                                      Trader
			Terms                                       BidTerms
			NPC                                         bool
			Town                                        string
			Book                                        Book
		}
		if err := json.Unmarshal(row, &x); err != nil {
			t.Fatal(err)
		}
		b := x.F.Evidence.Prior()
		roll := askRoll(x.ID, 102, "day")
		ask := x.F.Ask(x.Trader, x.Terms.Units, 50, roll)
		bid := b.Bid(x.Trader, x.Terms, roll)
		if math.Abs(b.Mu-x.Mu) > 1e-10 || math.Abs(b.K-x.K) > 1e-10 || ask.Price != x.Ask || ask.NPC != x.NPC || math.Abs(ask.Sold-x.Sold) > 1e-8 || bid.Price != x.Bid {
			t.Errorf("%d belief %+v ask %+v bid %+v want %v %v %v %v %v", x.ID, b, ask, bid, x.Mu, x.K, x.Ask, x.Sold, x.Bid)
		}
		p := x.Book.Cheapest(10, 102, x.Terms.Units, x.Money)
		if p.Town != x.Town || p.Units != x.Count || p.Cost != x.Cost || p.NPCUnits != x.Remainder {
			t.Errorf("%d purchase %+v want %s %d %d %d", x.ID, p, x.Town, x.Count, x.Cost, x.Remainder)
		}
	}
}

func TestTradeToCraft(t *testing.T) {
	h, s := executionFixture()
	s.Supplies.Bag[101] = 1
	book := Book{Wish: Wish{Key: "part", ValueHours: 1, Priority: 1}, Towns: []TownBook{
		{Town: "A", Trip: 50, NPC: 41, NPCPrice: 5},
		{Town: "B", Trip: 2, NPC: 42, NPCPrice: 12, Lines: []ShopLine{
			{Owner: h.ID, Record: 1, Line: 2, Revision: 5, Item: 101, Price: 1, Count: 8},
			{Owner: 33, Record: 3, Line: 1, Revision: 3, Item: 101, Price: 8, Count: 2, Claimed: 1},
			{Owner: 7, Record: 2, Line: 1, Revision: 4, Item: 101, Price: 13, Count: 9}}}}}
	s.Economy.Trade = &TradeView{Books: map[int]Book{101: book}}
	var v Visit
	now := time.Unix(500, 0)
	trip := v.Step(now, h, s)
	if trip.Action != "travel_market" || trip.Town != "B" || trip.Purchase != nil {
		t.Fatal(trip)
	}
	s.Travel.AtTown = true
	s.Market.Town = "B"
	s.Ack = trip.Token
	v.Step(now, h, s)
	s.Execution.Version++
	book.Towns[1].Lines[1].Price = 9
	buy := v.Step(now, h, s)
	p := buy.Purchase
	if buy.Action != "market_buy" || p == nil || p.Cost != 21 || p.Units != 2 || len(p.Lines) != 1 || p.NPCUnits != 1 {
		t.Fatal(buy, p)
	}
	if s.Supplies.Wallet != 80 || s.Supplies.Bag[101] != 1 || v.Step(now, h, s).Action != "wait" {
		t.Fatal("speculative debit or replay")
	}
	receipt, ok := p.Resolve(h.ID, book.Towns[1], 80)
	if !ok || receipt.Debit != 21 || receipt.Credits[33] != 9 || receipt.NPCRevenue != 12 {
		t.Fatal(receipt)
	}
	for _, change := range []func(*ShopLine){
		func(l *ShopLine) { l.Revision++ }, func(l *ShopLine) { l.Owner++ }, func(l *ShopLine) { l.Price++ },
		func(l *ShopLine) { l.Claimed++ }, func(l *ShopLine) { l.Item++ }, func(l *ShopLine) { l.Refused = true },
	} {
		old := book.Towns[1].Lines[1]
		change(&book.Towns[1].Lines[1])
		if _, ok := p.Resolve(h.ID, book.Towns[1], 80); ok {
			t.Fatal("stale lot")
		}
		book.Towns[1].Lines[1] = old
	}
	if _, ok := p.Resolve(h.ID, book.Towns[1], 20); ok {
		t.Fatal("overdraft")
	}
	s.Ack = buy.Token
	v.Step(now, h, s)
	if v.Step(now, h, s).Action != "wait" {
		t.Fatal("await new inventory")
	}
	s.Execution.Version++
	s.Supplies.Bag[101] += receipt.Units
	s.Supplies.Wallet -= receipt.Debit
	s.Execution.Stacks = []CraftStack{{Instance: 12, Item: 101, Amount: 3}}
	if a := v.Step(now, h, s); a.Action != "craft" || a.Item != 100 {
		t.Fatal(a)
	}
}

func TestTradeBetweenBots(t *testing.T) {
	seller, s := executionFixture()
	seller.ID = 802
	s.Economy.Gear.Candidates = nil
	s.Economy.Floor = .01
	s.Supplies.Bag[101] = 5
	s.Economy.Reserved = Inventory{101: 2}
	s.Economy.Loot = []Loot{{Instance: 12, Item: 101, Amount: 5, Kind: "Other.Material", Stackable: true, Tradable: true, Base: 20}}
	s.Economy.Trade = &TradeView{ListingTown: "Giran", FreeSlots: 1, Forecasts: map[int64]Forecast{12: {Evidence: Evidence{First: 60}, Known: true, Demand: 80}}}
	s.Travel.AtTown = true
	s.Market.Town = "Giran"
	now := time.Unix(100, 0)
	var v Visit
	list := v.Step(now, seller, s)
	if list.Action != "market_list" || len(list.List) != 1 {
		t.Fatal(list)
	}
	lot := list.List[0]
	if lot.Amount != 3 || lot.Unit <= 10 || s.Supplies.Wallet != 80 {
		t.Fatal(lot)
	}
	s.Ack = list.Token
	v.Step(now, seller, s)
	s.Execution.Version++
	s.Economy.Trade.Listed = map[int64]bool{12: true}
	if v.Step(now, seller, s).Action == "market_list" {
		t.Fatal("double listing")
	}
	buyer, b := executionFixture()
	b.Travel.AtTown = true
	b.Market.Town = list.Town
	b.Supplies.Wallet = 10000
	town := TownBook{Town: list.Town, Lines: []ShopLine{{Owner: seller.ID, Item: lot.Item, Price: lot.Unit, Count: lot.Amount, Record: 4, Line: 2, Revision: 1}}}
	b.Economy.Trade = &TradeView{Books: map[int]Book{101: {Towns: []TownBook{town}}}}
	var other Visit
	cmd := other.Step(now, buyer, b)
	if cmd.Action != "market_buy" || cmd.Purchase == nil {
		t.Fatal(cmd)
	}
	settled, ok := cmd.Purchase.Resolve(buyer.ID, town, b.Supplies.Wallet)
	if !ok || settled.Units != 3 || settled.Debit != lot.Unit*3 || settled.Credits[seller.ID] != settled.Debit {
		t.Fatal(settled)
	}
}

func TestTradeBudget(t *testing.T) {
	h, s := executionFixture()
	s.Economy.Trade = &TradeView{Books: map[int]Book{101: {Wish: Wish{Key: "parts", Priority: 1, ValueHours: 1}, Towns: []TownBook{{Town: "Giran", NPC: 2, NPCPrice: 20}}}}}
	s.Economy.Routes.Escrow = 21
	p := h.PlanEconomy(s.Supplies, s.Market, *s.Economy)
	if p.Purchase != nil || p.Budget.Missing != 1 || p.Budget.Gap != "parts" {
		t.Fatal(p)
	}
	s.Economy.Routes.Escrow = 20
	p = h.PlanEconomy(s.Supplies, s.Market, *s.Economy)
	if p.Purchase == nil || p.Purchase.Cost != 60 || p.Budget.Protected != 80 {
		t.Fatal(p)
	}
}

func TestTradeAffordableAlternative(t *testing.T) {
	h, s := executionFixture()
	s.Supplies.Wallet = 30
	s.Economy.Trade = &TradeView{Books: map[int]Book{101: {Towns: []TownBook{
		{Town: "local", NPC: 8, NPCPrice: 11}, {Town: "far", Trip: 100, NPC: 9, NPCPrice: 10}}}}}
	p := h.PlanEconomy(s.Supplies, s.Market, *s.Economy)
	if p.Purchase == nil || p.Purchase.Town != "far" || p.Purchase.Cost != 30 {
		t.Fatal(p)
	}
	s.Travel.AtTown = true
	s.Market.Town = "far"
	var v Visit
	now := time.Unix(1, 0)
	cmd := v.Step(now, h, s)
	if cmd.Action != "market_buy" {
		t.Fatal(cmd)
	}
	s.Failed = true
	s.Ack = cmd.Token
	if c := v.Step(now, h, s); !c.Replan {
		t.Fatal(c)
	}
	if c := v.Step(now, h, s); c.Action != "wait" {
		t.Fatal(c)
	}
	s.Execution.Version++
	s.Economy.Trade.Books[101] = Book{}
	if c := v.Step(now, h, s); c.Action == "market_buy" || c.Action == "travel_market" || s.Supplies.Wallet != 30 {
		t.Fatal(c)
	}
}

func TestTradeMultiOwner(t *testing.T) {
	town := TownBook{Town: "Dion", NPC: 90, NPCPrice: 10, Lines: []ShopLine{
		{Owner: 9, Record: 1, Line: 2, Revision: 1, Item: 101, Price: 9, Count: 1},
		{Owner: 8, Record: 2, Line: 1, Revision: 1, Item: 101, Price: 9, Count: 2, Player: true},
		{Owner: 7, Record: 3, Line: 1, Revision: 1, Item: 101, Price: 8, Count: 4, Refused: true}}}
	p := Book{Towns: []TownBook{town}}.Cheapest(4, 101, 5, 100)
	if !p.Whole || len(p.Lines) != 2 || p.Lines[0].Line.Owner != 8 || town.Lines[0].Owner != 9 {
		t.Fatal(p)
	}
	r, ok := p.Resolve(4, town, 100)
	if !ok || r.Credits[9] != 9 || r.Credits[8] != 18 || r.NPCRevenue != 20 || r.Debit != 47 {
		t.Fatal(r)
	}
	p.Lines[1] = p.Lines[0]
	if _, ok := p.Resolve(4, town, 100); ok {
		t.Fatal("duplicate")
	}
}
