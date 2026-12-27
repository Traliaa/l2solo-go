package population

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

func TestMarketReference(t *testing.T) {
	data, err := os.ReadFile("testdata/market.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(rows) != 60 {
		t.Fatal(len(rows))
	}
	for _, row := range rows {
		var x struct {
			Actor, Base, Listed, Minimum, Maximum, Desired, Experience, Price, Fills, Quantity, Deals, Change, Money, Bid, Count int64
			Traits                                                                                                               Traits
			Drive, Relationship                                                                                                  string
			Understanding, Bias, Mu, K                                                                                           float64
			Buy, Visit, Withdraw                                                                                                 bool
		}
		if err := json.Unmarshal(row, &x); err != nil {
			t.Fatal(err)
		}
		h := Hunter{ID: x.Actor, Level: 40, Persona: &x.Traits}
		bounds := h.BargainPrices(BargainView{Drive: x.Drive, Relationship: x.Relationship, Stock: BargainStock{Listed: x.Listed, Base: x.Base}})
		if bounds != (PriceBounds{x.Minimum, x.Desired, x.Maximum}) {
			t.Errorf("%d prices %+v want %d %d %d", h.ID, bounds, x.Minimum, x.Desired, x.Maximum)
		}
		history := MarketHistory{}
		for i := int64(0); i < x.Experience; i++ {
			history.Record(Deal{Sequence: uint64(i + 1), Item: 103, Category: "material none", Buyer: h.ID, Seller: 1000, Price: 10, Amount: 20}, true)
		}
		k := MarketKnowledge{History: &history, Categories: map[int]string{102: "material none"}, Understanding: &x.Understanding, Enabled: true}
		e, _ := k.evidence(h.ID, 102, Evidence{})
		if math.Abs(e.Bias-x.Bias) > 1e-12 {
			t.Errorf("%d bias %v want %v", h.ID, e.Bias, x.Bias)
		}
		evidence := Evidence{First: 120}
		terms := BidTerms{Worth: 190, BuyersPerHour: 3, Lot: 2, Cap: 500}
		l := OwnLine{ShopLine: ShopLine{Owner: h.ID, Record: 7, Line: 9, Revision: 2, Item: 102, Price: x.Price, Count: x.Quantity}, Buy: x.Buy,
			Previous: PriceStamp{Price: x.Price, Count: x.Quantity, Sigma: .23}, Fills: x.Fills, Counter: x.Deals, Buyback: 44,
			Forecast: Forecast{Evidence: evidence, Known: true, Demand: 10, Delay: 1}, Terms: terms, Town: "Dion"}
		if x.Buy {
			l.Previous.Worth = 190
		}
		b := l.observe(evidence.Prior(), x.Visit)
		if math.Abs(b.Mu-x.Mu) > 1e-12 || math.Abs(b.K-x.K) > 1e-12 {
			t.Errorf("%d belief %+v", h.ID, b)
		}
		m := TradeView{Board: &BoardView{Visit: x.Visit, Routes: map[string]MarketRoute{"Dion": {Fees: 5}}}}
		trader := Trader{Wait: .12, Caution: x.Traits.Caution, Assertiveness: x.Traits.Assertiveness}
		c, ok := m.reviewLine(h, Supplies{}, trader, l, 5000)
		if c.Withdraw != x.Withdraw || c.Next.Price != x.Change || ok != (x.Withdraw || x.Change > 0) {
			t.Errorf("%d change %+v want %d %t", h.ID, c, x.Change, x.Withdraw)
		}
		bid, ok := m.newBid(h, Supplies{}, trader, BidRequest{Item: 102, Target: 8, Town: "Dion", Admitted: true, Evidence: evidence, Terms: terms}, x.Money)
		if bid.Pricing.Price != x.Bid || bid.Pricing.Count != x.Count || ok != (x.Bid > 0) {
			t.Errorf("%d bid %+v want %d x %d", h.ID, bid, x.Bid, x.Count)
		}
	}
}

func TestMarketHistory(t *testing.T) {
	var hist MarketHistory
	cat := "gear d"
	k := MarketKnowledge{History: &hist, Enabled: true, Categories: map[int]string{201: cat}}
	initial, _ := k.evidence(1, 201, Evidence{})
	var index float64
	for i := 1; i <= 24; i++ {
		d := Deal{Sequence: uint64(i), Item: 201, Category: cat, Buyer: 1, Seller: 2, Price: int64(i), First: 10, Amount: 200}
		if !hist.Record(d, i <= 3) || hist.Record(d, true) {
			t.Fatal("sequence")
		}
		v := math.Log(float64(i) / 10)
		if i == 1 {
			index = v
		} else {
			index += (v - index) / 32
		}
	}
	e, n := k.evidence(1, 201, Evidence{})
	if n != 24 || e.Median != 14 || e.Deals != 24 || e.Index == nil || *e.Index != index || math.Abs(e.Bias) >= math.Abs(initial.Bias) || hist.counters[cat].own[2] != 3 {
		t.Fatal(e, n)
	}
	k.Enabled = false
	if e, _ := k.evidence(1, 201, Evidence{}); e.Bias != 0 {
		t.Fatal(e)
	}
}

