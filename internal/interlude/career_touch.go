package interlude

import (
	"fmt"
	"time"
)

func (d skillDefinition) bindTouchLife(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 Touch of Life")
	if d.spirit == nil || w.rank != 1 || d.Mode != "A2" || d.MagicKind != "" || d.TargetKind != "ONE" || d.HPConsume != "1215" || d.RawCost != "" || d.Group != "TOUCH_OF_LIFE" || d.Lifetime != "120" || d.Priority != "1" || len(d.Effects) != 3 {
		return bad
	}
	x, h, i := d.spirit, d.Effects[1], d.Effects[2]
	if d.Effects[0].Name != "Buff" || len(x.Sub) != 2 || x.Sub[0].Stat != "cancelVuln" || x.Sub[0].Raw != "60" || x.Sub[1].Stat != "debuffVuln" || x.Sub[1].Raw != "30" || len(x.Mul) != 1 || x.Mul[0].Stat != "healEffect" || x.Mul[0].Raw != "1.3" || h.Name != "HealOverTime" || h.Ticks != 5 || h.Power != "50" || i.Name != "HealPercent" || i.Power != "50" {
		return bad
	}
	delete(p, &w.cost)
	delete(p, &w.power)
	p[&w.hpCost], p[&w.escape] = d.HPConsume, d.RawEffectRange
	w.modifier = &attackModifier{duration: 120 * time.Second, priority: 1, group: d.Group, factor: 1}
	return nil
}
func (s *play) touchLifeTick(now time.Time) {
	h := s.boosts[341]
	if h.period <= 0 || h.next.IsZero() || now.Before(h.next) || s.health <= 0 {
		return
	}
	t, _, _ := s.attributes()
	for !h.next.After(now) && h.next.Before(h.until) {
		s.health = s.recoverHP(t.hp, 50*float64(float32(h.period.Milliseconds())/1000))
		h.next = h.next.Add(h.period)
	}
	s.boosts[341] = h
}
