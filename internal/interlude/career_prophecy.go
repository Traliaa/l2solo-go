package interlude

import (
	"context"
	"fmt"
	"l2solo/internal/storage"
	"time"
)

func memberBlessing(id int32) bool { return id == 1411 || id >= 1355 && id <= 1357 }
func (d skillDefinition) bindBlessing(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 party blessing %d", d.ID)
	if w.rank != 1 || d.Ranks != "1" || d.Mode != "A2" || d.TargetKind != "PARTY_MEMBER" || d.MagicKind != "1" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" || d.Debuff == "true" {
		return bad
	}
	if d.ID == 1411 {
		if d.Group != "ABNORMAL_INVINCIBILITY" || d.Priority != "2" || d.Lifetime != "30" || d.Reagent != "" || d.Effects[0].Set.Stat != "debuffImmunity" || d.Effects[0].Set.Raw != "1" {
			return bad
		}
	} else {
		if d.Group != "MULTI_BUFF" || d.Priority != "1" || d.Lifetime != "300" || d.Reagent != "3031" || d.ReagentCount != "5" || d.spirit == nil {
			return bad
		}
		x := d.spirit
		var layout string
		for _, op := range x.Add {
			layout += "+" + op.Stat + op.Raw
		}
		for _, op := range x.Mul {
			if op.Value != "" {
				if len(op.Side) != 1 || op.Side[0] != (focusCondition{Behind: "true"}) {
					return bad
				}
				layout += "@" + op.Stat + op.Value
			} else {
				layout += "*" + op.Stat + op.Raw
			}
		}
		if layout != [3]string{"*mAtk1.2*mDef1.2*mAtkSpd1.2*mCritRate2.0*regMp1.2*runSpd0.8*debuffVuln0.9", "+accCombat4*pAtk1.1*pDef1.2*pAtkSpd1.2*runSpd0.9*maxHp1.2*regHp1.2*debuffVuln0.9", "+accCombat4+rEvas4+absorbDam5*pAtkSpd1.2@critRate1.2@critDmg1.2*debuffVuln0.9"}[d.ID-1355] {
			return bad
		}
		p[&w.consumeID], p[&w.consumeCount] = d.Reagent, d.ReagentCount
	}
	duration, err := time.ParseDuration(d.Lifetime + "s")
	if err != nil {
		return err
	}
	delete(p, &w.power)
	w.modifier = &attackModifier{duration: duration, group: d.Group, factor: 1}
	p[&w.initial], p[&w.escape], p[&w.modifier.priority] = d.RawInitial, d.RawEffectRange, d.Priority
	return nil
}
func (s *play) consumeBlessing(w *attackSkill) (bool, error) {
	if !s.ownsCharacter() || s.stall != nil || s.managing || s.fishingSession != nil || s.count(w.consumeID) < w.consumeCount {
		return false, s.send(packet{37})
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		return s.spend(ctx, q, s.findItem(w.consumeID), w.consumeCount)
	}); err != nil {
		return false, s.exchangeResult(err)
	}
	return true, s.send(s.bag().list(0))
}
func (t template) magicCriticalBase() float64 {
	rate := 5.
	if t.boosts[365].id == 365 {
		rate *= 2
	}
	if t.boosts[1355].id == 1355 {
		rate *= 2
	}
	return rate
}
func (t template) regenHPFactor() float64 {
	factor := 1.0
	if t.boosts[1356].id == 1356 {
		factor = 1.2
	}
	for _, id := range [...]int32{1044, 265, 5188} {
		if h, ok := t.boosts[id]; ok {
			factor *= h.amount
		}
	}
	return factor
}
