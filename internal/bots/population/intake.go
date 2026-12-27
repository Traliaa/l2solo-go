// Adapted from L2Solo a09aef1 PopulationIntakePolicy and BotPersonaTypes.
// Only starting classes participate. See seed_tables.go for the pinned data.
package population

import (
	"math"
	"strconv"
	"strings"
)

type starter struct {
	name     string
	id, race int
	role     string
}
type personality struct {
	name, drive string
	share       float64
	affinity    [9]float64
	center      [10]float64
}

type Traits struct {
	Sociability, Commitment, Caution, Ambition, Assertiveness, Empathy, Resilience float64
}
type Inclinations struct{ PVP, Justice, Speculation float64 }
type Recruit struct {
	Index                  int64
	Region, SpotID         string
	Race, ClassID          int
	Role, Archetype, Drive string
	Traits                 Traits
	Inclinations           Inclinations
}

type mix [9]float64

func parseMix(text string) (mix, bool) {
	var weights mix
	for _, part := range strings.Split(text, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			return mix{}, false
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if value == "" {
			value = "0"
		}
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return mix{}, false
		}
		found := false
		for i, c := range starters {
			if c.name == name {
				weights[i] = n
				found = true
				break
			}
		}
		if !found {
			return mix{}, false
		}
	}
	var sum float64
	for _, n := range weights {
		sum += n
	}
	return weights, sum > 0 && !math.IsInf(sum, 0)
}

// Seeds and salts here are ASCII, so each byte is one JS charCodeAt unit.
func roll(seed, salt string) float64 {
	h := uint32(2166136261)
	text := seed + ":" + salt
	for i := 0; i < len(text); i++ {
		h = (h ^ uint32(text[i])) * 16777619
	}
	h += h << 13
	h ^= h >> 7
	h += h << 3
	h ^= h >> 17
	h += h << 5
	return float64(h) / 4294967296
}

func pick(weights []float64, u float64) int {
	total := 0.0
	last := 0
	for i, w := range weights {
		total += w
		if w > 0 {
			last = i
		}
	}
	left := u * total
	for i, w := range weights {
		if left < w {
			return i
		}
		left -= w
	}
	return last
}
func deficit(have int, target float64) float64 {
	return max(0.03, 1-float64(have)/max(1, target))
}

type intake struct {
	mix      mix
	classes  map[int]int
	types    map[string]int
	total    int
	regional [5]int
}

func (a *intake) choose(slot slot, index int64) Recruit {
	seed := strconv.FormatInt(index, 10)
	var sum float64
	var count int
	for i, c := range starters {
		if c.race == slot.race {
			sum += a.mix[i]
			count++
		}
	}
	var weights [9]float64
	for i, c := range starters {
		if c.race != slot.race {
			continue
		}
		share := 1 / float64(count)
		if sum > 0 {
			share = a.mix[i] / sum
		}
		weights[i] = share * deficit(a.classes[c.id], share*float64(a.regional[c.race]))
	}
	class := pick(weights[:], roll(seed, "intake-class"))
	c := starters[class]
	var chances [len(personalities)]float64
	for i, t := range personalities {
		chances[i] = t.affinity[class] * t.share * deficit(a.types[t.name], t.share*float64(a.total))
	}
	t := personalities[pick(chances[:], roll(seed, "intake-type"))]
	a.classes[c.id]++
	a.types[t.name]++
	traits, inc := t.values(seed)
	return Recruit{Index: index, Region: regions[c.race].id, SpotID: slot.id, Race: c.race, ClassID: c.id,
		Role: c.role, Archetype: t.name, Drive: t.drive, Traits: traits, Inclinations: inc}
}

func (t personality) values(seed string) (Traits, Inclinations) {
	names := [...]string{"t:sociability", "t:commitment", "t:caution", "t:ambition", "t:assertiveness", "t:empathy", "t:resilience", "i:pvp", "i:justice", "i:speculation"}
	var v [10]float64
	for i, n := range names {
		spread := (roll(seed, n+":a") + roll(seed, n+":b") - 1) * 0.2
		v[i] = math.Round(min(1, max(0, t.center[i]+spread))*100) / 100
	}
	return Traits{v[0], v[1], v[2], v[3], v[4], v[5], v[6]}, Inclinations{v[7], v[8], v[9]}
}
