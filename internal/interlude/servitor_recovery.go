package interlude

import (
	"fmt"
	"time"
)

func servitorRecovery(id int32) bool { return id == 1126 || id == 1127 }
func servitorTarget(id int32) bool   { return servitorBuff(id) || servitorRecovery(id) }

func (d skillDefinition) bindServitorRecovery(w *attackSkill, p map[*int32]string) error {
	if d.Mode != "A1" || d.TargetKind != "SERVITOR" || d.MagicKind != "1" || d.Reagent != "" || d.Group != "" || d.RawPower != "" || len(d.Effects) != 1 || len(d.SelfEffects) > 0 {
		return fmt.Errorf("unexpected servitor recovery %d", d.ID)
	}
	d.DisplayLevel = w.rank
	amount, err := d.scalar(d.Effects[0].Power)
	if err != nil {
		return err
	}
	delete(p, &w.power)
	p[&w.initial], p[&w.escape] = d.RawInitial, d.RawEffectRange
	w.heal = amount
	return nil
}

// ManaHealByLevel applies the level penalty after the recipient's mana bonus.
func manaByLevel(amount float64, target, magicLevel int32) float64 {
	return amount * float64(max(0, min(10, 15-(target-magicLevel)))) / 10
}

func (s *play) recoverServitor(w *attackSkill, now time.Time, magic, shot float64) {
	if s.blocksServitorRecovery(now) {
		return
	}
	c := &s.companion
	if w.id == 1126 || w.id == 1013 {
		amount := manaByLevel(w.heal, s.pet.template.npc.Level, w.magicLevel)
		c.mp += min(max(0, s.pet.template.stats["org_mp"]-c.mp), int32(amount))
	} else {
		c.hp += min(max(0, s.servitorMaxHP(now)-c.hp), int32(w.restoration(magic, shot)))
	}
}
