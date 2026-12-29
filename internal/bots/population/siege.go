// Decisions only. Registration, movement and purchases require a current world snapshot.
package population

import (
	"cmp"
	"slices"
)

const siegeMinute int64 = 60000

type SiegeClan struct {
	ID, Leader, Alliance                          int64
	Level, BRank                                  int
	Members                                       []SiegeMember
	Autonomous, Dissolving, OwnsCastle, Committed bool
	Memory                                        *ClanMemory
	Enemies                                       map[int64]bool
}
type SiegeCastle struct {
	ID, Owner, OwnerAlliance                    int64
	Start, End, ApplicationLead, AssemblyLead   int64 // milliseconds, application lead resolved by world
	Battle, HasAttackers, Profile, UnknownOwner bool
	Registered, Defenders                       map[int64]bool
	Pressure, Dion                              SiegePressure
	MinEngineers                                int
	Routes                                      []SiegeRoute
}

func (s SiegeClan) valid() bool {
	if !s.Autonomous || s.ID <= 0 {
		return false
	}
	seen := make(map[int64]bool, len(s.Members))
	for _, m := range s.Members {
		if m.ID <= 0 || !m.Bot || seen[m.ID] {
			return false
		}
		seen[m.ID] = true
	}
	return seen[s.Leader]
}

type SiegeOrder struct {
	Castle, Start, End, Clan, Leader int64
	Defense, FixedRoster             bool
	SiegeRoster
}

func (c SiegeCastle) order(s SiegeClan, r SiegeRoster, defense bool) SiegeOrder {
	return SiegeOrder{Castle: c.ID, Start: c.Start, End: c.End, Clan: s.ID, Leader: s.Leader, Defense: defense, SiegeRoster: r}
}

func (s SiegeClan) Enlist(castles []SiegeCastle, at int64) (SiegeOrder, bool) {
	if !s.valid() || s.Level < 4 || s.Dissolving || s.OwnsCastle || s.Committed || len(s.Members) < 9 {
		return SiegeOrder{}, false
	}
	best := -1
	var order SiegeOrder
	for _, c := range castles {
		left := c.Start - c.ApplicationLead - at
		if c.ID <= 0 || c.End <= c.Start || c.ApplicationLead < 0 || !c.Profile || c.Battle || left <= 0 || left > 1440*siegeMinute || c.Registered[s.ID] || c.Owner == s.ID {
			continue
		}
		priority := 4
		if c.Owner != 0 {
			if c.UnknownOwner || s.Alliance > 0 && s.Alliance == c.OwnerAlliance {
				continue
			}
			stance := ""
			if s.Memory != nil {
				stance = s.Memory.Stance(c.Owner, at)
			}
			switch {
			case s.Enemies[c.Owner]:
				priority = 3
			case stance == "friendly":
				continue
			case stance == "hostile":
				priority = 2
			case stance == "wary":
				priority = 1
			default:
				priority = 0
			}
		}
		if priority <= best {
			continue
		}
		if r, ok := c.roster(s); ok {
			best = priority
			order = c.order(s, r, false)
		}
	}
	return order, best >= 0
}

func (c SiegeCastle) assembly() int64 {
	if c.AssemblyLead > 0 {
		return c.AssemblyLead
	}
	return 20 * siegeMinute
}
func (c SiegeCastle) defender(s SiegeClan) bool {
	return c.Owner == s.ID || c.Owner > 0 && c.OwnerAlliance > 0 && s.Alliance == c.OwnerAlliance && c.Defenders[s.ID] && !s.Enemies[c.Owner]
}

