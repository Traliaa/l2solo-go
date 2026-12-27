// Direct player-to-bot bargaining from L2Solo a09aef1 BotNegotiationService.
// One Negotiation per bot session. Only authoritative game events supply
// stock, relationship, funds, trade identity and completion.
package population

import (
	"math"
	"strings"
	"time"
)

type BargainStock struct {
	Instance, Amount, Base, Listed, ListedCount, Line int64
	Revision                                          uint64
	Item                                              int
	Kind                                              string
	Equipped, Reserved, Quest                         bool
}
type BargainView struct {
	Memory                        *SocialMemory
	PlayedHours                   *float64
	Player                        int64
	Online, Projection, Companion bool
	Leader                        int64
	Plan, Drive, Relationship     string
	Distance, AdenaRate           float64
	Funds                         int64
	Stock                         BargainStock
}
type PriceBounds struct{ Minimum, Desired, Maximum int64 }

func (s BargainView) scale(n int64) int64 {
	rate := s.AdenaRate
	if rate == 0 {
		rate = 1
	}
	return int64(min(float64(math.MaxInt32), max(1, math.Floor(float64(n)*max(.01, rate)))))
}
func (h Hunter) BargainPrices(s BargainView) PriceBounds {
	traits := Traits{Caution: .5, Ambition: .5, Assertiveness: .5}
	if h.Persona != nil {
		traits = *h.Persona
	}
	caution := min(1, max(0, traits.Caution))
	ambition := min(1, max(0, traits.Ambition))
	assertive := min(1, max(0, traits.Assertiveness))
	relation := map[string]float64{"trusted": -.08, "friendly": -.04, "wary": .06, "familiar": -.01}[s.Relationship]
	ceiling := s.scale(1000000000)
	if s.Stock.Listed > 0 {
		drive, discount := .02, 0.0
		switch s.Drive {
		case "wealth":
			drive = .08
		case "social":
			drive = -.03
			discount = -.02
		}
		ref := float64(s.Stock.Listed)
		floor := max(1, int64(math.Floor(ref*min(.98, max(.65, .72+caution*.12+drive+relation)))))
		want := max(floor, int64(math.Round(ref*min(1, max(.90, 1+relation+discount)))))
		return PriceBounds{floor, want, ceiling}
	}
	ref := float64(s.scale(max(1, s.Stock.Base)))
	drive := .02
	switch s.Drive {
	case "wealth":
		drive = .06
	case "social":
		drive = -.04
	}
	floor := max(1, int64(math.Floor(ref*(.72+caution*.08+relation*.35))))
	ceiling = min(ceiling, max(floor, int64(math.Ceil(ref*(1.18+ambition*.10+assertive*.08+max(0, relation))))))
	want := max(floor, min(ceiling, int64(math.Round(ref*(1+drive+relation+assertive*.04)))))
	return PriceBounds{floor, want, ceiling}
}

type Negotiation struct {
	Bot, Player, Instance, Quantity, Unit, Line, TradeID int64
	Revision                                             uint64
	Item, Round                                          int
	Bounds                                               PriceBounds
	State                                                string
	Expires                                              time.Time
}

func (n Negotiation) Total() int64 { return n.Unit * n.Quantity }
func (n Negotiation) active(now time.Time) bool {
	switch n.State {
	case "trade_open", "publishing":
		return true
	case "open", "countered", "accepted":
		return now.Before(n.Expires)
	}
	return false
}
func (i BargainStock) safe() bool {
	return i.Instance > 0 && i.Item > 0 && i.Item != 57 && i.Amount > 0 && !i.Equipped && !i.Quest && !i.Reserved && !strings.HasSuffix(i.Kind, ".Quest")
}
func (n Negotiation) valid(i BargainStock) bool {
	return i.safe() && i.Instance == n.Instance && i.Item == n.Item && i.Amount >= n.Quantity &&
		(n.Revision == 0 || n.Revision == i.Revision && n.Line == i.Line && i.ListedCount >= n.Quantity)
}

