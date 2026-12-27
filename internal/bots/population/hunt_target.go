// Adapted from L2Solo a09aef1 BotTargetScorer, BotHuntingTargetPolicy
// and HuntingState. Pull and survival verdicts come from the world adapter.
package population

import (
	"math"
	"regexp"
	"strings"
)

type CombatStats struct{ PAtk, MAtk, PDef, MDef, MaxHP float64 }
type Matchup struct {
	Eligible, SurvivalKnown bool
	Penalty                 float64
}
type Mob struct {
	NeedsRecovery                                           bool // visible, eligible pull refused with current resources
	ID                                                      int64
	TemplateID, Level, SocialAllies                         int
	SpotID, Name, Clan, Title                               string
	Distance, VerticalGap                                   float64
	Attackable, Dead, Raid, RetryCooldown, Claimed, Blocked bool
	DirectPath                                              *bool
	Stats                                                   CombatStats
	Matchup                                                 Matchup
}
type HuntOptions struct {
	FreeOnly, Economic, AllowEasier, DeferredOccupation bool
	PlannedTemplate                                     int
}
type RankedTarget struct {
	ID                    int64
	Score                 int
	Easier, NeedsRecovery bool
	planned               bool
}

var siegeClan = regexp.MustCompile(`(?i)\bsiege\b`)
var royalGatekeeper = regexp.MustCompile(`(?i)^(Gludio|Dion|Giran|Oren|Aden) Royal Gatekeeper$`)

func (m Mob) permitted() bool {
	return m.ID > 0 && m.Attackable && !m.Dead && !m.Raid && !m.RetryCooldown && !m.Blocked && m.Matchup.Eligible &&
		!strings.EqualFold(strings.TrimSpace(m.Title), "quest monster") && !siegeClan.MatchString(m.Clan) && !royalGatekeeper.MatchString(m.Name)
}

func (h Hunter) powerRatio(n CombatStats) float64 {
	b := h.Stats
	if b.PDef <= 0 || n.PAtk <= 0 || b.MaxHP <= 0 || n.MaxHP <= 0 {
		return 0
	}
	role := h.CombatRole
	if role == "" {
		role = h.Role
	}
	offense := 0.0
	if role != "mage" && n.PDef > 0 {
		offense = b.PAtk / n.PDef
	}
	if (role == "" || role == "mage") && n.MDef > 0 {
		offense = max(offense, b.MAtk/n.MDef)
	}
	if offense <= 0 {
		return 0
	}
	return math.Cbrt(max(0.001, offense*(b.PDef/n.PAtk)*(b.MaxHP/n.MaxHP)))
}

func (h Hunter) scoreTarget(m Mob, gap int) (int, bool) {
	vertical := math.Abs(m.VerticalGap)
	if !m.permitted() || gap > 8 || vertical > 1200 {
		return 0, false
	}
	power := h.powerRatio(m.Stats)
	if !m.Matchup.SurvivalKnown && power > 0 && power < 0.72 {
		return 0, false
	}
	value := 1000 - m.Matchup.Penalty - max(0, m.Distance)/10 - math.Abs(float64(gap))*55
	value -= float64(max(0, gap-3)*110 + max(0, -7-gap)*35)
	value -= vertical / 4
	if power > 0 {
		value -= max(0, 1-power) * 500
	}
	if h.CurrentSpot != "" && m.SpotID != "" {
		if h.CurrentSpot == m.SpotID {
			value += 180
		} else {
			value -= 140
		}
	}
	if m.Claimed {
		value -= 450
	}
	value -= float64(max(0, m.SocialAllies)) * 75
	if m.DirectPath != nil {
		if *m.DirectPath {
			value += 40
		} else {
			value -= 300
		}
	}
	return int(math.Floor(value + 0.5)), !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (h Hunter) BestTarget(mobs []Mob, opts HuntOptions) (RankedTarget, bool) {
	var best, easy RankedTarget

	for _, m := range mobs {
		if opts.FreeOnly && m.Claimed {
			continue
		}
		gap := m.Level - h.Level
		if m.Level <= 0 {
			gap = 0
		}
		score, ok := h.scoreTarget(m, gap)
		if !ok {
			continue
		}
		candidate := RankedTarget{ID: m.ID, Score: score, NeedsRecovery: m.NeedsRecovery,
			planned: opts.PlannedTemplate > 0 && opts.PlannedTemplate == m.TemplateID && !m.Claimed && m.SpotID == h.CurrentSpot}
		if gap < -7 && opts.AllowEasier && (gap >= -15 || opts.DeferredOccupation && m.Matchup.SurvivalKnown) {
			if candidate.before(easy) {
				easy = candidate
				easy.Easier = true
			}
		}
		if score <= 0 || gap < -7 && (!opts.Economic || gap < -15) {
			continue
		}
		if candidate.before(best) {
			best = candidate
		}
	}
	if best.ID != 0 {
		return best, true
	}
	return easy, easy.ID != 0
}

func (t RankedTarget) before(other RankedTarget) bool {
	if other.ID == 0 {
		return true
	}
	if t.NeedsRecovery != other.NeedsRecovery {
		return !t.NeedsRecovery
	}
	if t.planned != other.planned {
		return t.planned
	}
	return t.Score > other.Score
}
