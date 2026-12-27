package population

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"testing"
)

func TestClanOriginal(t *testing.T) {
	raw, err := os.ReadFile("testdata/clan.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(lines) != 48 {
		t.Fatal(len(lines))
	}
	closeScore := func(x, y float64) bool { return math.Abs(x-y) < 1e-12 }
	for i, line := range lines {
		var f struct {
			Pool                                []ClanBot
			Level, Capacity                     int
			Thresholds                          map[string]float64
			Reason, Objective                   string
			Lead, Score, Rate, Personal, Invest float64
			Team, Operation                     []int64
			Income, Cash, Reserve               int64
		}
		if err := json.Unmarshal(line, &f); err != nil {
			t.Fatal(err)
		}
		leader := f.Pool[0]
		thresholds := FounderThresholds(f.Pool)
		if !maps.EqualFunc(thresholds, f.Thresholds, closeScore) || !closeScore(leader.LeaderScore(), f.Lead) || leader.founderReason(thresholds, 5) != f.Reason {
			t.Fatal(i, thresholds, leader.founderReason(thresholds, 5), f.Reason)
		}
		if team := foundingTeam(leader, f.Pool); !slices.Equal(team[1:], f.Team) {
			t.Fatal(i, team, f.Team)
		}
		clan := BotClan{ID: 9, Leader: 1, Level: f.Level, Members: f.Pool[:5]}
		if score, _ := clan.suitability(f.Pool[5], false); !closeScore(score, f.Score) || clan.Capacity() != f.Capacity {
			t.Fatal(i, score, f.Score)
		}
		_, rate := clan.payers()
		personal, invest := leader.rates(rate, false)
		if !closeScore(rate, f.Rate) || !closeScore(personal, f.Personal) || !closeScore(invest, f.Invest) {
			t.Fatal(i, rate, personal, invest)
		}
		best, options := clan.Strategy(ClanResources{Income: f.Income, Available: Inventory{57: f.Cash}})
		var reserve int64
		for _, s := range options {
			if s.Objective == "treasury" {
				reserve = s.Adena
			}
		}
		if best.Objective != f.Objective || reserve != f.Reserve {
			t.Fatal(i, best, f.Objective, reserve, f.Reserve)
		}
		if got := clan.operation(55); !slices.Equal(got, f.Operation) {
			t.Fatal(i, got, f.Operation)
		}
	}
}

func clanPool() []ClanBot {
	var pool []ClanBot
	for i, role := range clanRoles {
		id := int64(i + 1)
		b := ClanBot{PartyCandidate: PartyCandidate{Hunter: Hunter{ID: id, ClassID: 5, Level: 60, Role: role,
			Persona: &Traits{Sociability: 1, Commitment: 1, Ambition: 1, Empathy: 1, Assertiveness: 1}}, Drive: "social", History: PartyHistory{99: {Runs: 2}}}}
		b.Capable = map[string]bool{role: true}
		pool = append(pool, b)
	}
	return pool
}

func TestClanIntake(t *testing.T) {
	pool := clanPool()
	v := ClanIntake{Population: 10, Thresholds: FounderThresholds(pool), Candidates: append(pool, pool[0]), Catalog: []string{"North", "South", "bad!"}, Occupied: []string{"nORth"}}
	if result := v.Next(10); result.Action != "create" || result.Name != "South" || result.Leader != 1 || len(result.Members) != 5 || !slices.Equal(result.Members[:3], []int64{1, 2, 3}) {
		t.Fatal(result)
	}
	v.Enrolled = 3
	if got := v.Next(10); got.Reason != "founder_population_limit" {
		t.Fatal(got)
	}
	v.Enrolled = 0
	pool[1].Static = true
	pool[2].JoinAfter = 11
	pool[3].Clan = 88
	if got := v.Next(10); got.Reason != "founder_no_quorum" {
		t.Fatal(got)
	}
	if got := v.Next(11); got.Action != "create" || slices.Contains(got.Members, 2) || slices.Contains(got.Members, 4) {
		t.Fatal(got)
	}
	v.Clans = []BotClan{{ID: 8, Leader: 4, Members: pool[3:4]}, {ID: 3, Leader: 4, Members: pool[3:4]}}
	if got := v.Next(11); got.Action != "join" || got.Clan != 3 {
		t.Fatal(got)
	}
	v.Clans = v.Clans[:1]
	c := &v.Clans[0]
	c.PhysicalCount = 9
	c.Demand = &ClanDemand{Generation: "g", Requested: []int64{5}, Qualified: map[int64]bool{5: true}, MinLevel: 50, MaxLevel: 61}
	v.Candidates = pool[4:6]
	if got := v.Next(11); got.Generation != "g" || got.Members[0] != 5 {
		t.Fatal(got)
	}
	c.Demand.Qualified[5] = false
	if got := v.Next(11); got.Action != "wait" {
		t.Fatal(got)
	}
}

