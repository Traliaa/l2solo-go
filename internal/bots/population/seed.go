// Wave planning adapted from L2Solo a09aef1 PopulationSeedPlanner and
// GeneratedColdSeeder. This package never creates accounts or characters.
package population

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"l2solo/internal/botconfig"
)

type region struct {
	id     string
	center Point
	radius float64
}
type slot struct {
	race int
	id   string
}
type Spot struct {
	ID       string
	Center   Point
	MinLevel int
	RaidBoss bool
}

// Member is a snapshot of a bot, including static services. Use -1 for
// unknown ClassID: zero is a human fighter.
type Member struct {
	Account, Activity, Region, SpotID, Archetype string
	ClassID, Level, Wave                         int
	CraftService                                 bool
}
type SeedPolicy struct {
	Limit, PerRace, Multiplier int
	ClassMix                   string
}

func SeedFromProfile(v botconfig.Values) SeedPolicy {
	limit, _ := strconv.Atoi(v["BotPopulation.maxPlayingPopulation"])
	perRace, _ := strconv.Atoi(v["BotPopulation.starterBotsPerRace"])
	multiplier, _ := strconv.Atoi(strings.TrimPrefix(v["General.progressionPreset"], "x"))
	if !v.On("BotPopulation.enabled") {
		limit = 0
	}
	return SeedPolicy{min(limit, 2000), perRace, multiplier, DefaultMix}
}

type WavePlan struct {
	Wave, Threshold, Existing, Target, Needed int
	Targets                                   map[string]int
	FallbackMix                               bool
	Recruits                                  []Recruit
}

type census struct {
	latest, population, cohort, levels int
	regional                           [5]int
	known                              bool
	occupied                           map[string]int
	classes                            map[int]int
	types                              map[string]int
}

func summarize(states []Member) census {
	c := census{occupied: map[string]int{}, classes: map[int]int{}, types: map[string]int{}}
	for _, m := range states {
		service := strings.HasPrefix(m.Account, "bot_craft_")
		if root, ok := roots[m.ClassID]; ok && !service && !m.CraftService {
			c.classes[root]++
		}
		if m.Archetype != "" {
			c.types[m.Archetype]++
		}
		playing := m.Activity != "merchant" && m.Activity != "crafting"
		if playing && m.SpotID != "" {
			c.occupied[m.SpotID]++
		}
		if service || (!strings.HasPrefix(m.Account, "bot_pop_") && m.Wave <= 0) {
			continue
		}
		c.population++
		if m.Wave > c.latest {
			c.latest = m.Wave
			c.cohort = 0
			c.levels = 0
		}
		if !playing {
			continue
		}
		if m.Wave == c.latest {
			c.cohort++
			c.levels += max(1, m.Level)
		}
		for i, r := range regions {
			if r.id == m.Region {
				c.known = true
				c.regional[i]++
				break
			}
		}
	}
	return c
}

// Largest remainder, resolving equal remainders in original race order.
func (m mix) targets(n int) [5]int {
	var shares [5]float64
	sum := 0.0
	for i, c := range starters {
		shares[c.race] += m[i]
		sum += m[i]
	}
	var counts [5]int
	left := n
	for i, w := range shares {
		exact := float64(n) * (w / sum)
		counts[i] = int(math.Floor(exact))
		shares[i] = exact - float64(counts[i])
		left -= counts[i]
	}
	order := []int{0, 1, 2, 3, 4}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(shares[b], shares[a]) })
	for _, i := range order {
		if left <= 0 {
			break
		}
		counts[i]++
		left--
	}
	return counts
}

func starterSpots(spots []Spot, r region) []Spot {
	var list []Spot
	for _, s := range spots {
		if s.ID != "" && s.MinLevel == 1 && !s.RaidBoss && s.Center.distance(r.center) <= r.radius {
			list = append(list, s)
		}
	}
	slices.SortFunc(list, func(a, b Spot) int {
		return cmp.Or(cmp.Compare(a.Center.distance(r.center), b.Center.distance(r.center)), cmp.Compare(a.ID, b.ID))
	})
	return list
}

