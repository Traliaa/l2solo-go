// Adapted from BotTownTravel.request, ShoppingState.scheduleRestock and
// HuntingState. One Visit per solo actor. Time and acknowledgements are inputs.
package population

import "time"

type Travel struct {
	Road                                        Road
	Distance                                    float64
	AtTown, AtCounter, ArrivalPending, WalkHeld bool
	Combat, Casting, ForceScroll                bool
	LastThreat, RetryAt                         time.Time
}

func (t Travel) blocked(now time.Time) bool {
	return t.Combat || t.Casting || t.ArrivalPending || now.Before(t.RetryAt) ||
		!t.LastThreat.IsZero() && now.Sub(t.LastThreat) <= 5*time.Second
}
func (t Travel) method(now time.Time, s Supplies) string {
	if t.blocked(now) {
		return "deferred"
	}
	if !t.AtTown && !s.Rates.Closed && (t.ForceScroll || t.Distance > 2500) {
		if s.Bag[EscapeScroll] > 0 && s.Wallet >= t.Road.Fee {
			return "escape"
		}
		if t.ForceScroll {
			return "unpaid"
		}
	}
	if !t.AtTown && t.ForceScroll && s.Rates.Closed {
		return "unpaid"
	}
	if !t.AtTown && t.WalkHeld {
		return "deferred"
	}
	return "walk"
}

type SupplyView struct {
	Execution *ExecutionView
	Economy   *EconomyView
	// A positive, monotonically increasing revision of the economic decision.
	Revision              uint64
	Supplies              Supplies
	Market                Market
	Travel                Travel
	Hunt                  HuntView
	Potions               PotionView
	Fighting, TargetAlive bool
	// Result of the command identified by Ack. A sale or purchase acknowledgement
	// must include a fresh post-transaction inventory and wallet in Supplies.
	Ack         uint64
	Failed      bool
	Interrupted bool // server cancelled a travel cast during combat
}

type Command struct {
	Changes   []LineChange
	Bid       *BidOrder
	AskStamps map[int64]PriceStamp
	Purchase  *Purchase
	List      []SaleLine
	Version   uint64
	Equip     []EquipChange
	Craft     *CraftOrder
	Sell      []SaleLine
	Intent
	Token uint64
	Town  string
	Item  int
	Fee   int64
	Cast  time.Duration
	Buy   Basket
	Event string
}

type Visit struct {
	execution                 executionState
	actor                     int64
	revision, serial, pending uint64
	town, phase               string
	attempt                   int
	started                   time.Time
	baskets                   []Basket
}

func (v *Visit) issue(action string) Command {
	v.serial++
	v.pending = v.serial
	return Command{Intent: Intent{Action: action}, Token: v.pending, Town: v.town}
}
func (v *Visit) drink(id int) Command {
	v.phase = "drink"
	cmd := v.issue("drink")
	cmd.Item = id
	return cmd
}

func (v *Visit) begin(now time.Time) {
	v.phase = "counter"
	v.attempt++
	v.started = now
	v.baskets = nil
}

func (v *Visit) finish(failed bool) Command {
	event := "goal_done:visit"
	if failed {
		event = "goal_failed:visit"
	}
	*v = Visit{execution: v.execution, actor: v.actor, revision: v.revision, serial: v.serial}
	// Hunting picks the next field from a new snapshot, never a saved position.
	return Command{Intent: Intent{Action: "resume_hunt", Replan: true}, Event: event}
}

func (s SupplyView) plan(h Hunter) (Order, EconomyPlan) {
	m := s.Market
	var p EconomyPlan
	if s.Economy != nil {
		p = h.PlanEconomy(s.Supplies, m, *s.Economy)
		s.protectEquipment(h, &p)
		protected := p.Budget.Protected
		if r := s.Economy.Routes; r != nil {
			escrow := min(max(0, s.Supplies.Wallet), max(0, r.Escrow))
			s.Supplies.Wallet -= escrow
			protected = max(0, protected-escrow)
		}
		m.Offers = append([]Offer(nil), m.Offers...)
		for i := range m.Offers {
			m.Offers[i].Protected = max(m.Offers[i].Protected, protected)
		}
	}
	return s.Supplies.Order(h.Level, m), p
}

func (v *Visit) atCounter(now time.Time, p EconomyPlan) Command {
	if len(p.Sell) > 0 {
		v.phase = "sale"
		cmd := v.issue("sell")
		cmd.Sell = p.Sell
		return cmd
	}
	v.begin(now)
	return Command{Intent: Intent{Action: "wait"}}
}

func (v *Visit) counter(now time.Time, h Hunter, s SupplyView) Command {
	wait := Command{Intent: Intent{Action: "wait"}}
	if v.phase == "counter" {
		if now.Sub(v.started) < 4*time.Second {
			return wait
		}
		if !s.Travel.AtCounter || !s.Travel.AtTown || s.Market.Town != v.town {
			return v.finish(true)
		}
		order, _ := s.plan(h)
		v.baskets = order.Baskets
		v.phase = "buy"
	}
	if v.phase == "buy" && len(v.baskets) > 0 {
		if !s.Travel.AtCounter || !s.Travel.AtTown || s.Market.Town != v.town {
			return v.finish(true)
		}
		cmd := v.issue("buy")
		cmd.Buy = v.baskets[0]
		return cmd
	}
	if now.Sub(v.started) < 9*time.Second {
		return wait
	}
	failed := v.phase == "retry"
	if failed && v.attempt < 3 {
		v.begin(now)
		return Command{Intent: Intent{Action: "shopping_retry"}, Town: v.town}
	}
	return v.finish(failed)
}

