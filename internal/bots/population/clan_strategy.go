// L2Solo a09aef1 ClanStrategyPolicy, ClanGoalPolicy, ClanGoalService,
// ClanRules, ClanLevelSpRepository and ClanEconomyService.
package population

import (
	"cmp"
	"math"
	"slices"
)

type ClanUpgrade struct {
	Member       int64
	Item, Slot   int
	Cost, Effort int64
	RaidSpot     string
}
type HallLot struct{ ID, Price int64 } // minimum bid plus maintenance
type ClanResources struct {
	Available                                Inventory // unreserved warehouse stock, including item 57
	LevelPaid, LeaderSP, Income, Maintenance int64
	ProofPrice, LevelBudget                  int64
	SourceLevel                              int
	Upgrades                                 []ClanUpgrade // active, unfulfilled plans
	Lots                                     []HallLot     // unowned lots
	OwnsHall                                 bool
}
type ClanStrategy struct {
	Objective         string
	Level, Members    int
	Roles             []string
	Upgrades          []ClanUpgrade
	Adena, Cost, Hall int64
}

func (s ClanStrategy) Allows(kind string) bool {
	switch s.Objective {
	case "":
		return true
	case "advance_clan":
		return kind == "level"
	case "equip_roster", "raid_preparation":
		return kind == "equipment"
	case "clan_hall":
		return kind == "hall" || kind == "hall_upgrade"
	default:
		return false
	}
}

type ClanReview struct {
	SelectedAt, ProgressAt, LastStallReviewAt, RetryAt, BlockedAt int64
	LeaderChanged, Failed, Blocked                                bool
}

func (r ClanReview) Due(now int64, status string) bool {
	if r.LeaderChanged || status != "active" {
		return true
	}
	if r.RetryAt > now {
		return false
	}
	if r.Failed || r.Blocked || r.BlockedAt > 0 && now-r.BlockedAt >= 300000 {
		return true
	}
	progress := cmp.Or(r.ProgressAt, r.SelectedAt)
	return now-r.SelectedAt >= 1800000 && now-progress >= 21600000 && r.LastStallReviewAt < progress+21600000
}

func (c BotClan) trialReady() bool {
	leader, ok := c.member(c.Leader)
	if !ok || leader.Level < 60 {
		return false
	}
	count := 0
	for _, b := range c.Members {
		if b.Level >= 60 {
			count++
		}
	}
	return count >= 4
}

func (c BotClan) upgradePriority(id int64) int {
	b, _ := c.member(id)
	switch b.Role {
	case "healer":
		return 0
	case "tank":
		return 1
	case "buffer":
		return 2
	}
	return 3
}
func (c BotClan) strategies(v ClanResources, caution float64) []ClanStrategy {
	var options []ClanStrategy
	if c.Level >= 0 && c.Level < 3 || c.Level == 3 && c.trialReady() {
		s := ClanStrategy{Objective: "advance_clan", Level: c.Level + 1}
		if c.Level < 2 {
			s.Cost = levelCosts[c.Level].Amount
		}
		options = append(options, s)
	}
	var upgrades []ClanUpgrade
	for _, u := range v.Upgrades {
		if _, ok := c.member(u.Member); ok && u.Item > 0 {
			upgrades = append(upgrades, u)
		}
	}
	slices.SortStableFunc(upgrades, func(a, b ClanUpgrade) int {
		return cmp.Or(cmp.Compare(c.upgradePriority(a.Member), c.upgradePriority(b.Member)), cmp.Compare(a.Effort, b.Effort), cmp.Compare(a.Member, b.Member))
	})
	if len(upgrades) > 0 {
		s := ClanStrategy{Objective: "equip_roster", Upgrades: upgrades[:min(3, len(upgrades))]}
		for _, u := range s.Upgrades {
			s.Cost += u.Cost
		}
		options = append(options, s)
		for _, u := range upgrades {
			if u.RaidSpot != "" {
				options = append(options, ClanStrategy{Objective: "raid_preparation", Upgrades: []ClanUpgrade{u}, Cost: u.Cost})
				break
			}
		}
	}
	if len(c.Members) < c.Capacity() {
		s := ClanStrategy{Objective: "recruit", Members: c.Capacity()}
		for _, role := range partySupport {
			if !c.capable(role) {
				s.Roles = append(s.Roles, role)
			}
		}
		options = append(options, s)
	}
	reserve := int64(math.Ceil(max(100000*float64(max(1, c.Level)), float64(v.Maintenance)*1.5, float64(v.Income)*(2+caution/5))/10000)) * 10000
	if cash := v.Available[57]; cash < reserve {
		options = append(options, ClanStrategy{Objective: "treasury", Adena: reserve, Cost: reserve - cash})
	}
	if c.Level >= 2 && !v.OwnsHall && len(v.Lots) > 0 {
		lot := slices.MinFunc(v.Lots, func(a, b HallLot) int { return cmp.Or(cmp.Compare(a.Price, b.Price), cmp.Compare(a.ID, b.ID)) })
		options = append(options, ClanStrategy{Objective: "clan_hall", Hall: lot.ID, Adena: lot.Price, Cost: lot.Price})
	}
	if len(options) == 0 {
		return []ClanStrategy{{Objective: "maintain"}}
	}
	return options
}

