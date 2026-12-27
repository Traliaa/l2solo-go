package population

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

func supplyFixture() SupplyView {
	return SupplyView{
		Revision: 1,
		Supplies: Supplies{Bag: Inventory{}, Wallet: 2000, Mass: map[int]float64{1061: 10, 1835: 2},
			Rates: SupplyRates{ShotUse: 40, PotionUse: 2, FreeLoad: 1000, SlotHours: 2, DropLoadPerHour: 50, RestockShots: true, ShotsPay: true, ScrollHours: 0.2, HourAdena: 1000}},
		Market: Market{Town: "A", CarryRoom: 1000, Offers: []Offer{{"A", 2, 1061, 50, 0}, {"A", 1, 736, 100, 0}, {"A", 2, 1835, 8, 0}}},
		Hunt:   HuntView{Recovery: Recovery{HP: 100, MaxHP: 100, MP: 100, MaxMP: 100}},
		Travel: Travel{Road: Road{Known: true}, Distance: 3000},
	}
}

func TestSupplyReference(t *testing.T) {
	f, err := os.Open("testdata/supply.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := 0; ; i++ {
		var c struct {
			Kind, Name, Role, Result                              string
			Bag                                                   Inventory
			HP, MP, Hour, Hours, Benefit, Distance                float64
			Grade, Want, Ago                                      int
			Reserve, Wallet, Cash, Amount, Line, Count            int64
			Mana, DangerMoment, Prefer, Scroll, Required, OK      bool
			Combat, AtTown, ArrivalPending, WalkHeld, ForceScroll bool
			Targets                                               [3]int64
			Road                                                  Road
			Rates                                                 SupplyRates
			Offers                                                [][3]int64
			Lines                                                 [][4]int64
		}
		err := d.Decode(&c)
		if err == io.EOF {
			if i != 53 {
				t.Fatal(i)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Run(c.Kind+"/"+c.Name, func(t *testing.T) {
			h := Hunter{Role: c.Role}
			s := supplyFixture().Supplies
			switch c.Kind {
			case "potion", "rest":
				p := PotionView{Bag: c.Bag, DangerMoment: c.DangerMoment, SurvivalLine: c.Line, HourAdena: c.Hour, PerSecond: Regen{10, 1}, Prices: map[int]int64{1060: 20, 1061: 50}}
				v := Recovery{HP: c.HP, MP: c.MP, MaxHP: 1000, MaxMP: 100}
				got := h.CombatPotion(v, p)
				if c.Kind == "rest" {
					h.SelfHealWithMP = c.Mana
					got = h.RestPotion(v, p)
				}
				if got != c.Want {
					t.Fatalf("got %d want %d", got, c.Want)
				}
			case "charge":
				got, _ := (Charge{Grade: c.Grade, Spirit: true, PreferBlessed: c.Prefer, PerAction: 2}).Items(c.Bag)
				if got != c.Want {
					t.Fatal(got, c.Want)
				}
			case "kit":
				s.Bag, s.Wallet, s.Rates = c.Bag, c.Wallet, c.Rates
				k := s.Kit(20, map[int]int64{1061: 50, 1835: 8, 736: 100})
				if math.Abs(k.Hours-c.Hours) > 1e-9 || k.Reserve != c.Reserve || [3]int64{k.Potions.Target, k.Scroll.Target, k.Shots.Target} != c.Targets || min(k.Potions.Target, s.potionCount(1061)) != c.Count {
					t.Fatalf("got %+v, want %v %d %f", k, c.Targets, c.Reserve, c.Hours)
				}
			case "trip":
				o := Order{Baskets: []Basket{{Lines: []Line{{Price: 10, Amount: c.Amount, Wanted: 10, ValueHours: c.Benefit, Required: c.Required}}}}}
				if o.Pays(c.Road) != c.OK {
					t.Fatal(c)
				}
			case "travel":
				now := time.UnixMilli(100000)
				tr := Travel{Road: Road{Fee: 30}, Distance: c.Distance, Combat: c.Combat, AtTown: c.AtTown, ArrivalPending: c.ArrivalPending, WalkHeld: c.WalkHeld, ForceScroll: c.ForceScroll}
				if c.Ago > 0 {
					tr.LastThreat = now.Add(-time.Duration(c.Ago) * time.Millisecond)
				}
				s.Wallet = c.Cash
				if c.Scroll {
					s.Bag[EscapeScroll] = 1
				}
				if got := tr.method(now, s); got != c.Result {
					t.Fatal(got, c.Result)
				}
			case "basket":
				m := Market{Town: "A", CarryRoom: 1000}
				for _, q := range c.Offers {
					m.Offers = append(m.Offers, Offer{"A", q[1], int(q[0]), q[2], 0})
				}
				s.Wallet = c.Wallet
				var got [][4]int64
				for _, b := range s.Order(20, m).Baskets {
					for _, l := range b.Lines {
						got = append(got, [4]int64{b.Seller, int64(l.Item), l.Amount, l.Price})
					}
				}
				if !slices.Equal(c.Lines, got) {
					t.Fatal(got, c.Lines)
				}
			default:
				t.Fatal(c.Kind)
			}
		})
	}
}

func TestVisitRoundTrip(t *testing.T) {
	var v Visit
	s := supplyFixture()
	s.Supplies.Bag[736] = 1
	h := Hunter{ID: 42, Level: 20, Role: "dps"}
	now := time.Unix(123, 0)
	step := func(sec int, want string) Command {
		t.Helper()
		cmd := v.Step(now.Add(time.Duration(sec)*time.Second), h, s)
		if cmd.Action != want {
			t.Fatalf("t=%d got %+v want %s", sec, cmd, want)
		}
		return cmd
	}
	s.Travel.Combat = true
	step(0, "wait")
	s.Travel.Combat = false
	trip := step(1, "escape")
	if trip.Item != 736 || trip.Cast != 20*time.Second || s.Supplies.Bag[736] != 1 {
		t.Fatal(trip)
	}
	s.Ack = trip.Token + 1
	step(21, "wait")
	s.Ack = trip.Token
	s.Supplies.Bag[736] = 0
	s.Travel.AtTown = true
	step(22, "approach")
	s.Travel.AtCounter = true
	step(23, "wait")
	step(26, "wait")
	first := step(27, "buy")
	if first.Buy.Seller != 2 || len(first.Buy.Lines) != 2 {
		t.Fatal(first)
	}
	step(28, "wait")
	// Only the server receipt changes the wallet. Merchant 2 succeeds.
	for _, l := range first.Buy.Lines {
		s.Supplies.Bag[l.Item] += l.Amount
		s.Supplies.Wallet -= l.Amount * l.Price
	}
	s.Ack = first.Token
	second := step(29, "buy")
	if second.Buy.Seller != 1 || len(second.Buy.Lines) != 1 {
		t.Fatal(second)
	}
	s.Ack = second.Token
	s.Failed = true
	step(30, "wait")
	step(32, "shopping_retry")
	s.Failed = false
	step(35, "wait")
	retry := step(36, "buy")
	if retry.Buy.Seller != 1 || len(retry.Buy.Lines) != 1 || retry.Buy.Lines[0].Item != 736 {
		t.Fatal("duplicate purchase", retry)
	}
	s.Supplies.Bag[736] = 1
	s.Supplies.Wallet -= 100
	s.Ack = retry.Token
	step(37, "wait")
	end := step(41, "resume_hunt")
	if end.Event != "goal_done:visit" || !end.Replan {
		t.Fatal(end)
	}
	s.Hunt.Grounds = []Ground{{ID: "field", MinLevel: 20, MaxLevel: 22, Density: 8, Matchup: Matchup{Eligible: true}}}
	if step(42, "travel").SpotID != "field" {
		t.Fatal("missing hunt")
	}
	h.CurrentSpot = "field"
	s.Hunt.Targets = []Mob{{ID: 7, Level: 20, Attackable: true, Matchup: Matchup{Eligible: true}}}
	if step(43, "hunt").TargetID != 7 {
		t.Fatal("missing target")
	}
}

func TestVisitAttemptLimit(t *testing.T) {
	var v Visit
	s := supplyFixture()
	h := Hunter{ID: 1, Level: 20}
	s.Travel.AtTown, s.Travel.AtCounter = true, true
	now := time.Unix(1, 0)
	step := func(sec int) Command { return v.Step(now.Add(time.Duration(sec)*time.Second), h, s) }
	step(0)
	for i := 0; i < 3; i++ {
		cmd := step(i*9 + 4)
		if cmd.Action != "buy" {
			t.Fatal(i, cmd)
		}
		s.Ack = cmd.Token
		s.Failed = true
		result := step(i*9 + 9)
		if i < 2 && result.Action != "shopping_retry" || i == 2 && result.Event != "goal_failed:visit" {
			t.Fatal(i, result)
		}
	}
	if cmd := step(31); cmd.Action != "wait" || v.phase != "" {
		t.Fatal("replayed served decision", cmd)
	}
	s.Revision++
	step(32)
	if step(36).Action != "buy" {
		t.Fatal("fresh decision ignored")
	}
}

func TestInterruptedTrip(t *testing.T) {
	var v Visit
	s := supplyFixture()
	h := Hunter{ID: 1, Level: 20}
	now := time.Unix(1000, 0)
	s.Supplies.Bag[736] = 1
	trip := v.Step(now, h, s)
	s.Ack, s.Interrupted = trip.Token, true
	s.Supplies.Bag[736] = 0
	s.Travel.LastThreat = now
	if v.Step(now, h, s).Action != "deferred" {
		t.Fatal("interruption")
	}
	s.Interrupted = false
	if v.Step(now.Add(5*time.Second), h, s).Action != "deferred" {
		t.Fatal("recent threat")
	}
	if v.Step(now.Add(6*time.Second), h, s).Action != "walk" {
		t.Fatal("missing fallback")
	}
}

func TestSupplyLimits(t *testing.T) {
	s := supplyFixture()
	s.Market.CarryRoom = 58
	s.Market.Offers[1].Protected = 2000
	s.Market.Offers = append(s.Market.Offers, Offer{"B", 4, 1061, 1, 0})
	o := s.Supplies.Order(20, s.Market)
	if len(o.Baskets) != 1 || len(o.Baskets[0].Lines) != 2 || o.Baskets[0].Lines[1].Amount != 4 {
		t.Fatal(o)
	}
	if len(s.Supplies.Bag) > 0 {
		t.Fatal("inventory mutation")
	}
	if s.Supplies.Kit(19, nil).Potions.ID != 1060 {
		t.Fatal("wrong low level potion")
	}
	var v Visit
	s.Fighting, s.TargetAlive = true, true
	s.Hunt.Recovery.HP = 10
	s.Supplies.Bag[1540] = 1
	h := Hunter{ID: 2, Level: 20}
	now := time.Unix(2000, 0)
	cmd := v.Step(now, h, s)
	if cmd.Item != 1540 || cmd.Token == 0 || v.Step(now, h, s).Action != "wait" {
		t.Fatal(cmd)
	}
	s.Ack = cmd.Token
	v.Step(now, h, s)
	s.Potions.ActiveHot = true
	if v.Step(now, h, s).Action != "wait" {
		t.Fatal("overlapping effect")
	}
}

func TestVisitRechecksOnArrival(t *testing.T) {
	s := supplyFixture()
	h := Hunter{ID: 5, Level: 20}
	var v Visit
	now := time.Unix(123, 0)
	cmd := v.Step(now, h, s)
	if cmd.Action != "walk" {
		t.Fatal(cmd)
	}
	s.Ack = cmd.Token
	s.Travel.AtTown = true
	s.Travel.AtCounter = true
	if v.Step(now, Hunter{ID: 6, Level: 20}, s).Action != "wait" || v.pending != cmd.Token {
		t.Fatal("wrong actor took over visit")
	}
	v.Step(now, h, s)
	s.Supplies.Wallet = 80
	s.Market.Offers[0].Price = 70
	got := v.Step(now.Add(4*time.Second), h, s)
	if got.Action != "buy" || len(got.Buy.Lines) != 2 || got.Buy.Lines[0].Price != 70 || got.Buy.Lines[0].Amount != 1 || got.Buy.Lines[1].Item != 1835 || got.Buy.Lines[1].Amount != 1 {
		t.Fatal(got)
	}
}

func TestUnaffordableTripKeepsHunting(t *testing.T) {
	s := supplyFixture()
	h := Hunter{ID: 5, Level: 20}
	s.Hunt.Targets = []Mob{{ID: 7, Attackable: true, Matchup: Matchup{Eligible: true}}}
	s.Travel.Road = Road{Known: true, Hours: 20, MoneyPrice: 0.0001}
	v := Visit{}
	if got := v.Step(time.Unix(1, 0), h, s); got.Action != "hunt" || got.TargetID != 7 {
		t.Fatal(got)
	}
}
