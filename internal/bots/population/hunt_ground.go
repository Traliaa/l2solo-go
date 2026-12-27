// Solo routes from L2Solo a09aef1 LevelingRoutes, SpotService and
// BotHuntingGroundPolicy. Economic value and combat viability are inputs.
package population

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

type route struct {
	id                                string
	low, high, skill                  int
	roles, required, preferred, avoid string
}

// Grade ranks: none=0, D=1, C=2, B=3, A=4, S=5. Equipped items only.
type Gear struct {
	Weapon int
	Armor  []int
}
type Ground struct {
	ID, Name, AreaID, AreaName     string
	Center                         Point
	NPCNames, Tags, LocalRegions   []string
	Authoritative, Peace, Raid     bool
	MinLevel, MaxLevel, LocalUntil int
	Average, Density, ValueHours   float64
	LevelCounts                    map[int]int
	Matchup                        Matchup
}
type RankedGround struct {
	ID, Route string
	Score     float64
}

func (g Ground) tags() []string {
	if g.Authoritative {
		return g.Tags
	}
	text := strings.ToLower(g.ID + " " + g.Name + " " + strings.Join(g.NPCNames, " "))
	var out []string
	for _, p := range huntTags {
		if p.pattern.MatchString(text) {
			out = append(out, p.tag)
		}
	}
	if g.MinLevel <= 18 && g.MaxLevel <= 20 {
		out = append(out, "starter")
	}
	if g.MaxLevel-g.MinLevel <= 5 {
		out = append(out, "normal_hp")
	}
	return out
}

func (g Ground) suitable(level int) bool {
	lo, hi := max(1, level-7), level+3
	density := 0.0
	if len(g.LevelCounts) > 0 {
		for i := lo; i <= hi; i++ {
			density += float64(g.LevelCounts[i])
		}
	} else if max(g.MinLevel, g.MaxLevel) >= lo && g.MinLevel <= hi {
		density = min(g.Density, max(1, g.Density*0.5))
	}
	return density >= 3 && density/max(1, g.Density) >= 0.25
}

var cruma = regexp.MustCompile(`(?i)\bcruma(?: tower)?\b`)
var tower = regexp.MustCompile(`(?i)\btower of insolence\b`)
var lair = regexp.MustCompile(`(?i)\b(?:antharas(?:'s|')? lair|lair of antharas)\b`)
var deep = regexp.MustCompile(`(?i)\b(catacomb|necropolis)\b`)

func grade(level int) int {
	for i, threshold := range []int{20, 40, 52, 61, 76} {
		if level < threshold {
			return i
		}
	}
	return 5
}

func (g Ground) allowed(level int, tags []string, gear Gear) bool {
	name := strings.Join([]string{g.ID, g.Name, g.AreaID, g.AreaName}, " ")
	rank := 0
	switch {
	case cruma.MatchString(name):
		rank = 2
	case tower.MatchString(name):
		rank = 3
	case lair.MatchString(name):
		rank = 4
	default:
		hard := slices.Contains(tags, "catacomb") || deep.MatchString(name)
		if !hard && !slices.Contains(tags, "party_required") {
			return true
		}
		rank = grade(level)
		if level < g.MaxLevel+6 || rank <= grade(g.MaxLevel) || hard && rank < 5 {
			return false
		}
	}
	if level < g.MinLevel || gear.Weapon < rank {
		return false
	}
	pieces := 0
	for _, v := range gear.Armor {
		if v >= rank {
			pieces++
		}
	}
	return pieces >= 4
}

func (g Ground) foreign(origin string, level int, tags []string) bool {
	until := g.LocalUntil
	if until == 0 {
		until = 20
	}
	if origin == "" || level > until {
		return false
	}
	if len(g.LocalRegions) > 0 {
		return !slices.Contains(g.LocalRegions, origin)
	}
	if !slices.Contains(tags, "starter") {
		return false
	}
	known := false
	for _, r := range regions {
		if g.Center.distance(r.center) <= 42000 {
			if origin == r.id {
				return false
			}
			known = true
		}
	}
	return known
}

func variation(id string, actor int64) float64 {
	h := uint32(2166136261)
	for _, ch := range utf16.Encode([]rune(id + ":" + strconv.FormatInt(actor, 10))) {
		h = (h ^ uint32(ch)) * 16777619
	}
	return float64(h % 25)
}
func overlaps(tags []string, names string) int {
	n := 0
	for _, v := range strings.Fields(names) {
		if slices.Contains(tags, v) {
			n++
		}
	}
	return n
}
func (h Hunter) routeFor(level int, gap float64, tags []string) (string, float64) {
	id := ""
	best := 0.0
	for _, r := range soloRoutes {
		roles := strings.Fields(r.roles)
		required := len(strings.Fields(r.required))
		if level < r.low-3 || level > r.high+3 || !slices.Contains(roles, h.Role) ||
			r.skill != 0 && !slices.Contains(h.Skills, r.skill) || overlaps(tags, r.required) != required || overlaps(tags, r.avoid) > 0 {
			continue
		}
		score := float64(70+16+28+required*30+overlaps(tags, r.preferred)*22) - gap*12 - math.Abs(float64(r.low+r.high)/2-float64(level))*1.5
		if len(roles) <= 3 {
			score += 18
		}
		if id == "" || score > best {
			id, best = r.id, score
		}
	}
	return id, best
}

func (h Hunter) BestGround(grounds []Ground) (RankedGround, bool) {
	return h.bestGroundFor(grounds, "")
}

func (h Hunter) bestGroundFor(grounds []Ground, planned string) (RankedGround, bool) {
	level := max(1, h.Level-h.LevelPenalty)
	var best RankedGround
	for _, g := range grounds {
		if g.ID == "" || g.Raid || !g.Matchup.Eligible || !g.suitable(level) {
			continue
		}
		tags := g.tags()
		if !g.allowed(level, tags, h.Equipment) {
			continue
		}
		avg := g.Average
		if avg == 0 {
			avg = float64(max(1, g.MinLevel))
		}
		gap := math.Abs(avg - float64(level))
		id, bonus := h.routeFor(level, gap, tags)
		density := g.Density
		if density == 0 {
			density = 1
		}
		score := min(12, density)*3 - gap*18
		if g.Peace {
			score -= 40
		}
		score += bonus
		score += variation(g.ID, h.ID)
		score += g.ValueHours * 100
		if g.ID == planned {
			score += 100000
		} // GearAcquisitionPlanner.scoreSpot
		if g.foreign(h.Region, level, tags) {
			score -= 10000
		}
		score -= g.Matchup.Penalty
		if !math.IsNaN(score) && !math.IsInf(score, 0) && (best.ID == "" || score > best.Score) {
			best = RankedGround{g.ID, id, score}
		}
	}
	return best, best.ID != ""
}