// Step emits a paid command once. A travel acknowledgement confirms physical
// arrival, not cast start. The server alone consumes the scroll or Adena.
func (v *Visit) Step(now time.Time, h Hunter, s SupplyView) Command {
	wait := Command{Intent: Intent{Action: "wait"}}
	if h.ID <= 0 || v.actor != 0 && h.ID != v.actor {
		return wait
	}
	v.actor = h.ID
	if v.phase == "equipment" {
		if s.Ack != v.pending {
			return wait
		}
		v.phase, v.pending = "", 0
		event := "equipment_ack"
		if s.Failed || s.Interrupted {
			event = "equipment_failed"
		}
		return Command{Intent: Intent{Action: "replan", Replan: true}, Event: event}
	}
	if h.Level <= 0 || s.Hunt.Recovery.HP <= 0 {
		if v.phase != "" {
			return v.finish(true)
		}
		return wait
	}
	s.Travel.Combat = s.Travel.Combat || s.Fighting
	if v.pending != 0 {
		if s.Ack != v.pending {
			return wait
		}
		v.pending = 0
		if v.phase == "drink" {
			v.phase = ""
			return wait
		}
		if v.phase == "sale" {
			if s.Failed {
				return v.finish(true)
			}
			v.begin(now)
			return wait
		}
		if v.phase == "trip" {
			if s.Interrupted {
				*v = Visit{execution: v.execution, actor: v.actor, serial: v.serial, revision: v.revision - 1}
				return Command{Intent: Intent{Action: "deferred"}}
			}
			if s.Failed || !s.Travel.AtTown || s.Market.Town != v.town {
				return v.finish(true)
			}
			v.phase = "arrived"
		} else if s.Failed {
			v.phase = "retry"
			v.baskets = nil
		} else {
			v.baskets = v.baskets[1:]
		}
	}
	if v.phase == "arrived" {
		if !s.Travel.AtTown || s.Market.Town != v.town {
			return v.finish(true)
		}
		if !s.Travel.AtCounter && !s.Travel.blocked(now) {
			return Command{Intent: Intent{Action: "approach"}, Town: v.town}
		}
		if s.Travel.blocked(now) {
			return wait
		}
		_, p := s.plan(h)
		return v.atCounter(now, p)
	}
	if v.phase != "" {
		if s.Travel.blocked(now) {
			return wait
		}
		return v.counter(now, h, s)
	}
	p := s.Potions
	p.Bag = s.Supplies.Bag
	p.Casting = p.Casting || s.Travel.Casting
	if s.Travel.Combat {
		if s.TargetAlive {
			if id := h.CombatPotion(s.Hunt.Recovery, p); id != 0 {
				return v.drink(id)
			}
		}
		return wait
	}
	x := s.Execution
	if x != nil && x.Negotiation != nil && x.Negotiation.Bot == h.ID && x.Negotiation.active(now) {
		return wait
	}
	if v.execution.awaitingSnapshot && x == nil || x != nil && x.Version <= v.execution.version {
		return wait
	}
	v.execution.awaitingSnapshot = false
	if x != nil && !s.Travel.Casting && !s.Travel.ArrivalPending && (v.execution.lastCheck.IsZero() || now.Sub(v.execution.lastCheck) >= 5*time.Second) {
		v.execution.lastCheck = now
		if changes := s.upgrades(h); len(changes) > 0 {
			return v.sendGear(s, Command{Intent: Intent{Action: "equip"}, Equip: changes})
		}
	}
	var plan EconomyPlan
	if s.Revision > v.revision || x != nil {
		var order Order
		order, plan = s.plan(h)
		if s.Revision > v.revision {
			cleanup := plan.Cleanup != "" && len(plan.Sell) > 0 && s.Market.Town != "" && s.Travel.Road.Known && s.Travel.Road.Fee >= 0
			if cleanup || order.Pays(s.Travel.Road) {
				method := s.Travel.method(now, s.Supplies)
				if method == "deferred" || method == "unpaid" {
					return Command{Intent: Intent{Action: method}}
				}
				v.town, v.revision = s.Market.Town, s.Revision
				if s.Travel.AtTown && s.Travel.AtCounter {
					return v.atCounter(now, plan)
				}
				v.phase = "trip"
				cmd := v.issue(method)
				if method == "escape" {
					cmd.Cast = 20 * time.Second
					cmd.Item = EscapeScroll
					cmd.Fee = s.Travel.Road.Fee
				}
				return cmd
			}
		}
	}
	if s.Travel.Casting || s.Travel.ArrivalPending {
		return wait
	}
	if id := h.RestPotion(s.Hunt.Recovery, p); id != 0 {
		return v.drink(id)
	}
	ready := x != nil && !s.Travel.blocked(now) && !h.NeedsRest(s.Hunt.Recovery) && !s.Hunt.Recovery.Resting
	if ready {
		if cmd, ok := s.tradeOrder(h, plan); ok {
			return v.sendGear(s, cmd)
		}
	}
	if x != nil && plan.Goal.ID != 0 {
		if ready && plan.Acquisition.Strategy == "craft" {
			if cmd, ok := s.craftOrder(plan.Goal); ok {
				return v.sendGear(s, cmd)
			}
		}
		return Command{Intent: s.gearHunt(h, plan.Acquisition)}
	}
	return Command{Intent: h.DecideHunt(s.Hunt)}
}
