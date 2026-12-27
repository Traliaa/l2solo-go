// L2Solo a09aef1 ClanSimulationPolicy, ClanSimulationService,
// ClanRosterDemand, ClanRules and ClanNameCatalog. See docs/BOT_CLANS.md.
package population

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

type ClanBot struct {
	PartyCandidate
	Static, Hot, Leased bool
	JoinAfter           int64
	// Resolved learned capabilities for the current clan context.
	Capable map[string]bool
}
type ClanDemand struct {
	Generation         string
	Requested          []int64
	Qualified          map[int64]bool
	MinLevel, MaxLevel int
}
type BotClan struct {
	ID, Leader           int64
	Name                 string
	Level, PhysicalCount int
	Members              []ClanBot
	Demand               *ClanDemand
	RecruitRoles         []string
}

func (c BotClan) Capacity() int {
	return [...]int{10, 15, 20, 30, 40}[min(4, max(0, c.Level))]
}
func (c BotClan) member(id int64) (ClanBot, bool) {
	for _, b := range c.Members {
		if b.ID == id {
			return b, true
		}
	}
	return ClanBot{}, false
}
func (c BotClan) capable(role string) bool {
	return slices.ContainsFunc(c.Members, func(m ClanBot) bool { return m.Capable[role] })
}
func boundedTrait(v float64) float64 { return min(1, max(0, v)) }
func (b ClanBot) traits(fallback float64) Traits {
	if b.Persona == nil {
		return Traits{Sociability: fallback, Commitment: fallback, Caution: fallback, Ambition: fallback, Assertiveness: fallback, Empathy: fallback, Resilience: fallback}
	}
	return *b.Persona
}
func (b ClanBot) LeaderScore() float64 {
	t := b.traits(0)
	// Match separate JS multiply and add rounding on FMA-capable CPUs.
	return float64(boundedTrait(t.Assertiveness)*.6) + float64(boundedTrait(t.Sociability)*.4)
}
func (b ClanBot) runs() int {
	total := 0
	for _, h := range b.History {
		total += max(0, h.Runs)
	}
	return total
}

// FounderThresholds uses the whole persona population, not just free agents.
func FounderThresholds(all []ClanBot) map[string]float64 {
	drives := map[string][]float64{}
	for _, b := range all {
		if b.Persona != nil {
			drives[b.Drive] = append(drives[b.Drive], b.LeaderScore())
		}
	}
	out := map[string]float64{}
	for drive, scores := range drives {
		slices.Sort(scores)
		out[drive] = scores[len(scores)-int(math.Ceil(float64(len(scores))*.05))]
	}
	return out
}
func firstProfession(id int) bool {
	if id >= 88 && id <= 118 {
		return true
	}
	return id > 0 && id <= 57 && !slices.Contains([]int{10, 18, 25, 31, 38, 44, 49, 53}, id)
}
func (b ClanBot) founderReason(thresholds map[string]float64, size int) string {
	threshold, ok := thresholds[b.Drive]
	switch {
	case b.Static:
		return "join_static_service_conflict"
	case b.Level < 20:
		return "founder_low_level"
	case b.Clan != 0:
		return "founder_already_in_clan"
	case !firstProfession(b.ClassID):
		return "founder_no_first_profession"
	case !ok || b.Persona == nil || !(b.LeaderScore() >= threshold):
		return "founder_traits"
	case b.runs() < 1:
		return "founder_party_history"
	case size < 5:
		return "founder_no_quorum"
	}
	return ""
}

var clanRoles = []string{"tank", "healer", "buffer", "dps", "mage", "crafter", "spoiler"}
var clanWeights = map[string]float64{"tank": 1, "healer": 1, "buffer": .95, "dps": .75, "mage": .8, "crafter": .7, "spoiler": .7}

