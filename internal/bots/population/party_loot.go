// L2Solo a09aef1 PartyAgreement, CraftMaterialParty.remaining,
// PartyLootAllocator and PartyStay. No currency or inventory mutations.
package population

import (
	"maps"
	"math"
	"slices"
	"strings"
)

type PartyDrop struct {
	Source int64
	Item   Loot
	Spoil  bool
}
type MaterialShare struct {
	Owner                       int64
	Item, Target, UnsealSource  int
	Required, Stored, Collected int64
	Quota                       *int64
}
type LootAgreement struct {
	Mode        string // empty means finders keepers with gear upgrades
	Cursor      int
	Materials   []MaterialShare
	FundedPayer int64
	FundedItem  int
}

func (p Party) Agreement(affinity, roll float64) LootAgreement {
	empathy, commit := .5, .5
	if t := p.Leader().Persona; t != nil {
		empathy = min(1, max(0, t.Empathy))
		commit = min(1, max(0, t.Commitment))
	}
	need := 1 + empathy + max(0, affinity)
	// Round the weighted draw before subtraction, as in JS (avoid fused multiply-add).
	remaining := float64(min(.999999, max(0, roll))*(need+(1+(1-commit))+(1+commit))) - need
	mode := "turn"
	if remaining < 0 {
		mode = "need"
	} else if remaining < 1+(1-commit) {
		mode = "random"
	}
	return LootAgreement{Mode: mode}
}

type LootMember struct {
	Bag              Inventory
	Target, Received int // active gear plan and previous transfers
	Caster           bool
	Compatible       map[int]UpgradeItem // includes owned templates
}

func (m LootMember) gearScore(item Loot) float64 {
	g, ok := m.Compatible[item.Item]
	if !ok || !strings.HasPrefix(item.Kind, "Armor.") && !strings.HasPrefix(item.Kind, "Weapon.") {
		return math.Inf(-1)
	}
	value := g.score(m.Caster)
	current := 0.
	for id, n := range m.Bag {
		other, ok := m.Compatible[id]
		if !ok || n <= 0 || other.slot() != g.slot() {
			continue
		}
		score := other.score(m.Caster)
		if other.Grade == g.Grade && (score > value || score == value && other.Base >= g.Base) {
			return math.Inf(-1)
		}
		current = max(current, score)
	}
	priority := g.priority()
	if g.Slot == 8 {
		priority = 4
	}
	score := float64(priority)*max(1, value-current+2) - float64(m.Received)*.01
	if g.ID == m.Target {
		score += 100000
	}
	return score
}

type LootView struct {
	Members map[int64]LootMember
	Fits    func(int64, Inventory, Loot) bool
	Need    func(int64, Inventory, int) float64
	Roll    func() float64
}
type LootAward struct {
	From, To int64
	Item     Loot
}
type LootResult struct {
	Agreement    LootAgreement
	Awards       []LootAward
	Ground       []PartyDrop
	GearReceived map[int64]int
}

// Allocate processes the confirmed drops in roster order. The read-only
// callbacks see the projected bag including earlier awards of this round.
func (p Party) Allocate(drops []PartyDrop, a LootAgreement, v LootView) (LootResult, bool) {
	if len(p) < 2 || len(p) > 9 || v.Fits == nil || !slices.Contains([]string{"", "turn", "need", "random"}, a.Mode) || len(a.Materials) > 5 {
		return LootResult{}, false
	}
	if a.Mode == "need" && v.Need == nil || (a.Mode == "need" || a.Mode == "random") && v.Roll == nil {
		return LootResult{}, false
	}
	members := map[int64]LootMember{}
	for _, b := range p {
		m, ok := v.Members[b.ID]
		if !ok || b.ID <= 0 || members[b.ID].Bag != nil {
			return LootResult{}, false
		}
		m.Bag = maps.Clone(m.Bag)
		if m.Bag == nil {
			m.Bag = Inventory{}
		}
		members[b.ID] = m
	}
	for _, d := range drops {
		if members[d.Source].Bag == nil || d.Item.Item <= 0 || d.Item.Amount <= 0 {
			return LootResult{}, false
		}
	}
	a.Materials = slices.Clone(a.Materials)
	a.Cursor = max(0, a.Cursor)
	out := LootResult{GearReceived: map[int64]int{}}
	fits := func(id int64, item Loot) bool {
		bag := members[id].Bag
		return bag != nil && bag[item.Item] <= math.MaxInt64-item.Amount && v.Fits(id, bag, item)
	}
	give := func(from, to int64, item Loot) {
		members[to].Bag[item.Item] += item.Amount
		out.Awards = append(out.Awards, LootAward{from, to, item})
		if a.Mode == "" && from != to {
			out.GearReceived[to]++
		}
	}
	for _, source := range p {
		for _, d := range drops {
			if d.Source != source.ID {
				continue
			}
			item := d.Item
			if a.Mode != "" {
				for i := range a.Materials {
					g := &a.Materials[i]
					m := members[g.Owner]
					if g.Item != item.Item || g.Target <= 0 || m.Target != g.Target || m.Bag[g.Target] > 0 || m.Bag[g.UnsealSource] > 0 {
						continue
					}
					part := item
					part.Amount = min(item.Amount, g.Required-m.Bag[g.Item]-g.Stored)
					if g.Quota != nil {
						part.Amount = min(part.Amount, *g.Quota-g.Collected)
					}
					if part.Amount <= 0 || !fits(g.Owner, part) {
						continue
					}
					give(d.Source, g.Owner, part)
					g.Collected += part.Amount
					item.Amount -= part.Amount
				}
			}
			if item.Amount == 0 {
				continue
			}
			var fitting []int64
			for _, b := range p {
				if fits(b.ID, item) {
					fitting = append(fitting, b.ID)
				}
			}
			id := a.recipient(d, fitting, p, members, v)
			if !slices.Contains(fitting, id) {
				d.Item = item
				out.Ground = append(out.Ground, d)
				continue
			}
			give(d.Source, id, item)
		}
	}
	out.Agreement = a
	return out, true
}