func TestClanDues(t *testing.T) {
	c := BotClan{ID: 7, Leader: 1, Members: clanPool()[:5]}
	wallets := map[int64]ClanWallet{1: {10000, 10000, 2000, false}, 2: {50000, 50000, 0, true}, 3: {10000, 2000, 0, false}, 5: {1000, 1000, 0, false}}
	c.Members[2].Busy = true
	pass, ok := c.Dues(10, DuesState{}, wallets, FundingGoal{})
	if !ok || pass.Total != 2800 || pass.Next.Offset != 4 || len(pass.Payments) != 1 || pass.Next.Cursors[3].Invested != "" {
		t.Fatal(pass)
	}
	tail, ok := c.Dues(10, pass.Next, wallets, FundingGoal{LevelPaid: 649950})
	if !ok || tail.Total != 50 || tail.Next.NextAt != 3600010 {
		t.Fatal(tail)
	}
	if _, ok := c.Dues(11, tail.Next, wallets, FundingGoal{}); ok {
		t.Fatal("early replay")
	}
	wallets[1] = ClanWallet{8200, 8200, 0, false}
	wallets[2] = ClanWallet{51000, 51000, 0, true}
	second, ok := c.Dues(3600010, tail.Next, wallets, FundingGoal{LevelPaid: 2850})
	if !ok || second.Total != 650 || second.LevelCredit != 650 || second.Payments[0].Investment != 0 || tail.Next.Cursors[1].HighWater != 10000 {
		t.Fatal(second)
	}
	c.Level = 2
	hall, ok := c.Dues(7200010, tail.Next, wallets, FundingGoal{Hall: 12, Round: 1, HallShortfall: 500})
	if !ok || hall.LevelCredit != 0 || hall.Payments[0].Investment != 500 {
		t.Fatal(hall)
	}
}

func TestClanWarehouse(t *testing.T) {
	stock := ClanStock{Demand: Inventory{5: 10, 57: 1000, 1419: 1, 9: 1}, Stored: Inventory{5: 3}, Personal: Inventory{5: 6}, Books: map[int]bool{9: true}}
	rows := stock.Deposits([]Loot{
		{Item: 5, Instance: 4, Amount: 10, Kind: "Other.Material"}, {Item: 5, Instance: 2, Amount: 5, Kind: "Other.Material"},
		{Item: 57, Instance: 1, Amount: 1000}, {Item: 1419, Instance: 3, Amount: 2}, {Item: 9, Instance: 6, Amount: 1, Kind: "Other.Material"},
	})
	if len(rows) != 3 || rows[0].Amount != 5 || rows[1].Reason != "progression_item" || rows[2].Amount != 2 || stock.Personal[5] != 6 {
		t.Fatal(rows)
	}
}

func TestClanProgress(t *testing.T) {
	c := BotClan{ID: 7, Leader: 1, Members: clanPool()}
	v := ClanResources{Available: Inventory{57: 650000}, LevelPaid: 650000, LeaderSP: 29999}
	s := ClanStrategy{Objective: "advance_clan"}
	if g := c.Advancement(v, s); g.Plan != "not_enough_sp" {
		t.Fatal(g)
	}
	v.LeaderSP = 500000
	if g := c.Advancement(v, s); g.Plan != "advance" || g.Cost.Amount != 650000 {
		t.Fatal(g)
	}
	v.Available[57]--
	if g := c.Advancement(v, s); g.Plan != "warehouse_item_not_ready" {
		t.Fatal(g)
	}
	c.Level = 2
	v.ProofPrice, v.LevelBudget = 12000, 11999
	if g := c.Advancement(v, s); g.Plan != "farm" || g.SourceNPC != 12079 || len(g.Assigned) != 7 {
		t.Fatal(g)
	}
	v.LevelBudget++
	if g := c.Advancement(v, s); g.Plan != "market" {
		t.Fatal(g)
	}
	v.ProofPrice = 0
	for i := 2; i < len(c.Members); i++ {
		c.Members[i].Level = 40
	}
	if g := c.Advancement(v, s); g.Plan != "prepare" || g.TrainTo != 55 || g.Progress != 40 {
		t.Fatal(g)
	}
	v.Available[1419] = 1
	if g := c.Advancement(v, s); g.Plan != "advance" {
		t.Fatal(g)
	}
	c.Level = 3
	if g := c.Advancement(v, s); g.Plan != "prepare" {
		t.Fatal(g)
	}
	c.Members[2].Level = 60
	c.Members[3].Level = 60
	if g := c.Advancement(v, s); g.Plan != "alliance_trial" {
		t.Fatal(g)
	}
	v.Upgrades = []ClanUpgrade{{Member: 1, Item: 10}, {Member: 2, Item: 11, Effort: 90}, {Member: 4, Item: 12}, {Member: 3, Item: 13}}
	c.Members[0].Persona.Ambition = 0
	c.Members[0].Persona.Sociability = 0
	best, _ := c.Strategy(v)
	if best.Objective != "equip_roster" || best.Upgrades[0].Member != 2 || len(best.Upgrades) != 3 || best.Allows("level") || !best.Allows("equipment") {
		t.Fatal(best)
	}
	if g := c.Advancement(v, best); g.Plan != "strategy_focus" {
		t.Fatal(g)
	}
}