func (c BotClan) contextFor(b ClanBot) (allowed, priority bool) {
	free := c.Capacity() - max(len(c.Members), c.PhysicalCount)
	if free <= 0 {
		return false, false
	}
	d := c.Demand
	if d == nil {
		for _, role := range c.RecruitRoles {
			if !c.capable(role) && b.Capable[role] {
				return true, true
			}
		}
		return true, false
	}
	remaining := map[int64]bool{}
	for _, id := range d.Requested {
		if _, ok := c.member(id); !ok {
			remaining[id] = true
		}
	}
	if !remaining[b.ID] {
		return free > len(remaining), false
	}
	return d.Qualified[b.ID] && b.Level >= d.MinLevel && b.Level <= d.MaxLevel, true
}
func (c BotClan) suitability(b ClanBot, priority bool) (float64, bool) {
	weight, need := clanWeights[b.Role]
	affinity, known := 0., 0
	for _, m := range c.Members {
		if b.Role == m.Role {
			need = false
		}
		if f, ok := b.Memory[m.ID]; ok {
			affinity += f.Affinity/100 + f.Trust/100 + f.Familiarity/16
			known++
		}
	}
	need = need || priority
	roleScore := 0.
	if need {
		roleScore = .34 * cmp.Or(weight, .5)
	}
	social := boundedTrait(affinity / float64(max(1, known*3)))
	fullness := 1 - float64(len(c.Members))/float64(c.Capacity())
	score := roleScore + boundedTrait(float64(b.runs())/4)*.22 + social*.20 + boundedTrait(fullness)*.14 + boundedTrait(b.traits(0).Commitment)*.10
	if len(c.Members) < c.Capacity() {
		score += .24
	}
	return boundedTrait(score), need
}
func foundingTeam(leader ClanBot, pool []ClanBot) []int64 {
	c := BotClan{Members: []ClanBot{leader}}
	ids := []int64{leader.ID}
	for len(ids) < 5 {
		best := -1.
		var choice ClanBot
		for _, b := range pool {
			if slices.Contains(ids, b.ID) {
				continue
			}
			score, need := c.suitability(b, false)
			if need {
				score += 2
			}
			score += float64(b.Level) / 10000
			if score > best || score == best && b.ID < choice.ID {
				best, choice = score, b
			}
		}
		if choice.ID == 0 {
			break
		}
		ids = append(ids, choice.ID)
		c.Members = append(c.Members, choice)
	}
	return ids
}

var clanName = regexp.MustCompile("^[A-Za-z0-9]{2,16}$")

func chooseClanName(id int64, catalog []string, occupied map[string]bool) string {
	name := ""
	var best uint32
	for _, s := range catalog {
		if !clanName.MatchString(s) || occupied[strings.ToLower(s)] {
			continue
		}
		h := uint32(2166136261)
		for _, r := range fmt.Sprintf("%d:%s", id, s) {
			h = (h ^ uint32(r)) * 16777619
		}
		if name == "" || h > best || h == best && s < name {
			name, best = s, h
		}
	}
	return name
}

// Candidates are generated population bots. Clans contains only autonomous
// clans. Occupied also includes player clan names.
type ClanIntake struct {
	Population, Enrolled int
	Candidates           []ClanBot
	Clans                []BotClan
	Thresholds           map[string]float64
	Catalog, Occupied    []string
}
type ClanProposal struct {
	Action, Reason, Name, Generation string
	Clan, Leader                     int64
	Members                          []int64
	Score                            float64
}

// Next proposes one atomic change. Re-read the roster after each commit.
func (v ClanIntake) Next(now int64) ClanProposal {
	occupied := map[string]bool{}
	for _, s := range v.Occupied {
		occupied[strings.ToLower(s)] = true
	}
	seen := map[int64]bool{}
	for _, c := range v.Clans {
		occupied[strings.ToLower(c.Name)] = true
		for _, m := range c.Members {
			seen[m.ID] = true
		}
	}
	var pool []ClanBot
	for _, b := range v.Candidates {
		if b.ID <= 0 || seen[b.ID] || b.Static || b.Clan != 0 || b.JoinAfter > now {
			continue
		}
		seen[b.ID] = true
		pool = append(pool, b)
	}
	slices.SortFunc(pool, func(a, b ClanBot) int { return cmp.Or(cmp.Compare(b.Level, a.Level), cmp.Compare(a.ID, b.ID)) })
	room := int(math.Floor(float64(v.Population)*.70)) - max(0, v.Enrolled)
	blocked := ClanProposal{Action: "wait", Reason: "no_candidate"}
	for _, b := range pool {
		var join ClanProposal
		for _, c := range v.Clans {
			allowed, priority := c.contextFor(b)
			if !allowed || c.ID <= 0 {
				continue
			}
			score, _ := c.suitability(b, priority)
			if score < .55 || score < join.Score || score == join.Score && c.ID > join.Clan {
				continue
			}
			join = ClanProposal{Action: "join", Clan: c.ID, Leader: c.Leader, Score: score, Members: []int64{b.ID}}
			if c.Demand != nil && priority {
				join.Generation = c.Demand.Generation
			}
		}
		if join.Clan > 0 {
			if room < 1 {
				return ClanProposal{Action: "wait", Reason: "join_population_limit"}
			}
			return join
		}
		reason := b.founderReason(v.Thresholds, len(pool))
		if reason == "" {
			switch {
			case len(v.Clans) >= 40:
				reason = "founder_clan_limit"
			case room < 5:
				reason = "founder_population_limit"
			default:
				name := chooseClanName(b.ID, v.Catalog, occupied)
				if name == "" {
					reason = "name_pool_exhausted"
				} else {
					return ClanProposal{Action: "create", Name: name, Leader: b.ID, Members: foundingTeam(b, pool), Score: b.LeaderScore()}
				}
			}
		}
		if blocked.Leader == 0 {
			blocked = ClanProposal{Action: "wait", Leader: b.ID, Reason: reason}
		}
	}
	return blocked
}