func TestBoardCommands(t *testing.T) {
	h, s := executionFixture()
	s.Economy.Gear.Candidates = nil
	s.Supplies.Wallet = 800
	s.Supplies.Bag[102] = 2
	s.Travel.AtTown = true
	s.Market.Town = "Dion"
	m := &TradeView{FreeSlots: 1, Books: map[int]Book{102: {Towns: []TownBook{{Town: "B", NPC: 3, NPCPrice: 70}}}},
		Board: &BoardView{Routes: map[string]MarketRoute{"Dion": {Fees: 5}, "B": {Fees: 5}}, Wants: []BidRequest{{Item: 102, Target: 6, Town: "Dion", Admitted: true, Evidence: Evidence{First: 120}, Terms: BidTerms{Worth: 190, Lot: 2}}}}}
	s.Economy.Trade = m
	var v Visit
	now := time.Unix(1111, 0)
	c := v.Step(now, h, s)
	if c.Action != "market_bid" || c.Bid == nil || c.Bid.Pricing.Count != 4 || c.Bid.Pricing.Price > 70 || c.Bid.Pricing.Price < 1 {
		t.Fatal(c)
	}
	if v.Step(now, h, s).Action != "wait" {
		t.Fatal("duplicate bid")
	}
	s.Ack = c.Token
	v.Step(now, h, s)
	s.Execution.Version++
	l := OwnLine{ShopLine: ShopLine{Owner: h.ID, Record: 1, Line: 3, Revision: 7, Item: 102, Price: c.Bid.Pricing.Price, Count: 4},
		Buy: true, Previous: c.Bid.Pricing, Town: "Dion", Terms: BidTerms{Worth: 190, Lot: 2}, Forecast: Forecast{Evidence: Evidence{First: 120}}}
	m.Board.Own = []OwnLine{l}
	if v.Step(now, h, s).Action == "market_bid" {
		t.Fatal("already held")
	}
	m.Board.Visit = true
	m.Board.Own[0].Forbidden = true
	update := v.Step(now, h, s)
	if update.Action != "market_review" || len(update.Changes) != 1 || !update.Changes[0].Withdraw || update.Changes[0].Revision != 7 {
		t.Fatal(update)
	}
}

func TestNegotiation(t *testing.T) {
	h, s := executionFixture()
	stock := BargainStock{Instance: 22, Item: 102, Kind: "Other.Material", Base: 100, Amount: 10}
	player := BargainView{Player: 10, Online: true, Plan: "following", Stock: stock}
	now := time.Unix(2222, 0)
	var n Negotiation
	low := int64(4)
	if n.Quote(now, h, player, 2, &low) != "player_offer_too_low" || n.State != "countered" {
		t.Fatal(n)
	}
	s.Execution.Negotiation = &n
	var v Visit
	if v.Step(now, h, s).Action != "wait" {
		t.Fatal("trading actor")
	}
	offer := n.Bounds.Minimum*2 + 1
	if n.Respond(now, player, "counter", &offer, 0) != "price_must_be_whole_unit" || n.Round != 0 {
		t.Fatal(n)
	}
	offer--
	for i := 0; i < 3; i++ {
		if n.Respond(now, player, "counter", &offer, 0) != "counter_offer" {
			t.Fatal(n)
		}
	}
	if n.Respond(now, player, "counter", &offer, 0) != "round_limit" {
		t.Fatal(n)
	}
	if n.Respond(now, player, "accept", nil, 0) != "price_accepted" {
		t.Fatal(n)
	}
	if n.Respond(now, player, "open", nil, 42) != "insufficient_funds" {
		t.Fatal(n)
	}
	player.Funds = offer + 1000
	if n.Respond(now, player, "open", nil, 42) != "native_trade_open" {
		t.Fatal(n)
	}
	given := []ExchangeLine{{22, 102, 2}}
	paid := []ExchangeLine{{1, 57, offer}}
	if n.Validate(10, 42, stock, given, paid) != "ok" || n.Validate(10, 42, stock, given, append(paid, paid...)) != "negotiated_price_mismatch" {
		t.Fatal(n)
	}
	if !n.Finish(10, 42, true) || n.Finish(10, 42, true) {
		t.Fatal(n)
	}
	if n.Quote(now, h, player, 1, nil) != "quoted" || n.Respond(now.Add(90*time.Second), player, "accept", nil, 0) != "ttl_expired" {
		t.Fatal(n)
	}
	player.Plan = "merchant"
	player.Projection = true
	player.Stock.Listed = 150
	player.Stock.Revision = 5
	player.Stock.ListedCount = 4
	player.Stock.Line = 9
	n.Quote(now, h, player, 2, nil)
	player.Stock.Revision++
	if n.Respond(now, player, "accept", nil, 0) != "stock_changed" {
		t.Fatal(n)
	}
	n.Quote(now, h, player, 2, nil)
	if n.Respond(now, player, "accept", nil, 0) != "republish" {
		t.Fatal(n)
	}
	stale := n
	stale.Revision--
	if n.Published(stale, true) || !n.Published(n, false) || n.State != "countered" {
		t.Fatal(n)
	}
	n.Respond(now, player, "accept", nil, 0)
	if !n.Published(n, true) || n.State != "completed" {
		t.Fatal(n)
	}
}

