package interlude

import "time"

// CT0 PlayerStatus and LocationUtil. The controlling session owns the
// servitor HP. A pet summoned from a control item never qualifies.
func (s *play) transferPain(damage float64) (float64, []packet) {
	if damage < 1 || s.health <= 0 || s.pet.id == 0 || s.pet.dead || !s.pet.servitor() || s.companion.hp <= 1 {
		return damage, nil
	}
	for _, a := range s.stances {
		if a.spec.transfer == 0 {
			continue
		}
		r := 1000 + int(s.game.classes[s.selected.ClassID].radius[s.selected.Sex]) + int(s.pet.template.npc.Radius.Value)
		if distance3(position(s.selected), s.pet.pos) > float64(r) {
			break
		}
		part := min(int64(s.companion.hp-1), int64(damage)*int64(a.spec.transfer)/100)
		if part > 0 {
			return damage - float64(part), s.damageCompanion(int32(part))
		}
	}
	return damage, nil
}

// Creature.onHitTimer only reflects ordinary non-bow hits. Never re-enter
// the attack pipeline under the spawn lock.
func (s *play) riposteHit(n *npc, damage int32) int32 {
	for _, a := range s.stances {
		if a.spec.reflect == 0 {
			continue
		}
		if id := n.data.Equipment.RightHand; id > 0 {
			if s.game.catalog == nil {
				return 0
			}
			item, ok := s.game.catalog.Lookup(id)
			if !ok {
				return 0
			}
			for _, attr := range item.Sets {
				if attr.Key == "weapon_type" && attr.Value == "BOW" {
					return 0
				}
			}
		}
		return min(int32(s.base().hp), int32(float64(a.spec.reflect)/100*float64(damage)))
	}
	return 0
}

// Skill.activate redirects the continuous part only. Keep the direct hit
// on the original target. The caller owns n.mu for both single and area casts.
func (n *npc) acceptDebuff(w *attackSkill, t template, mods *statMods, now time.Time, roll func(int32) int32) bool {
	// Formulas.calcBuffDebuffReflection adds the matching stat to Riposte.
	chance := t.traits.reflect
	if farmDebuff(w.id) || monsterDotSpecs[w.id].magic {
		chance += t.traits.mirrorMagic
	} else {
		chance += t.traits.mirrorPhys
	}
	if w.reflectable && chance > 0 && roll(100) < chance {
		if w.activation > 99 || float64(roll(100)) < w.curseChance(n.data, mods, t.traits.magic, 1) {
			n.setCurse(now, w.curse, point{}, nil)
		}
		return false
	}
	return w.activation > 99 || float64(roll(100)) < w.monsterChanceWithPower(n.data, mods, t, n.curseFactor("MA_DOWN"))
}