// Quote rounds the requested quantity into [1,100]. A nil total asks the
// bot to name its price. The returned string is the upstream reason code.
func (n *Negotiation) Quote(now time.Time, h Hunter, s BargainView, amount int64, total *int64) string {
	if h.ID <= 0 || s.Player <= 0 || s.Player == h.ID || !s.Online {
		return "invalid_pair"
	}
	if s.Plan != "merchant" && s.Plan != "following" && !s.Companion {
		return "bot_not_trading"
	}
	if s.Companion && s.Leader != s.Player {
		return "not_authorized_relationship"
	}
	if !s.Projection && !(s.Distance >= 0 && s.Distance <= 1500) {
		return "too_far"
	}
	if n.active(now) {
		return "negotiation_active"
	}
	i := s.Stock
	amount = max(1, min(100, amount))
	if s.Plan == "merchant" {
		if !s.Projection || i.Revision == 0 {
			return "merchant_store_unavailable"
		}
		if i.Listed <= 0 || i.Listed > math.MaxInt32 || i.Line <= 0 {
			return "item_not_listed"
		}
		if i.ListedCount < amount {
			return "insufficient_listed_stock"
		}
	} else {
		i.Listed = 0
		i.Revision = 0
		i.Line = 0
		s.Stock = i
	}
	if !i.safe() {
		return "item_not_negotiable"
	}
	if i.Amount < amount {
		return "insufficient_stock"
	}
	if s.Memory != nil {
		s.Relationship = s.Memory.Snapshot(h.ID, s.Player, now, s.PlayedHours).Relationship()
	}
	bounds := h.BargainPrices(s)
	state, reason, unit := "open", "quoted", bounds.Desired
	if total != nil {
		if *total < 1 || *total > (1<<53)-1 || *total%amount != 0 {
			return "price_must_be_whole_unit"
		}
		if *total/amount >= bounds.Minimum {
			unit = min(s.scale(1000000000), *total/amount)
			reason = "player_offer_in_range"
		} else {
			state = "countered"
			reason = "player_offer_too_low"
		}
	}
	*n = Negotiation{Bot: h.ID, Player: s.Player, Instance: i.Instance, Quantity: amount, Unit: unit, Line: i.Line, Revision: i.Revision, Item: i.Item, Bounds: bounds, State: state, Expires: now.Add(90 * time.Second)}
	return reason
}

// Respond returns a request to the adapter for republish or trade_open.
// Neither an accepted price nor a successful republish moves any money.
func (n *Negotiation) Respond(now time.Time, s BargainView, action string, total *int64, tradeID int64) string {
	if n.Player != s.Player || !s.Online || n.Player <= 0 {
		return "no_active_negotiation"
	}
	if !n.active(now) {
		switch n.State {
		case "open", "accepted", "countered":
			n.State = "expired"
			return "ttl_expired"
		}
		return "no_active_negotiation"
	}
	if !n.valid(s.Stock) {
		n.State = "expired"
		return "stock_changed"
	}
	if n.State == "publishing" || n.State == "trade_open" {
		return "price_already_accepted"
	}
	if action == "decline" {
		n.State = "declined"
		return "declined"
	}
	if action == "open" {
		if n.Revision != 0 {
			return "merchant_uses_store"
		}
		if n.State != "accepted" {
			return "price_not_accepted"
		}
		if s.Funds < n.Total()+1000 {
			return "insufficient_funds"
		}
		if tradeID <= 0 {
			return "negotiation_missing"
		}
		n.State = "trade_open"
		n.TradeID = tradeID
		return "native_trade_open"
	}
	if n.State == "accepted" {
		return "price_already_accepted"
	}
	if action != "counter" && action != "accept" {
		return "invalid_action"
	}
	if action == "counter" && n.Round >= 3 {
		return "round_limit"
	}
	if total != nil {
		if *total < n.Bounds.Minimum*n.Quantity || *total > n.Bounds.Maximum*n.Quantity {
			return "price_out_of_bounds"
		}
		if *total%n.Quantity != 0 {
			return "price_must_be_whole_unit"
		}
		n.Unit = *total / n.Quantity
	}
	if action == "counter" {
		if total == nil {
			return "price_out_of_bounds"
		}
		n.Round++
		n.State = "countered"
		return "counter_offer"
	}
	if n.Revision != 0 {
		n.State = "publishing"
		return "republish"
	}
	n.State = "accepted"
	return "price_accepted"
}

// The store adapter binds its receipt to the exact pending store edit.
func (n *Negotiation) Published(expected Negotiation, ok bool) bool {
	if n.State != "publishing" || *n != expected {
		return false
	}
	n.State = "countered"
	if ok {
		n.State = "completed"
	}
	return true
}

type ExchangeLine struct {
	Instance int64
	Item     int
	Amount   int64
}

func (n Negotiation) Validate(player, tradeID int64, stock BargainStock, given, received []ExchangeLine) string {
	if n.State != "trade_open" || player != n.Player || tradeID != n.TradeID {
		return "negotiation_missing"
	}
	if !n.valid(stock) {
		return "stock_changed"
	}
	if len(given) != 1 || given[0].Instance != n.Instance || given[0].Item != n.Item || given[0].Amount != n.Quantity {
		return "negotiated_item_mismatch"
	}
	if len(received) != 1 || received[0].Item != 57 || received[0].Amount != n.Total() {
		return "negotiated_price_mismatch"
	}
	return "ok"
}
func (n *Negotiation) Finish(player, tradeID int64, completed bool) bool {
	if n.State != "trade_open" || n.Player != player || n.TradeID != tradeID {
		return false
	}
	n.State = "cancelled"
	if completed {
		n.State = "completed"
	}
	return true
}
