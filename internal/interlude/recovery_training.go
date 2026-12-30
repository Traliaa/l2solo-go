package interlude

import (
	"fmt"
	"strings"
	"time"

	"l2solo/internal/interlude/profession"
)

func recoverySkill(id int32) bool { return id == 1013 || id == 1020 || id == 1401 || id == 1402 }
func partyHeal(id int32) bool     { return id == 1219 || id == 1402 }
func recoveryLesson(class int32, v skillLearn) bool {
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	w := v.Def.Attack
	if !v.NPC || v.Auto || v.Cost <= 0 || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || w == nil || w.id != v.ID || w.rank != v.Level || v.Level < 1 || w.heal <= 0 || !combatBook(v) {
		return false
	}
	switch v.ID {
	case 1013:
		return firstCombatSkill(class, 1013, v.Level) || (class == 30 || class == 43) && v.Level <= 32
	case 1020:
		return (class == 16 || class == 30) && v.Level <= 27 && w.cure > 0
	case 1401:
		return (class == 16 || class == 30) && v.Level <= 11 && w.consumeID == 3031 && w.consumeCount == 1
	case 1402:
		return class == 16 && v.Level <= 5 && w.consumeID == 3031 && w.consumeCount == 4
	}
	return false
}

func (d skillDefinition) bindRecovery(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid recovery %d/%d", d.ID, w.rank)
	if d.Mode != "A1" || d.MagicKind != "1" || d.Group != "" || w.rank < 1 || len(d.Effects) == 0 || d.Effects[0].Power != "#amount" || len(d.SelfEffects) > 0 {
		return bad
	}
	if d.ID == 1402 {
		if d.TargetKind != "PARTY" || d.AreaRange != "750" {
			return bad
		}
		delete(p, &w.reach)
		p[&w.area] = d.AreaRange
	} else {
		if d.TargetKind != "ONE" {
			return bad
		}
		p[&w.escape] = d.RawEffectRange
	}
	if d.ID == 1401 || d.ID == 1402 {
		if d.Reagent != "3031" || d.ID == 1401 && d.ReagentCount != "1" || d.ID == 1402 && d.ReagentCount != "4" {
			return bad
		}
		p[&w.consumeID], p[&w.consumeCount] = d.Reagent, d.ReagentCount
	} else if d.Reagent != "" {
		return bad
	}
	limit := map[int32]int32{1013: 32, 1020: 27, 1401: 11, 1402: 5}[d.ID]
	if w.rank > limit || d.Ranks != fmt.Sprint(limit) {
		return bad
	}
	if d.ID == 1013 {
		if d.Conditions.Not.Target.Active != "1013" || d.Effects[0].Name != "ManaHealByLevel" || len(d.Effects) != 1 {
			return bad
		}
	} else if d.Effects[0].Name != "Heal" {
		return bad
	}
	if d.ID == 1020 {
		if len(d.Effects) != 2 || d.Effects[1].Name != "DispelBySlot" || d.Effects[1].Dispel != "#dispelAbnormals" {
			return bad
		}
		for _, table := range d.Tables {
			if table.Name != "#dispelAbnormals" {
				continue
			}
			values := strings.Fields(table.Values)
			if len(values) != 27 {
				return bad
			}
			switch values[w.rank-1] {
			case "POISON,3;BLEEDING,3":
				w.cure = 3
			case "POISON,7;BLEEDING,7":
				w.cure = 7
			case "POISON,9;BLEEDING,9":
				w.cure = 9
			default:
				return bad
			}
		}
		if w.cure == 0 {
			return bad
		}
	} else if len(d.Effects) != 1 {
		return bad
	}
	delete(p, &w.power)
	p[&w.initial] = d.RawInitial
	d.DisplayLevel = w.rank
	var err error
	w.heal, err = d.scalar(d.Effects[0].Power)
	return err
}

// ConditionTargetActiveSkillId tests learned skills, including disabled ones.
func (t template) knowsRecharge() bool {
	for _, d := range t.skills {
		if d.ID == 1013 {
			return true
		}
	}
	return false
}

func (s *play) receiveRecharge(w *attackSkill, now time.Time) error {
	t, _, _ := s.attributes()
	if s.health <= 0 || t.knowsRecharge() || s.blocksInstantRecovery(now) {
		return nil
	}
	s.restoreManaByLevel(t, w.heal, w.magicLevel)
	return s.send(s.mana())
}
