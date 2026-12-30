package interlude

import (
	"fmt"
	"time"
)

func chargeDefence(id int32) bool { return id >= 441 && id <= 443 }
func requiredForce(id int32) int32 {
	if id == 1427 || id == 1425 {
		return 2
	}
	return restorationForce(id)
}
func (s *play) invincible(now time.Time) bool {
	return invulnerableEffects(s.boosts, now)
}
func invulnerableEffects(effects map[int32]herbEffect, now time.Time) bool {
	for _, id := range [...]int32{367, 442, 443, 1427} {
		if now.Before(effects[id].until) {
			return true
		}
	}
	return false
}
func (d skillDefinition) bindChargeDefence(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected charge defence %d", d.ID)
	if w.rank != 1 || d.Mode != "A2" || d.TargetKind != "SELF" || d.MagicKind != "" || d.Priority != "1" || len(d.Effects) == 0 {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	p[&w.energySpend] = d.ChargeConsume
	w.modifier = &attackModifier{duration: 10 * time.Second, group: d.Group, priority: 1, factor: 1}
	if d.ID == 441 {
		if d.RawCost != "" || d.Wake != "true" || d.Lifetime != "60" || d.Group != "FORCE_MEDITATION" || d.ChargeConsume != "3" || d.Conditions.Player.Charges != "3" || len(d.Effects) != 3 {
			return bad
		}
		a, h, m := d.Effects[0], d.Effects[1], d.Effects[2]
		if a.Name != "Paralyze" || len(a.Mul) != 1 || a.Mul[0].Stat != "pDef" || a.Mul[0].Raw != "0.2" || h.Name != "HealOverTime" || h.Ticks != 3 || h.Power != "100" || m.Name != "ManaHealOverTime" || m.Ticks != 3 || m.Power != "30" {
			return bad
		}
		delete(p, &w.cost)
		w.modifier.duration = time.Minute
		return nil
	}
	k, n := "DUAL", "5"
	if d.ID == 443 {
		k, n = "DUALFIST", "4"
	}
	if d.ChargeConsume != n || d.Conditions.And.Player.Charges != n || d.Conditions.And.Using.Kind != k || d.Group != "INVINCIBILITY" || d.Lifetime != "10" || len(d.Effects) != 1 || d.Effects[0].Name != "Invincible" {
		return bad
	}
	return nil
}
func (d skillDefinition) bindFlames(w *attackSkill, p map[*int32]string) error {
	if d.Mode != "A2" || d.TargetKind != "PARTY_CLAN" || d.MagicKind != "1" || d.Priority != "1" || d.Group != "INVINCIBILITY" || d.Lifetime != "30" || d.AreaRange != "900" || w.rank != 1 || d.BlockedOlympiad != "true" || d.StaticReuse != "true" || d.Conditions.Player.Active != "5105,2" || d.Reagent != "8876" || d.ReagentCount != "1" || len(d.Effects) != 1 || d.Effects[0].Name != "Invincible" {
		return fmt.Errorf("unexpected CT0 flames %d", d.ID)
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	p[&w.area], p[&w.initial], p[&w.consumeID], p[&w.consumeCount] = d.AreaRange, d.RawInitial, d.Reagent, d.ReagentCount
	w.modifier = &attackModifier{duration: 30 * time.Second, group: d.Group, priority: 1, factor: 1}
	return nil
}
func (s *play) meditationTick(now time.Time) {
	h := s.boosts[441]
	if h.period <= 0 || h.next.IsZero() || now.Before(h.next) || s.health <= 0 {
		return
	}
	t, _, _ := s.attributes()
	interval := float64(float32(h.period.Milliseconds()) / 1000)
	for !h.next.After(now) && h.next.Before(h.until) {
		s.health = s.recoverHP(t.hp, 100*interval)
		if mp := float64(s.mp) + s.mpPart; mp < t.mp {
			s.setMana(min(t.mp, mp+30*interval))
		}
		h.next = h.next.Add(h.period)
	}
	s.boosts[441] = h
}