func TestClanStrategyReview(t *testing.T) {
	c := BotClan{ID: 8, Leader: 1, Members: clanPool()}
	v := ClanResources{LevelPaid: 650000, LeaderSP: 30000, Available: Inventory{57: 650000}}
	s := ClanStrategy{Objective: "advance_clan", Level: 1}
	d := c.Development(s, v, ClanEvidence{})
	if d.Progress.Percent != 99 || d.Advancement.Plan != "advance" {
		t.Fatal(d)
	}
	c.Level++
	if c.Progress(s, v, ClanEvidence{}).Status != "completed" {
		t.Fatal("level confirmation")
	}
	s = ClanStrategy{Objective: "equip_roster", Upgrades: []ClanUpgrade{{Member: 2, Item: 31}, {Member: 1, Item: 7}}}
	v.Upgrades = []ClanUpgrade{{Member: 1, Item: 7}, {Member: 2, Item: 34}}
	e := ClanEvidence{Equipped: func(u ClanUpgrade) bool { return u.Item == 31 }}
	d = c.Development(s, v, e)
	if d.Progress.Percent != 50 || d.Upgrade == nil || d.Upgrade.Item != 7 {
		t.Fatal(d)
	}
	c.Members = c.Members[:1]
	d = c.Development(s, v, e)
	if d.Progress.Status != "blocked" || d.Upgrade != nil {
		t.Fatal(d)
	}
	r := ClanReview{SelectedAt: 500, ProgressAt: 1000}
	if r.Due(21600999, "active") || !r.Due(21601000, "active") || !r.Due(1200, "blocked") {
		t.Fatal("review window")
	}
	r.LastStallReviewAt = 21601000
	if r.Due(21601100, "active") {
		t.Fatal("repeated review")
	}
}

func TestClanCreationToFirstLevel(t *testing.T) {
	pool := clanPool()
	intake := ClanIntake{Population: 20, Candidates: pool, Thresholds: FounderThresholds(pool), Catalog: []string{"Aster"}}
	proposal := intake.Next(1)
	if proposal.Action != "create" {
		t.Fatal(proposal)
	}
	c := BotClan{ID: 9, Leader: proposal.Leader, Name: proposal.Name}
	wallets := map[int64]ClanWallet{}
	for _, id := range proposal.Members {
		b := pool[id-1]
		b.Clan = c.ID
		c.Members = append(c.Members, b)
		wallets[id] = ClanWallet{Adena: 600000, FreeBudget: 500000, OperatingReserve: 100000}
	}
	v := ClanResources{LeaderSP: 30000, Available: Inventory{}}
	strategy, _ := c.Strategy(v)
	if strategy.Objective != "advance_clan" || c.Development(strategy, v, ClanEvidence{}).Advancement.Plan != "warehouse" {
		t.Fatal(strategy)
	}
	pass, ok := c.Dues(10, DuesState{}, wallets, FundingGoal{})
	if !ok || pass.Total != 650000 || len(pass.Payments) != 4 {
		t.Fatal(pass)
	}
	v.LevelPaid = pass.LevelCredit
	v.Available[57] = pass.Total
	if c.Development(strategy, v, ClanEvidence{}).Advancement.Plan != "advance" {
		t.Fatal("level not funded")
	}
	c.Level++
	intake.Clans = []BotClan{c}
	intake.Enrolled = len(c.Members)
	join := intake.Next(20)
	if join.Action != "join" || join.Clan != c.ID || slices.Contains(proposal.Members, join.Members[0]) {
		t.Fatal(join)
	}
	c.Members = append(c.Members, c.Members[0])
	if _, ok := c.Dues(11, pass.Next, wallets, FundingGoal{}); ok {
		t.Fatal("duplicate payer")
	}
}
