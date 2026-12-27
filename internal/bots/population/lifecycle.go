// Package population proposes solo cold/hot transitions. Adapted to Go from
// pmbstyle/L2Solo a09aef1 PopulationService, HotActivation and Cooldown
// (Apache-2.0). World ownership and persistence stay with the server.
package population

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"l2solo/internal/botconfig"
)

type Policy struct {
	Enabled                       bool
	Radius, CooldownRadius        float64
	MaxActivations, CooldownBatch int
	Grace                         time.Duration
}

// FromProfile reads the two scan settings exposed in the existing catalog.
// Other defaults come from PopulationConfig.js.
func FromProfile(v botconfig.Values) Policy {
	radius, _ := strconv.ParseFloat(v["BotPopulation.activationRadius"], 64)
	limit, _ := strconv.Atoi(v["BotPopulation.maxActivationsPerScan"])
	return Policy{Enabled: v.On("BotPopulation.enabled"), Radius: radius, MaxActivations: limit,
		CooldownRadius: 9000, CooldownBatch: 20, Grace: 120 * time.Second}
}

type Point struct{ X, Y int32 }

func (p Point) distance(q Point) float64 {
	x, y := float64(p.X)-float64(q.X), float64(p.Y)-float64(q.Y)
	return math.Sqrt(x*x + y*y)
}

type Player struct {
	ID int64
	At Point
}
type Cold struct {
	FloorBlocked                                     bool // relative to the player passed to Near
	ID                                               int64
	At                                               Point
	Activity                                         string
	SupplyErrand, CraftShop, MammonReturn, NeedsRest bool
	Grouped, Encounter                               bool
}

func (c Cold) candidate() bool {
	if c.FloorBlocked || c.ID <= 0 || c.Grouped || c.Encounter || c.SupplyErrand {
		return false
	}
	switch c.Activity {
	case "pk_hunting", "traveling", "merchant":
		return false
	case "crafting":
		return c.CraftShop
	}
	return true
}

// For near_player, readyOnActivation is always true.
func (c Cold) plan() string {
	if c.NeedsRest {
		return "hunting"
	}
	switch c.Activity {
	case "shopping":
		return "shopping"
	case "crafting":
		if c.MammonReturn {
			return "shopping"
		}
		return "merchant"
	default:
		return "hunting"
	}
}

// Hot describes a bot with a live actor. Party and encounter handoffs are
// coordinated separately and must never be attempted as solo transitions.
type Hot struct {
	ID                                                                            int64
	At                                                                            Point
	Since                                                                         time.Time
	Plan                                                                          string
	Grouped, Encounter, ChatArrival, SiegeParty, PKProfile                        bool
	ColdMarket, ColdCraft, ClanQuest, Companion, Following                        bool
	Paused, CompetitionCommit, Defense, Revenge, Provocation                      bool
	ClanAmbition, ReturningSupply, Trade, ActiveTrade, Negotiation, Dead, Visible bool
}

func (h Hot) automatic() bool {
	if h.ID <= 0 || h.Grouped || h.Encounter || h.ChatArrival || h.SiegeParty {
		return false
	}
	if h.Plan == "merchant" && !h.ColdMarket && !h.ColdCraft {
		return false
	}
	return !h.PKProfile && h.Plan != "pk_hunting" && !h.ClanQuest && !h.Companion && !h.Following
}

// HoldReason runs after the batch cut, as in Cooldown.canCooldown.
func (h Hot) HoldReason() string {
	switch {
	case h.Paused:
		return "const_activity_paused"
	case h.CompetitionCommit:
		return "social_party_commit"
	case h.Defense || h.Revenge || h.Provocation:
		return "pvp_active"
	case h.Plan == "merchant" && !h.ColdMarket && !h.ColdCraft:
		return "merchant"
	case h.PKProfile || h.Plan == "pk_hunting":
		return "pk_active"
	case h.ClanQuest:
		return "player_clan_quest"
	case h.ClanAmbition:
		return "clan_ambition"
	case h.ReturningSupply:
		return "supply_errand_returning"
	case h.Companion || h.Following:
		return "player_party"
	case h.Trade || h.ActiveTrade:
		return "trade_active"
	case h.Negotiation:
		return "negotiation_active"
	case h.Dead:
		return "dead_visible_state"
	case h.Visible:
		return "visible_to_player"
	}
	return ""
}

// World is scoped to one scan. Near returns spatially indexed cold rows,
// nearest first (ID breaks ties), before eligibility and floor checks.
// HotBots returns unique current actors in session order. Each transition
// must revalidate the snapshot and return true only after ownership transfers.
// A refused cooldown must leave the live actor intact.
type World interface {
	Near(Player, float64, int) []Cold
	HotBots() []Hot
	Activate(Cold, Player, string) bool
	Cool(Hot) bool
}

type Result struct {
	Activated, Cooled []int64
	Held              map[int64]string
	More, Busy        bool
}

type Scanner struct{ running atomic.Bool }

// Scan is one policy tick. The caller provides the clock and scheduling.
func (s *Scanner) Scan(now time.Time, p Policy, players []Player, w World) Result {
	var result Result
	if !p.Enabled || !(p.Radius > 0) || math.IsInf(p.Radius, 0) || p.MaxActivations <= 0 || p.CooldownBatch <= 0 {
		return result
	}
	if !s.running.CompareAndSwap(false, true) {
		return Result{Busy: true}
	}
	defer s.running.Store(false)
	active := result.activate(p, players, w)
	result.cool(now, p, players, w, active)
	return result
}

func (result *Result) activate(p Policy, players []Player, w World) map[int64]bool {
	active := make(map[int64]bool)
	ambient := 0
	for _, player := range players {
		rows := w.Near(player, p.Radius, 100)
		rows = rows[:min(100, len(rows))]
		// Craft stations precede ordinary bots and consume no ambient slots.
		for _, craft := range []bool{true, false} {
			for _, c := range rows {
				if active[c.ID] || (c.Activity == "crafting") != craft || !c.candidate() || c.At.distance(player.At) > p.Radius {
					continue
				}
				if !craft && ambient >= p.MaxActivations {
					result.More = true
					continue
				}
				if !w.Activate(c, player, c.plan()) {
					continue
				}
				active[c.ID] = true
				result.Activated = append(result.Activated, c.ID)
				if !craft {
					ambient++
				}
			}
		}
	}
	return active
}

func (result *Result) cool(now time.Time, p Policy, players []Player, w World, active map[int64]bool) {
	type candidate struct {
		bot      Hot
		distance float64
	}
	var batch []candidate
	keep := max(p.CooldownRadius, p.Radius+1400)
	for _, h := range w.HotBots() {
		if active[h.ID] || !h.automatic() || (!h.Since.IsZero() && now.Sub(h.Since) < p.Grace) {
			continue
		}
		nearest := math.Inf(1)
		for _, player := range players {
			nearest = min(nearest, h.At.distance(player.At))
		}
		if nearest > keep {
			batch = append(batch, candidate{h, nearest})
		}
	}
	slices.SortStableFunc(batch, func(a, b candidate) int { return cmp.Compare(b.distance, a.distance) })
	for _, entry := range batch[:min(p.CooldownBatch, len(batch))] {
		h := entry.bot
		if reason := h.HoldReason(); reason != "" {
			if result.Held == nil {
				result.Held = make(map[int64]string)
			}
			result.Held[h.ID] = reason
			continue
		}
		if w.Cool(h) {
			result.Cooled = append(result.Cooled, h.ID)
		}
	}
}