// Strategy returns the deterministic fallback and the exact choices a model
// may select. Neither an external model nor this function can spend funds.
func (c BotClan) Strategy(v ClanResources) (ClanStrategy, []ClanStrategy) {
	leader, ok := c.member(c.Leader)
	if !ok || c.ID <= 0 || c.Level < 0 || c.Level > 5 {
		return ClanStrategy{}, nil
	}
	t := leader.traits(.5)
	quant := func(n float64) float64 { return math.Round(10 * boundedTrait(n)) }
	a, k := quant(t.Ambition), quant(t.Caution)
	scores := map[string]float64{"advance_clan": 3 + a/3, "equip_roster": 3 + quant(t.Empathy)/3,
		"raid_preparation": 2 + a/3 - k/4, "recruit": 2 + quant(t.Sociability)/3, "treasury": 1 + k/3, "clan_hall": a / 3}
	if leader.Drive == "wealth" {
		scores["treasury"] += 3
	}
	options := c.strategies(v, k)
	best := slices.MinFunc(options, func(x, y ClanStrategy) int {
		return cmp.Or(cmp.Compare(scores[y.Objective], scores[x.Objective]), cmp.Compare(x.Objective, y.Objective))
	})
	return best, options
}

type ClanCost struct {
	SP     int64
	Item   int
	Amount int64
}

var levelCosts = [...]ClanCost{{30000, 57, 650000}, {150000, 57, 2500000}, {500000, 1419, 1}, {1400000, 3874, 1}, {3500000, 3870, 1}}

type ClanGoal struct {
	Plan                          string
	NextLevel, SourceNPC, TrainTo int
	Required, Progress            int64
	Cost                          ClanCost
	Assigned                      []int64
}