func TestReviewNoSale(t *testing.T) {
	h, s := executionFixture()
	l := OwnLine{ShopLine: ShopLine{Owner: h.ID, Record: 3, Line: 4, Revision: 5, Item: 102, Price: 300, Count: 10},
		Forecast: Forecast{Known: true, Evidence: Evidence{First: 100}, Demand: 15}, Buyback: 10, Counter: 30, Rival: 90,
		Previous: PriceStamp{Price: 300, Counter: 3, Count: 10, Rival: 91, Sigma: .3}}
	m := &TradeView{Board: &BoardView{Own: []OwnLine{l}, Review: true}}
	s.Economy.Trade = m
	plan := func() EconomyPlan { return h.PlanEconomy(s.Supplies, s.Market, *s.Economy) }
	if len(plan().Changes) != 0 {
		t.Fatal("noise triggered a reprice")
	}
	l.Rival = 60
	m.Board.Own[0] = l
	changes := plan().Changes
	if len(changes) != 1 || changes[0].Next.Price >= 300 || changes[0].Withdraw || !changes[0].Matches(h.ID, l) {
		t.Fatal(changes)
	}
	changed := l
	changed.Revision++
	if changes[0].Matches(h.ID, changed) {
		t.Fatal("stale revision")
	}
	changed = l
	changed.Previous.Counter++
	if changes[0].Matches(h.ID, changed) {
		t.Fatal("stale checkpoint")
	}
	if l.observe(l.Forecast.Evidence.Prior(), false).K != 10.3 {
		t.Fatal("too many missed sales")
	}
	m.Board.Own[0].SaleLimit = new(int64)
	if !plan().Changes[0].Withdraw {
		t.Fatal("stock needed for craft")
	}
	m.Board.Review = false
	if len(plan().Changes) != 0 {
		t.Fatal("timer based review")
	}
}

func TestCraftBidArrival(t *testing.T) {
	h, s := executionFixture()
	s.Supplies.Wallet = 2000
	s.Economy.Trade = &TradeView{FreeSlots: 1, Board: &BoardView{Routes: map[string]MarketRoute{"A": {}},
		Wants: []BidRequest{{Item: 102, Admitted: true, Town: "A", Terms: BidTerms{Lot: 1, Worth: 150}, Evidence: Evidence{First: 100}}}}}
	var v Visit
	now := time.Unix(500, 0)
	c := v.Step(now, h, s)
	if c.Action != "travel_market" || c.Item != 102 {
		t.Fatal(c)
	}
	s.Ack = c.Token
	s.Travel.AtTown = true
	s.Market.Town = "A"
	v.Step(now, h, s)
	s.Execution.Version++
	s.Supplies.Bag[102] = 4
	s.Execution.Stacks = []CraftStack{{Instance: 123, Item: 102, Amount: 4}}
	if c = v.Step(now, h, s); c.Action != "craft" {
		t.Fatal(c)
	}
}

func TestBargainingAccess(t *testing.T) {
	h, _ := executionFixture()
	var n Negotiation
	s := BargainView{Player: 7, Online: true, Plan: "merchant", Stock: BargainStock{Item: 102, Instance: 8, Amount: 120, Base: 50}}
	now := time.Unix(100, 0)
	quote := func() string { return n.Quote(now, h, s, 120, nil) }
	if quote() != "merchant_store_unavailable" {
		t.Fatal("fixed shop")
	}
	s.Plan = "following"
	s.Companion = true
	if quote() != "not_authorized_relationship" {
		t.Fatal("wrong companion")
	}
	s.Leader = s.Player
	s.Distance = 1501
	if quote() != "too_far" {
		t.Fatal("range")
	}
	s.Distance = 1500
	s.Stock.Kind = "Other.Quest"
	if quote() != "item_not_negotiable" {
		t.Fatal("quest item")
	}
	s.Stock.Kind = "Other.Material"
	if quote() != "quoted" || n.Quantity != 100 || quote() != "negotiation_active" {
		t.Fatal(n)
	}
	s.Player++
	if n.Respond(now, s, "accept", nil, 0) != "no_active_negotiation" {
		t.Fatal(n)
	}
	s.Player--
	s.Stock.Amount = 90
	if n.Respond(now, s, "accept", nil, 0) != "stock_changed" {
		t.Fatal(n)
	}
}