// Count each spot's capacity across all regions before applying occupancy.
// The slot schedule uses the full wave even when the population cap cuts it.
func (c census) slots(spots []Spot, counts, missing [5]int, limit int) []slot {
	var lists [5][]Spot
	capacity := map[string]int{}
	// Each visited row either consumes existing occupancy or fills a slot.
	// Bound the scan even for very large historical wave numbers.
	rowLimit := limit
	for _, n := range c.occupied {
		rowLimit += n
	}
	maxRows := 0
	for i, r := range regions {
		list := starterSpots(spots, r)
		lists[i] = list
		if len(list) == 0 {
			continue
		}
		maxRows = max(maxRows, min(counts[i], rowLimit))
		for j, s := range list {
			capacity[s.ID] += counts[i] / len(list)
			if j < counts[i]%len(list) {
				capacity[s.ID]++
			}
		}
	}
	var out []slot
	for j := 0; j < maxRows && len(out) < limit; j++ {
		for i, list := range lists {
			if len(out) >= limit {
				break
			}
			if j >= counts[i] || len(list) == 0 || (c.known && missing[i] == 0) {
				continue
			}
			id := list[j%len(list)].ID
			if c.occupied[id] >= capacity[id] {
				continue
			}
			c.occupied[id]++
			missing[i]--
			out = append(out, slot{i, id})
		}
	}
	return out
}

// Plan simulates a fully accepted batch. Pass the server-owned next index
// (initially Unix milliseconds) and a fresh snapshot after partial failure.
func (p SeedPolicy) Plan(spots []Spot, states []Member, first int64) (WavePlan, error) {
	c := summarize(states)
	const maxJSInt = 1<<53 - 1
	if p.Limit < 0 || p.Limit > 2000 || p.PerRace < 0 || first < 0 || first > maxJSInt-int64(max(0, p.Limit-1)) || c.latest >= maxJSInt {
		return WavePlan{}, errors.New("invalid population limit, wave or seed index")
	}
	w := WavePlan{Wave: max(c.latest, 1), Threshold: 5, Existing: c.population, Targets: map[string]int{}}
	if p.Multiplier >= 50 {
		w.Threshold = 10
	}
	if c.latest > 0 && c.cohort > 0 && c.levels >= c.cohort*w.Threshold {
		w.Wave++
	}
	weights, ok := parseMix(p.ClassMix)
	if !ok {
		weights, _ = parseMix(DefaultMix)
		w.FallbackMix = true
	}
	if p.PerRace > maxJSInt/len(regions)/w.Wave {
		return WavePlan{}, errors.New("wave exceeds exact JS integer range")
	}
	full := len(regions) * p.PerRace * w.Wave
	w.Target = min(p.Limit, full)
	targets := weights.targets(w.Target)
	var missing [5]int
	for i, r := range regions {
		w.Targets[r.id] = targets[i]
		missing[i] = max(0, targets[i]-c.regional[i])
		w.Needed += missing[i]
	}
	if !c.known {
		w.Needed = max(0, w.Target-c.population)
	}
	available := min(p.Limit-c.population, w.Needed)
	if available <= 0 {
		return w, nil
	}
	batch := c.slots(spots, weights.targets(full), missing, available)
	a := intake{mix: weights, classes: c.classes, types: c.types, total: w.Target}
	for _, entry := range starters {
		a.regional[entry.race] += c.classes[entry.id]
	}
	for _, s := range batch {
		a.regional[s.race]++
	}
	// For a successful batch, existing + remaining stays constant.
	for i, n := range targets {
		a.regional[i] = max(n, a.regional[i])
	}
	for i, s := range batch {
		w.Recruits = append(w.Recruits, a.choose(s, first+int64(i)))
	}
	return w, nil
}