func (c BotClan) operation(minLevel int) []int64 {
	var candidates []ClanBot
	for _, m := range c.Members {
		if !m.Busy && !m.Hot && !m.Static && m.Level >= minLevel {
			candidates = append(candidates, m)
		}
	}
	rank := func(s string) int {
		if i := slices.Index(clanRoles, s); i >= 0 {
			return i
		}
		return 9
	}
	slices.SortFunc(candidates, func(a, b ClanBot) int {
		return cmp.Or(cmp.Compare(rank(a.Role), rank(b.Role)), cmp.Compare(b.Level, a.Level), cmp.Compare(a.ID, b.ID))
	})
	var ids []int64
	for _, role := range partySupport {
		for _, m := range candidates {
			if m.Role == role {
				ids = append(ids, m.ID)
				break
			}
		}
	}
	for _, m := range candidates {
		if len(ids) >= 9 {
			break
		}
		if !slices.Contains(ids, m.ID) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// Advancement uses the default x1 clan costs (rate exponent zero).
// Trial proofs must be consumed by their own quest services.
func (c BotClan) Advancement(v ClanResources, s ClanStrategy) ClanGoal {
	if _, ok := c.member(c.Leader); !ok || c.Level < 0 || c.Level >= len(levelCosts) {
		return ClanGoal{Plan: "unavailable"}
	}
	cost := levelCosts[c.Level]
	g := ClanGoal{Cost: cost, NextLevel: c.Level + 1, Required: cost.Amount, Progress: min(cost.Amount, v.Available[cost.Item])}
	switch {
	case c.Level == 4:
		g.Plan = "ambition_trial"
	case !s.Allows("level"):
		g.Plan = "strategy_focus"
	case c.Level == 3:
		g.Plan = "prepare"
		if c.trialReady() {
			g.Plan = "alliance_trial"
		}
	case c.Level < 2 && v.LevelPaid < cost.Amount:
		g.Plan = "warehouse"
		g.Progress = max(0, v.LevelPaid)
	case c.Level == 2 && g.Progress < 1:
		if v.ProofPrice > 0 && v.ProofPrice <= min(v.Available[57], v.LevelBudget) {
			g.Plan = "market"
			g.Assigned = c.operation(1)
			return g
		}
		threshold := max(1, cmp.Or(v.SourceLevel, 60)-5)
		g.Assigned = c.operation(threshold)
		if len(g.Assigned) >= 3 {
			g.Plan = "farm"
			g.SourceNPC = 12079
			return g
		}
		g.Plan = "prepare"
		g.Assigned = nil
		g.TrainTo = threshold
		g.Required = int64(threshold)
		g.Progress = 0
		var levels []int
		for _, b := range c.Members {
			if !b.Busy && !b.Static && !b.Hot && b.Level > 0 {
				levels = append(levels, b.Level)
			}
		}
		slices.Sort(levels)
		if len(levels) >= 3 {
			g.Progress = int64(levels[len(levels)-3])
		}
	case v.LeaderSP < cost.SP:
		g.Plan = "not_enough_sp"
	case g.Progress < g.Required:
		g.Plan = "warehouse_item_not_ready"
	default:
		g.Plan = "advance"
	}
	return g
}

// ClanEvidence is supplied by the world. Equipped reports fulfilled slots,
// including equivalent upgrades, not just items present in a bag.
type ClanEvidence struct {
	Equipped         func(ClanUpgrade) bool
	BlockedSpots     map[string]bool
	AllianceProgress float64 // fraction of trial steps actually completed
}
type ClanProgress struct {
	Done, Required float64
	Percent        int
	Status         string
}

func (c BotClan) Progress(s ClanStrategy, v ClanResources, e ClanEvidence) ClanProgress {
	done, required := 0., 1.
	blocked := false
	switch s.Objective {
	case "advance_clan":
		switch {
		case c.Level >= s.Level:
			done = 1
		case c.Level >= 0 && c.Level < 2:
			required = float64(levelCosts[c.Level].Amount)
			done = min(required-1, float64(max(0, v.LevelPaid)))
		case s.Level == 4 && c.Level == 3:
			done = .95 * boundedTrait(e.AllianceProgress)
			blocked = !c.trialReady()
		}
	case "equip_roster", "raid_preparation":
		required = float64(max(1, len(s.Upgrades)))
		for _, u := range s.Upgrades {
			if _, ok := c.member(u.Member); !ok {
				blocked = true
				continue
			}
			if e.Equipped != nil && e.Equipped(u) {
				done++
			}
			if s.Objective == "raid_preparation" && e.BlockedSpots[u.RaidSpot] {
				blocked = true
			}
		}
	case "recruit":
		required = float64(s.Members)
		done = float64(len(c.Members))
		for _, role := range s.Roles {
			if !c.capable(role) {
				done = min(done, max(0, required-1))
			}
		}
	case "treasury":
		required = float64(s.Adena)
		done = float64(max(0, v.Available[57]))
	case "clan_hall":
		if v.OwnsHall {
			done = 1
		} else {
			done = min(.95, float64(max(0, v.Available[57]))/float64(max(1, s.Adena)))
			blocked = !slices.ContainsFunc(v.Lots, func(l HallLot) bool { return l.ID == s.Hall })
		}
	case "maintain":
	default:
		blocked = true
	}
	status := "active"
	if s.Objective != "maintain" && done >= required {
		status = "completed"
	} else if blocked {
		status = "blocked"
	}
	return ClanProgress{min(done, required), required, min(100, int(math.Floor(done/max(1, required)*100))), status}
}

// Development limits work to the current objective. Recheck the acquisition
// plan before acting on an upgrade selected during an earlier review.
type ClanDevelopment struct {
	Strategy    ClanStrategy
	Progress    ClanProgress
	Advancement ClanGoal
	Upgrade     *ClanUpgrade
	Recruitment []string
}

func (c BotClan) Development(s ClanStrategy, v ClanResources, e ClanEvidence) ClanDevelopment {
	d := ClanDevelopment{Strategy: s, Progress: c.Progress(s, v, e)}
	if d.Progress.Status != "active" {
		return d
	}
	switch s.Objective {
	case "advance_clan":
		d.Advancement = c.Advancement(v, s)
	case "recruit":
		d.Recruitment = slices.Clone(s.Roles)
	case "equip_roster", "raid_preparation":
		for _, target := range s.Upgrades {
			if e.Equipped != nil && e.Equipped(target) {
				continue
			}
			for _, plan := range v.Upgrades {
				if plan.Member == target.Member && plan.Item == target.Item && (s.Objective != "raid_preparation" || plan.RaidSpot == target.RaidSpot) {
					d.Upgrade = &plan
					return d
				}
			}
		}
	}
	return d
}
