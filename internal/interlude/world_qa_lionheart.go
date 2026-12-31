package interlude

import (
	"math"
	"time"

	"l2solo/internal/interlude/profession"
)

func lionheartRank(class int32, d skillDefinition) bool {
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	w := d.Attack
	return d.ID == 287 && !d.disabled && d.Mode == "A2" && d.TargetKind == "SELF" && d.MagicKind == "" &&
		w != nil && w.id == 287 && w.rank == d.DisplayLevel && w.rank >= 1 && w.rank <= 3 && (class == 45 && w.rank == 1 || class == 46) &&
		w.initial == 0 && w.cost > 0 && w.hit > 0 && w.reuse > 0 && w.modifier != nil && w.modifier.group == "RESIST_SPIRITLESS" &&
		w.modifier.priority == w.rank && w.modifier.spirit != nil && w.modifier.spirit.lion > 1
}

// Compare integer rolls after the chance cap. A strong stun can still
// have the same 25 successful rolls with and without Lionheart.
func (s *play) lionheartHelps(n *npc, w *attackSkill) bool {
	var before, after template
	for _, bucket := range n.data.dotSkills {
		for _, spell := range bucket {
			if spell == nil {
				continue
			}
			if spell.id == 5118 {
				return true
			}
			if spell.curse == nil || spell.activation <= 0 || spell.activation > 99 {
				continue
			}
			switch spell.trait {
			case "SHOCK", "HOLD", "SLEEP", "PARALYZE":
			default:
				continue
			}
			if before.mods == nil {
				before, _, _ = s.attributes()
				after = before
				after.traits.lion = w.modifier.spirit.lion
			}
			n.mu.Lock()
			// Consider a possible successful slot draw without consuming RNG.
			possible := s.fieldControlAllowed(n, spell, n.location(), position(s.selected), func(int32) int32 { return 0 })
			power := n.curseFactor("MA_DOWN")
			n.mu.Unlock()
			if !possible {
				continue
			}
			chance := func(t template) float64 { return math.Ceil(spell.monsterChanceWithPower(n.data, t.mods, t, power)) }
			if chance(after) < chance(before) {
				return true
			}
		}
	}
	return false
}

// qaOrcSpirit already checked visibility, current HP, silence and cast state.
func (s *play) qaLionheartReady(now time.Time, n *npc, t template) bool {
	if now.Before(s.skillReuse[287]) {
		return false
	}
	for _, d := range t.skills {
		if d.ID != 287 || !lionheartRank(t.class, d) || t.level < d.Attack.magicLevel {
			continue
		}
		w := t.castDefinition(d).Attack
		if float64(s.mp-w.cost) < t.mp*.25 {
			return false
		}
		for _, b := range s.boosts {
			if b.group == w.modifier.group && now.Before(b.until) && b.priority >= w.rank {
				return false
			}
		}
		return s.lionheartHelps(n, w)
	}
	return false
}
