// Solo, between-fights subset of L2Solo a09aef1 RestPolicy and HuntingState.
// Inputs are immutable facts. Decisions never send packets or change vitals.
package population

import (
	"math"
	"slices"
)

type Hunter struct {
	ID                                    int64
	Level, ClassID, LevelPenalty          int
	Role, CombatRole, Region, CurrentSpot string
	Skills                                []int
	Persona                               *Traits
	Equipment                             Gear
	Stats                                 CombatStats
	SelfHealWithMP                        bool
}

type Regen struct{ HP, MP float64 }
type Pet struct {
	Ratio    float64
	Healable bool
}
type Recovery struct {
	HP, MaxHP, MP, MaxMP   float64
	Resting, Whole, Locked bool
	Pet                    *Pet
	Seated, Standing       Regen
}

func (h Hunter) manaRole() bool {
	return h.Role == "mage" || h.Role == "archer" || h.Role == "healer" ||
		h.Role == "buffer" && slices.Contains([]int{17, 49, 50, 51, 52}, h.ClassID)
}
func (v Recovery) petLow(line float64) bool {
	return v.Pet != nil && !v.Pet.Healable && v.Pet.Ratio < line
}

func (h Hunter) NeedsRest(v Recovery) bool {
	hp, mp := 0.35, 0.2
	if v.Locked {
		hp, mp = 0.95, 0.95
	}
	return v.HP/math.Max(1, v.MaxHP) < hp || v.petLow(hp) ||
		(h.manaRole() || h.SelfHealWithMP) && v.MP/math.Max(1, v.MaxMP) < mp
}

func (h Hunter) RestOver(v Recovery) bool {
	if v.petLow(0.95) {
		return false
	}
	if v.Whole {
		return v.HP >= max(1, v.MaxHP) && v.MP >= max(1, v.MaxMP)
	}
	line := 0.95
	if h.Persona != nil {
		line += (min(1, max(0, h.Persona.Caution)) - 0.5) * 2 * 0.03
	}
	return v.HP/max(1, v.MaxHP) >= line && (!h.manaRole() && !h.SelfHealWithMP || v.MP/max(1, v.MaxMP) >= line)
}

func (h Hunter) RestSeated(v Recovery) bool {
	ticks := func(rate Regen) float64 {
		hp := max(0, v.MaxHP-v.HP) / max(0.01, rate.HP)
		if h.manaRole() || h.SelfHealWithMP {
			return max(hp, max(0, v.MaxMP-v.MP)/max(0.01, rate.MP))
		}
		return hp
	}
	return ticks(v.Seated) <= ticks(v.Standing)
}

type HuntView struct {
	Stay     *Stay // optional, owned by this hunter only
	Survey   Survey
	Recovery Recovery
	Targets  []Mob
	Grounds  []Ground
	Options  HuntOptions
}
type Intent struct {
	Action        string
	Replan        bool
	Seated, Whole bool
	TargetID      int64
	SpotID, Route string
}

// DecideHunt handles only a free solo turn after emergency and consumable
// handling. The caller passes legal, visible targets and reachable grounds.
func (h Hunter) DecideHunt(view HuntView) Intent {
	return h.huntFor(view, "")
}

func (h Hunter) huntFor(view HuntView, planned string) Intent {
	v := view.Recovery
	if h.ID <= 0 || h.Level < 1 || v.HP <= 0 || v.MaxHP <= 0 {
		return Intent{Action: "wait"}
	}
	if v.Resting && !h.RestOver(v) || !v.Resting && h.NeedsRest(v) {
		return Intent{Action: "rest", Seated: h.RestSeated(v), Whole: v.Resting && v.Whole}
	}
	if target, ok := h.BestTarget(view.Targets, view.Options); ok {
		if target.NeedsRecovery {
			v.Whole = false
			return Intent{Action: "rest", Seated: h.RestSeated(v), Whole: h.RestOver(v)}
		}
		if view.Stay != nil {
			*view.Stay = Stay{}
		}
		return Intent{Action: "hunt", TargetID: target.ID}
	}
	if view.Survey.Pending {
		return Intent{Action: "wait"}
	}
	if view.Stay != nil && h.CurrentSpot != "" && view.Survey.Selected {
		return h.emptyScan(view.Stay, view.Survey, v)
	}
	if best, ok := h.bestGroundFor(view.Grounds, planned); ok {
		action := "travel"
		if h.CurrentSpot == best.ID {
			action = "search"
		}
		return Intent{Action: action, SpotID: best.ID, Route: best.Route}
	}
	return Intent{Action: "wait"}
}