func (a *LootAgreement) recipient(d PartyDrop, fit []int64, p Party, members map[int64]LootMember, v LootView) int64 {
	if a.Mode == "" {
		best, id := math.Inf(-1), d.Source
		for _, candidate := range fit {
			s := members[candidate].gearScore(d.Item)
			if s > best || s == best && !math.IsInf(s, -1) && candidate < id {
				best, id = s, candidate
			}
		}
		return id
	}
	if a.FundedItem == d.Item.Item && members[a.FundedPayer].Bag != nil {
		return a.FundedPayer
	}
	if d.Spoil {
		return d.Source
	}
	if a.Materials != nil || a.Mode == "turn" {
		for range p {
			next := p[a.Cursor%len(p)].ID
			a.Cursor++
			if slices.Contains(fit, next) {
				return next
			}
		}
		return 0
	}
	if len(fit) == 0 {
		return 0
	}
	if a.Mode == "need" {
		best := -1.
		var tied []int64
		for _, id := range fit {
			s := max(0, v.Need(id, members[id].Bag, d.Item.Item))
			if s > best {
				tied = nil
				best = s
			}
			if s == best {
				tied = append(tied, id)
			}
		}
		if len(tied) > 0 {
			fit = tied
		} else if slices.Contains(fit, d.Source) {
			return d.Source
		}
	}
	return fit[min(len(fit)-1, max(0, int(v.Roll()*float64(len(fit)))))]
}

type StayFacts struct {
	Dead, Outleveled, RequiredObjective, NeedEnded, StillRequired, ClanDuty, SoloSooner bool
	BridgeReason, BagReason                                                             string
}
type StayDecision struct{ Answer, Reason string }

func (f StayFacts) Decide() StayDecision {
	switch {
	case f.Dead:
		return StayDecision{"stay", "stay"}
	case f.BridgeReason != "":
		return StayDecision{"leave", f.BridgeReason}
	case f.Outleveled:
		return StayDecision{"leave", "party_outleveled"}
	case f.RequiredObjective && f.NeedEnded && !f.StillRequired:
		return StayDecision{"leave", "party_objective_complete"}
	case f.BagReason != "" && (!f.ClanDuty || f.BagReason == "inventory_capacity" || f.BagReason == "inventory_overweight"):
		return StayDecision{"trip", "bag_full"}
	case f.SoloSooner:
		return StayDecision{"leave", "solo_sooner"}
	default:
		return StayDecision{"stay", "stay"}
	}
}

// Continuation rechecks experience eligibility at the members' current levels.
// A short roster may recruit again before attempting another pull.
func (p Party) Continuation(facts map[int64]StayFacts) (Party, map[int64]StayDecision) {
	eligible := p.Rewards(nil)
	var remaining Party
	decisions := map[int64]StayDecision{}
	for _, b := range p {
		f := facts[b.ID]
		_, ok := eligible[b.ID]
		f.Outleveled = f.Outleveled || !ok
		d := f.Decide()
		decisions[b.ID] = d
		if d.Answer == "stay" {
			remaining = append(remaining, b)
		}
	}
	return remaining, decisions
}

// PartySettlement is a single proposed commit. Facts and bags must reflect
// the confirmed combat outcome, including consumables already spent.
type PartySettlement struct {
	HuntResult
	Loot LootResult
}

func (p Party) Settle(prev HuntProgress, pos map[int64]PartyPosition, r HuntRound, drops []PartyDrop, a LootAgreement, v LootView) (PartySettlement, bool) {
	if len(drops) > 0 && len(r.Kills) == 0 {
		return PartySettlement{}, false
	}
	hunt, ok := p.Resolve(prev, pos, r)
	if !ok {
		return PartySettlement{}, false
	}
	loot := LootResult{Agreement: a}
	if len(drops) > 0 {
		loot, ok = p.Allocate(drops, a, v)
		if !ok {
			return PartySettlement{}, false
		}
	}
	return PartySettlement{hunt, loot}, true
}
