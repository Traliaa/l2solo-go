package interlude

import (
	"fmt"
	"time"
)

func restorationForce(id int32) int32 {
	switch id {
	case 1426:
		return 2
	case 1428:
		return 3
	}
	return 0
}

func (d skillDefinition) bindRestoration(w *attackSkill, p map[*int32]string) error {
	target, area, effect, power := "CLAN", "900", "HealPercent", "100"
	if d.ID == 1428 {
		target, area, effect, power = "PARTY", "1000", "ManaHealByLevel", "1500"
	}
	if d.TargetKind != target || d.AreaRange != area || w.rank != 1 || d.Mode != "A1" || d.MagicKind != "1" || d.BlockedOlympiad != "true" || d.StaticReuse != "true" || d.Conditions.Player.Active != fmt.Sprint("5105,", restorationForce(d.ID)) || d.Reagent != "8876" || d.ReagentCount != "1" || len(d.Effects) != 1 || d.Effects[0].Name != effect || d.Effects[0].Power != power {
		return fmt.Errorf("unexpected CT0 restoration %d", d.ID)
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	p[&w.area], p[&w.consumeID], p[&w.consumeCount] = area, d.Reagent, d.ReagentCount
	return nil
}

func (s *play) restoreChant(id int32, now time.Time) {
	if s.health <= 0 {
		return
	}
	t, _, _ := s.attributes()
	switch id {
	case 1425, 1409:
		s.cleanse(now)
	case 1426:
		s.health = s.recoverHP(t.hp, t.hp)
	case 1428:
		if !s.blocksInstantRecovery(now) {
			s.restoreManaByLevel(t, 1500, 80)
		}
	}
}

// CT0 ManaHealByLevel applies the recipient's bonus before the level penalty.
func (s *play) restoreManaByLevel(t template, amount float64, magicLevel int32) {
	mp := float64(s.mp) + s.mpPart
	if mp < t.mp {
		s.setMana(mp + min(t.mp-mp, max(0, manaByLevel(amount+t.pass.manaCharge, t.level, magicLevel))))
	}
}
