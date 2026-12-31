package interlude

import (
	"fmt"
	"time"
)

func (d skillDefinition) bindMedusa(w *attackSkill, p map[*int32]string) error {
	if w.rank != 1 || d.Mode != "A2" || d.Group != "TURN_STONE" || d.Priority != "1" || d.Lifetime != "30" || d.Conditions.Using.Kind != "DUAL" || d.Property != "MEN" || d.AffectLimit != "10-10" || d.AreaRange != "150" || d.Debuff != "true" || d.Element != "3" || len(d.Effects) != 1 || d.Effects[0].Name != "Petrification" {
		return fmt.Errorf("unexpected CT0 Medusa")
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	w.element = 3
	w.weapons = []string{"DUAL"}
	w.curse = &npcCurse{group: d.Group, priority: 1, life: 30 * time.Second}
	p[&w.escape], p[&w.activation], p[&w.levelBonus], p[&w.elementPower] = d.AreaRange, d.Activation, d.LevelBonus, d.ElementPower
	return nil
}
func (n *npc) stone(now time.Time) bool {
	return n.tombFrozen > now.UnixMilli() && n.tombFrozen != 0 || now.Before(n.curses["TURN_STONE"].until)
}
func (s *play) medusaPeer(h impact, t template, now time.Time, roll func(int) int) {
	w := h.spell
	p := s.vengeanceTarget(w)
	if p.actor == nil || p.actor != h.recipient.actor || p.view.seat != h.recipient.view.seat {
		return
	}
	landed, reflected := w.strikeDebuff(p.view, t, roll)
	if !landed {
		return
	}
	if reflected {
		if !s.invincible(now) && s.applyModifier(now, w.dotEffect(now)) {
			s.interruptCombat()
		}
		return
	}
	anim := packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, p.actor.id)
	select {
	case p.view.seat.hits <- matchHit{debuff: w, animation: anim}:
	default:
	}
}
func (d skillDefinition) bindTouchDeath(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 Touch of Death")
	if w.rank != 1 || d.Mode != "A2" || d.Group != "TOUCH_OF_DEATH" || d.TargetKind != "ONE" || d.Property != "CON" || d.Priority != "1" || d.Lifetime != "120" || d.Trait != "DEATH" || d.Conditions.Player.HP != "75" || d.HPConsume != "1004" || d.Debuff != "true" || len(d.Effects) != 3 {
		return bad
	}
	a, b, c := d.Effects[0], d.Effects[1], d.Effects[2]
	if a.Name != "Debuff" || len(a.Mul) != 2 || a.Mul[0].Stat != "maxCp" || a.Mul[0].Raw != "0.1" || a.Mul[1].Stat != "healEffect" || a.Mul[1].Raw != "0.7" || a.Add.Stat != "debuffVuln" || a.Add.Value != "30" || b.Name != "DispelByCategory" || b.Slot != "buff" || b.Max != "5" || b.Rate != "25" || c.Name != "CpDamPercent" || c.Power != "90" {
		return bad
	}
	delete(p, &w.cost)
	delete(p, &w.power)
	w.curse = &npcCurse{group: d.Group, priority: 1, life: 120 * time.Second, con: true}
	w.trait = d.Trait
	w.follow = true
	p[&w.hpCost], p[&w.escape], p[&w.activation], p[&w.levelBonus], p[&w.hate] = d.HPConsume, d.RawEffectRange, d.Activation, d.LevelBonus, d.EffectPoints
	return nil
}
func (s *play) touchDeath(w *attackSkill, now time.Time, roll func(int32) int32) error {
	s.dispelArea(areaImpact{spell: w, at: now}, roll)
	damage := int32(int64(s.matchCP) * 90 / 100)
	t, _, _ := s.attributes()
	s.matchCP -= damage
	out := []packet{s.effects(now), s.info(), s.vitals()}
	if s.interruptMonsterBlow(now, float64(damage), t, roll) {
		out = append(out, packet{0x49}.ints(s.actor.id))
	}
	return s.send(out...)
}
