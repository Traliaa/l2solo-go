package interlude

import (
	"fmt"
	"slices"
	"time"
)

func (d skillDefinition) bindCleanse(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 cleanse %d", d.ID)
	if w.rank != 1 || d.Mode != "A1" || d.MagicKind != "1" || d.ReagentCount != "1" || len(d.Effects) != 1 {
		return bad
	}
	e := d.Effects[0]
	if e.Name != "DispelByCategory" || e.Slot != "debuff" || e.Rate != "100" || e.Max != "10" {
		return bad
	}
	delete(p, &w.power)
	p[&w.initial], p[&w.consumeID], p[&w.consumeCount] = d.RawInitial, d.Reagent, d.ReagentCount
	if d.ID == 1409 {
		if d.TargetKind != "ONE" || d.Reagent != "8874" || d.RawRange != "600" || d.RawEffectRange != "900" {
			return bad
		}
		p[&w.escape] = d.RawEffectRange
		return nil
	}
	if d.TargetKind != "CLAN" || d.AreaRange != "180" || d.Reagent != "8876" || d.BlockedOlympiad != "true" || d.StaticReuse != "true" || d.Conditions.Player.Active != "5105,2" {
		return bad
	}
	delete(p, &w.reach)
	w.aura = true
	p[&w.area] = d.AreaRange
	return nil
}

// Formulas.calcCancelEffects visits the debuff list newest first. At rate
// 100 every eligible entry succeeds. Restored ties use a stable skill order.
func (s *play) cleanse(now time.Time) {
	var effects []herbEffect
	for _, h := range s.boosts {
		if h.cleansable && now.Before(h.until) {
			effects = append(effects, h)
		}
	}
	slices.SortFunc(effects, func(a, b herbEffect) int {
		if a.applied.Equal(b.applied) {
			return int(b.id - a.id)
		}
		return b.applied.Compare(a.applied)
	})
	for _, h := range effects[:min(10, len(effects))] {
		delete(s.boosts, h.id)
	}
}
