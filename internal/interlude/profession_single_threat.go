package interlude

import "fmt"

// Both spells target one creature. Neither deals damage: the power table of
// Aggression is not the threat amount (Creature.onMagicHitTimer uses effectPoint).
func (d skillDefinition) bindSingleThreat(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 threat skill %d", d.ID)
	if d.TargetKind != "ONE" || d.AreaRange != "" || d.Conditions.Using.Kind != "" || d.Reagent != "" || d.RawCool != "" || len(d.SelfEffects) > 0 {
		return bad
	}
	delete(p, &w.power)
	p[&w.escape] = d.RawEffectRange
	switch d.ID {
	case 15:
		if d.Mode != "A1" || d.MagicKind != "1" || d.Trait != "DERANGEMENT" || d.EffectPoints != "" || len(d.Effects) != 1 || d.Effects[0].Name != "AddHate" {
			return bad
		}
		p[&w.initial] = d.RawInitial
		p[&w.hate] = d.Effects[0].Power
	case 28:
		if d.Mode != "A2" || d.MagicKind != "" || d.Debuff != "true" || d.Group != "TARGET_LOCK" || d.Priority != "1" || d.Lifetime != "3" || len(d.Effects) != 2 || d.Effects[0].Name != "TargetMe" || d.Effects[1].Name != "GetAgro" || d.Effects[0].Chance != "60" || d.Effects[1].Chance != "60" {
			return bad
		}
		p[&w.hate] = d.EffectPoints
		p[&w.activation] = d.Effects[1].Chance
	default:
		return bad
	}
	return nil
}

// CT0 0.1.27 AddHate negates the negative power before reduceHate.
// Despite its name, reduceHate passes this positive amount directly to
// AggroInfo.addHate on an existing entry. No ATTACKED event at effectPoint 0.
func (n *npc) applyCharm(a *participant, amount int32) {
	if a == nil || amount <= 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving {
		return
	}
	if n.castleGuard {
		k := guardFocus{owner: a}
		if current, ok := n.threats[k]; ok {
			current.hate = 0
			n.threats[k] = current
		}
		n.setFocus(guardFocus{})
		return
	}
	const limit = 1_000_000_000_000_000
	if existing, ok := n.hate[a]; ok {
		n.hate[a] = min(limit-int64(amount), existing) + int64(amount)
	}
}
