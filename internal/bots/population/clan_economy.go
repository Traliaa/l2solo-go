// L2Solo a09aef1 ClanContributionPolicy, ClanHall/Runtime and Repository,
// ClanWarehousePolicy and ClanWarehouseService.
package population

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

func (b ClanBot) generosity() float64 {
	t := b.traits(.5)
	return boundedTrait(((boundedTrait(t.Empathy)+boundedTrait(t.Commitment)+boundedTrait(t.Sociability))/3 - .4) / .3)
}
func (b ClanBot) rates(base float64, funded bool) (float64, float64) {
	if funded {
		return min(.35, base), 0
	}
	t := b.traits(.5)
	return min(.35, base+.15*b.generosity()), .35 * (boundedTrait(t.Commitment) + boundedTrait(t.Ambition)) / 2
}
func (b ClanBot) SpareGearPrice(market, available int64, friendly, saving bool) int64 {
	if friendly || market <= 0 {
		return 0
	}
	share := .25
	if !saving {
		share *= 1 - b.generosity()
	}
	price := int64(math.Floor(float64(market) * share))
	if price > available {
		return 0
	}
	return price
}

// FreeBudget excludes committed purchases. GearFunded includes the bot's
// own buy order escrow. Neither value is inferred from a gross wallet.
type ClanWallet struct {
	Adena, FreeBudget, OperatingReserve int64
	GearFunded                          bool
}
type EarningsCursor struct {
	HighWater, Contributed int64
	Invested               string
}
type DuesState struct {
	Clan, NextAt int64
	Offset       int
	Cursors      map[int64]EarningsCursor
}
type ClanPayment struct{ Member, Dues, Investment int64 }
type DuesPass struct {
	Next               DuesState
	Payments           []ClanPayment
	Total, LevelCredit int64
}
type FundingGoal struct {
	LevelPaid                  int64
	Hall, Round, HallShortfall int64 // shortfall is positive only when saving
}

func (c BotClan) payers() ([]ClanBot, float64) {
	var payers []ClanBot
	for _, b := range c.Members {
		if !b.Static && !b.Hot {
			payers = append(payers, b)
		}
	}
	slices.SortFunc(payers, func(a, b ClanBot) int { return cmp.Compare(a.ID, b.ID) })
	ambition := 0.
	for _, b := range payers {
		ambition += boundedTrait(b.traits(.5).Ambition)
	}
	return payers, .1 + .2*boundedTrait((ambition/float64(max(1, len(payers)))-.55)/.30)
}

// Dues proposes at most four settlements. Commit payments and the new
// cursor together against the same wallet and clan revisions.
func (c BotClan) Dues(at int64, previous DuesState, wallets map[int64]ClanWallet, goal FundingGoal) (DuesPass, bool) {
	if c.ID <= 0 || previous.Clan != 0 && previous.Clan != c.ID || at < previous.NextAt || previous.Offset < 0 || c.Level < 0 || c.Level > 5 {
		return DuesPass{}, false
	}
	payers, base := c.payers()
	for i, b := range payers {
		if b.ID <= 0 || b.Clan != 0 && b.Clan != c.ID || i > 0 && payers[i-1].ID == b.ID {
			return DuesPass{}, false
		}
	}
	end := min(len(payers), min(previous.Offset, len(payers))+4)
	next := DuesState{Clan: c.ID, Cursors: maps.Clone(previous.Cursors), Offset: end}
	if next.Cursors == nil {
		next.Cursors = map[int64]EarningsCursor{}
	}
	if end == len(payers) {
		next.NextAt = at + 3600000
		next.Offset = 0
	}
	pass := DuesPass{Next: next}
	target := ""
	short := int64(0)
	if c.Level <= 1 {
		target = fmt.Sprintf("level:%d", c.Level)
		short = max(0, levelCosts[c.Level].Amount-max(0, goal.LevelPaid))
	} else if goal.Hall > 0 && goal.HallShortfall > 0 {
		target = fmt.Sprintf("hall:%d:%d", goal.Hall, goal.Round)
		short = goal.HallShortfall
	}
	for i := previous.Offset; i < end; i++ {
		b := payers[i]
		w, ok := wallets[b.ID]
		if !ok || b.Busy || b.Leased {
			continue
		}
		cursor, known := next.Cursors[b.ID]
		if w.Adena < 0 || w.OperatingReserve < 0 || cursor.Contributed < 0 || cursor.HighWater < 0 || w.Adena > math.MaxInt64-cursor.Contributed {
			return DuesPass{}, false
		}
		wealth := w.Adena + cursor.Contributed
		earned := int64(0)
		if known {
			earned = max(0, wealth-cursor.HighWater)
		}
		free := max(0, min(w.FreeBudget, w.Adena-w.OperatingReserve))
		rate, fraction := b.rates(base, w.GearFunded)
		dues := min(free, int64(math.Floor(float64(earned)*rate)))
		invest := int64(0)
		if short > 0 && cursor.Invested != target {
			invest = min(short, int64(math.Floor(float64(free-dues)*fraction)))
			if invest > 0 {
				cursor.Invested = target
			}
		}
		amount := dues + invest
		if amount > 0 {
			if amount > math.MaxInt64-pass.Total {
				return DuesPass{}, false
			}
			pass.Payments = append(pass.Payments, ClanPayment{b.ID, dues, invest})
			pass.Total += amount
			short = max(0, short-amount)
			if c.Level <= 1 {
				pass.LevelCredit += amount
			}
		}
		cursor.HighWater = wealth
		cursor.Contributed += amount
		next.Cursors[b.ID] = cursor
	}
	return pass, true
}

type ClanStock struct {
	Demand, Stored, Personal  Inventory
	Resources, Books, Recipes map[int]bool
}
type ClanDeposit struct {
	Loot
	Reason string
}

// Deposits reserves a personal plan across stacks before ordering by instance.
func (v ClanStock) Deposits(items []Loot) []ClanDeposit {
	reserved := maps.Clone(v.Personal)
	seen := map[int64]bool{}
	var rows []ClanDeposit
	for _, item := range items {
		id := item.Item
		if item.Instance <= 0 || seen[item.Instance] || id <= 0 || item.Amount <= 0 {
			continue
		}
		seen[item.Instance] = true
		if reserved[id] > 0 {
			keep := min(item.Amount, reserved[id])
			reserved[id] -= keep
			item.Amount -= keep
		}
		if id == 57 || item.Amount <= 0 || item.Equipped || v.Books[id] || v.Demand[id] <= 0 {
			continue
		}
		reason := "material"
		switch {
		case v.Recipes[id]:
			reason = "recipe"
			item.Stackable = false
		case id == 1419:
			reason = "progression_item"
		case v.Resources[id], strings.HasPrefix(item.Kind, "Other.Material"), strings.HasPrefix(item.Kind, "Weapon."), strings.HasPrefix(item.Kind, "Armor."):
		default:
			continue
		}
		rows = append(rows, ClanDeposit{item, reason})
	}
	slices.SortFunc(rows, func(a, b ClanDeposit) int { return cmp.Compare(a.Instance, b.Instance) })
	selected := Inventory{}
	var out []ClanDeposit
	for _, row := range rows {
		id := row.Item
		row.Amount = min(row.Amount, v.Demand[id]-max(0, v.Stored[id])-selected[id])
		if row.Amount <= 0 {
			continue
		}
		selected[id] += row.Amount
		out = append(out, row)
		if len(out) == 8 {
			break
		}
	}
	return out
}