// Garrison extends the owner's muster to explicitly admitted allied defenders.
// Each clan keeps its own leader and parties.
func (c SiegeCastle) Garrison(clans []SiegeClan, at int64) []SiegeOrder {
	if c.ID <= 0 || !c.Profile || !c.HasAttackers || at >= c.End || c.Start-at > c.assembly() {
		return nil
	}
	var result []SiegeOrder
	seen := map[int64]bool{}
	for _, s := range clans {
		if seen[s.ID] || !s.valid() || !c.defender(s) || s.ID != c.Owner && (s.Committed || s.Dissolving) {
			continue
		}
		seen[s.ID] = true
		var r SiegeRoster
		r.form(s.Members, s.Leader, nil)
		if len(r.Parties) == 0 {
			for group := range slices.Chunk(s.Members, 9) {
				var ids []int64
				for _, m := range group {
					ids = append(ids, m.ID)
				}
				r.Parties = append(r.Parties, ids)
			}
		}
		result = append(result, c.order(s, r, true))
	}
	return result
}

type SiegeStock struct {
	Held                                                                           map[int]int
	SummonItem, SummonCount, UpkeepItem, UpkeepPerStep, Steps                      int
	Shot, PerAction, Beginner, Potion, PotionTarget, AllPotions, Arrow, ArrowFloor int
	Busy, CanShop                                                                  bool
}
type SiegeNeed struct {
	Member        int64
	Item, Missing int
	Purpose       string
	Expires       int64
}

func (o SiegeOrder) supplies(m SiegeMember, at int64, critical bool) []SiegeNeed {
	v := m.Stock
	if v.Busy || at >= o.Start || critical && (!v.CanShop || o.Start-at <= 3*siegeMinute) {
		return nil
	}
	targets := map[int]int{}
	if m.ID == o.Leader {
		targets[2131] = 300
	}
	if slices.Contains(o.Engineers, m.ID) {
		attempts := 3 - len(o.Engineers)
		targets[v.SummonItem] += attempts * v.SummonCount
		targets[v.UpkeepItem] += attempts * v.UpkeepPerStep * v.Steps
	}
	if !critical {
		targets[736] = 1
		actions := 40
		if m.Ranged {
			actions = 25
		}
		targets[v.Shot] = actions*25*v.PerAction - v.Beginner
		targets[v.Potion] = max(15, v.PotionTarget) - v.AllPotions + v.Held[v.Potion]
		targets[v.Arrow] = v.ArrowFloor
	}
	var needs []SiegeNeed
	for id, total := range targets {
		if id <= 0 || total <= v.Held[id] {
			continue
		}
		purpose := "siege_supply"
		if id == v.Shot {
			purpose = "raid_supply"
		}
		needs = append(needs, SiegeNeed{m.ID, id, total - v.Held[id], purpose, min(o.Start, at+10*siegeMinute)})
	}
	slices.SortFunc(needs, func(a, b SiegeNeed) int { return cmp.Compare(a.Item, b.Item) })
	return needs
}

type SiegeField struct {
	LastLeaderSeen, AssemblyStarted, RallyDeadline            int64
	FlagPlaced, OuterOpen, InnerGate, LiveTower, WallPosition bool
	Halls, Unsealed, Exposed                                  []int64
}
type SiegePost struct {
	Kind     string
	Artifact int64
}

func (f SiegeField) DefensePost(group, count int, ranged bool) SiegePost {
	if f.OuterOpen {
		choices := f.Unsealed
		if len(choices) == 0 {
			choices = f.Halls
		}
		var exposed []int64
		for _, id := range choices {
			if slices.Contains(f.Exposed, id) {
				exposed = append(exposed, id)
			}
		}
		if len(exposed) > 0 {
			return SiegePost{"artifact", exposed[group%len(exposed)]}
		}
	}
	switch {
	case count == 1 && f.InnerGate:
		return SiegePost{Kind: "inner_gate"}
	case count >= 3 && group == count-2 && f.LiveTower:
		return SiegePost{Kind: "crystal"}
	case f.OuterOpen && group > 0 && f.InnerGate:
		return SiegePost{Kind: "inner_gate"}
	case f.OuterOpen:
		return SiegePost{Kind: "breach"}
	case ranged && f.WallPosition:
		return SiegePost{Kind: "wall"}
	default:
		return SiegePost{Kind: "gate"}
	}
}

type SiegeDecision struct {
	Phase string
	Needs []SiegeNeed
	Posts map[int64]SiegePost
}

