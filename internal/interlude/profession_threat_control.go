package interlude

import "fmt"

func daggerThreat(id int32) bool  { return id == 11 || id == 12 }
func threatControl(id int32) bool { return id == 2 || daggerThreat(id) || id == 1075 }

func (d skillDefinition) bindThreatControl(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 hate control %d", d.ID)
	if d.Mode != "A1" || d.TargetKind != "ONE" || d.Trait != "DERANGEMENT" || d.AreaRange != "" || d.Reagent != "" || d.RawCool != "" || d.EffectPoints != "" || d.RawPower != "" || len(d.SelfEffects) > 0 {
		return bad
	}
	if daggerThreat(d.ID) {
		if d.MagicKind != "" || d.RawInitial != "" || d.Conditions.Using.Kind != "DAGGER" || len(d.Effects) != 2 || d.Effects[1].Name != "TargetCancel" || d.Effects[1].Chance != "70" {
			return bad
		}
		w.weapons = []string{"DAGGER"}
		p[&w.cancelRate] = d.Effects[1].Chance
	} else if d.MagicKind != "1" || d.Conditions.Using.Kind != "" || len(d.Effects) != 1 {
		return bad
	}
	name, rate := "RandomizeHate", "80"
	switch d.ID {
	case 2, 12:
		if d.ID == 2 {
			p[&w.initial] = d.RawInitial
		}
	case 11:
		name, rate = "DeleteHateOfMe", "50"
	case 1075:
		// The tables exist but the XML has no references to either one.
		if d.RawInitial != "" || d.RawMagic != "" {
			return bad
		}
		delete(p, &w.magicLevel)
		name, rate = "DeleteHate", "40"
	default:
		return bad
	}
	if d.Effects[0].Name != name || d.Effects[0].Chance != rate {
		return bad
	}
	delete(p, &w.power)
	p[&w.activation], p[&w.escape] = d.Effects[0].Chance, d.RawEffectRange
	w.trait = d.Trait
	return nil
}

// Passive DERANGEMENT traits used by CT0 0.1.27 NPC templates. DefenceTrait
// multiplies float modifiers, except +100 which gives complete immunity.
func (d *npcData) threatResistance() float64 {
	defence := float32(1)
	for _, r := range d.SkillList {
		switch r.ID {
		case 4045, 4332, 7028:
			return 0
		case 4121:
			// Only rank 1 occurs in the static 0.1.27 NPC templates.
			if r.Level == "1" {
				defence *= 1.05
			}
		}
	}
	return max(.05, float64(2-defence))
}

func (n *npc) applyThreatControl(a *participant, w *attackSkill, attr float64, roll func(int) int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if a == nil || n.hp <= 0 || n.resolving {
		return
	}
	bonus := n.data.threatResistance() * attr
	success := func(rate int32) bool {
		return float64(roll(100)) < float64(w.magicLevel+rate-n.data.Level+30-n.data.Stats.Int)*bonus
	}
	if success(w.activation) {
		switch w.id {
		case 2, 12:
			n.transferHate(a, roll)
		case 11:
			if n.castleGuard {
				k := guardFocus{owner: a}
				if v, ok := n.threats[k]; ok {
					v.hate = 0
					n.threats[k] = v
				}
			} else if _, ok := n.hate[a]; ok {
				n.hate[a] = 0
			}
			n.running = false
		case 1075:
			n.scriptedHate = 0
			n.hate = nil
			n.damage = nil
			n.dragonHits = nil
			n.threats = nil
			n.setFocus(guardFocus{})
			n.running = false
		}
	}
	// A separate effect with its own roll. TargetCancel skips raids.
	if w.cancelRate > 0 && success(w.cancelRate) && n.raid == nil {
		n.focus = guardFocus{}
		n.petBlow = 0
		n.interruptAction()
	}
}

// Caller holds npc.mu. CT0 RandomizeHate picks another aggro key, including
// zero-hate entries, leaves damage intact and adds no caster on a neutral mob.
func (n *npc) transferHate(a *participant, roll func(int) int) {
	const limit = 1_000_000_000_000_000
	if n.castleGuard {
		self := guardFocus{owner: a}
		target, ok := otherThreat(n.threats, self, roll)
		if !ok {
			return
		}
		v, exists := n.threats[self]
		if exists {
			n.threats[self] = guardThreat{damage: v.damage}
		}
		if v.hate == 0 && target.pet == 0 {
			v.hate = 1
		}
		n.guardAggro(target, 0, v.hate)
		return
	}
	target, ok := otherThreat(n.hate, a, roll)
	if !ok {
		return
	}
	amount, exists := n.hate[a]
	if exists {
		n.hate[a] = 0
	}
	// Attackable.addDamageHate(player, 0, 0) adds one point.
	if amount == 0 {
		amount = 1
	}
	n.hate[target] = min(limit-amount, n.hate[target]) + amount
}

func otherThreat[K comparable, V any](ledger map[K]V, self K, roll func(int) int) (K, bool) {
	size := len(ledger)
	if _, ok := ledger[self]; ok {
		size--
	}
	if size > 0 {
		index := roll(size)
		for k := range ledger {
			if k != self {
				if index == 0 {
					return k, true
				}
				index--
			}
		}
	}
	return self, false
}