// Advance is called after admission. A replacement owner must issue a new garrison order.
func (o SiegeOrder) Advance(c SiegeCastle, s SiegeClan, f SiegeField, at int64) SiegeDecision {
	stop := SiegeDecision{Phase: "withdraw"}
	if c.ID != o.Castle || c.Start != o.Start || c.End != o.End || at >= o.End || s.ID != o.Clan || s.Leader != o.Leader || !s.valid() {
		return stop
	}
	if o.Defense {
		if !c.defender(s) || !c.HasAttackers {
			return stop
		}
	} else if !c.Registered[s.ID] || s.Dissolving || s.Level < 4 || s.OwnsCastle || c.Owner == s.ID || s.Alliance > 0 && s.Alliance == c.OwnerAlliance {
		return stop
	}
	if !o.Defense {
		o = o.Refresh(s)
	}
	left := o.Start - at
	if left > 120*siegeMinute {
		return SiegeDecision{Phase: "wait"}
	}
	staging := left <= c.assembly()
	d := SiegeDecision{Phase: "prepare"}
	if staging {
		d.Phase = "assemble"
	}
	if c.Battle {
		deadline := max(f.RallyDeadline, max(c.Start, f.AssemblyStarted, f.LastLeaderSeen)+10*siegeMinute)
		if !o.Defense && !f.FlagPlaced && at >= deadline {
			return stop
		}
		d.Phase = "battle"
	}
	d.Posts = map[int64]SiegePost{}
	for i, g := range o.Parties {
		for _, id := range g {
			j := slices.IndexFunc(s.Members, func(m SiegeMember) bool { return m.ID == id })
			if j < 0 {
				continue
			}
			m := s.Members[j]
			if o.Defense {
				d.Posts[id] = f.DefensePost(i, len(o.Parties), m.Ranged)
				continue
			}
			if !c.Battle {
				needs := o.supplies(m, at, staging)
				d.Needs = append(d.Needs, needs...)
				if !staging || len(needs) > 0 {
					continue
				}
			}
			kind := "assault"
			switch {
			case id == o.Leader:
				kind = "seal"
			case slices.Contains(o.Engineers, id):
				kind = "engineer"
			case slices.Contains(o.Reserve, id):
				kind = "camp"
			case m.Healer:
				kind = "heal"
			case m.Tank:
				kind = "tank"
			case m.Recharge || m.Buff:
				kind = "support"
			case m.Ranged:
				kind = "ranged"
			}
			d.Posts[id] = SiegePost{Kind: kind}
		}
	}
	return d
}

// Refresh preserves admitted assignments and adds only new bot_ accounts.
// The caller can persist the returned order without modifying the old snapshot.
func (o SiegeOrder) Refresh(s SiegeClan) SiegeOrder {
	if o.Defense || o.Clan != s.ID || o.Leader != s.Leader || !s.valid() {
		return o
	}
	members := make(map[int64]bool, len(s.Members))
	for _, m := range s.Members {
		members[m.ID] = true
	}
	departed := func(id int64) bool { return !members[id] }
	keep := func(ids []int64) []int64 { return slices.DeleteFunc(slices.Clone(ids), departed) }
	o.Engineers = keep(o.Engineers)
	o.Reserve = keep(o.Reserve)
	o.Reinforcements = keep(o.Reinforcements)
	var parties [][]int64
	for _, group := range o.Parties {
		if ids := keep(group); len(ids) > 0 {
			parties = append(parties, ids)
		}
	}
	if !o.FixedRoster {
		assigned := slices.Concat(parties...)
		for _, m := range s.Members {
			if !m.BotAccount || slices.Contains(assigned, m.ID) {
				continue
			}
			i := slices.IndexFunc(parties, func(g []int64) bool { return len(g) < 9 })
			if i < 0 {
				parties = append(parties, []int64{m.ID})
			} else {
				parties[i] = append(parties[i], m.ID)
			}
		}
	}
	o.Parties = parties
	return o
}
