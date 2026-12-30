package interlude

import (
	"fmt"
	"time"
)

func seedSpell(id int32) bool { return id >= 1285 && id <= 1287 }

func (d skillDefinition) bindSeed(w *attackSkill, p map[*int32]string) error {
	i := d.ID - 1285
	if d.Mode != "A2" || d.TargetKind != "ONE" || d.Element != fmt.Sprint(i) || d.MagicKind != "1" || d.Group != "HOLY_ATTACK" || d.Priority != "1" || d.Lifetime != "5" || len(d.Effects) != 2 || d.Effects[0].Name != "Buff" || d.Effects[0].Add.Stat != modifierStat(d.ID) || d.Effects[0].Add.Value != "20" || d.Effects[1].Name != "ElementSeed" || d.Effects[1].Element != [3]string{"FIRE", "WATER", "WIND"}[i] {
		return fmt.Errorf("invalid element seed %d", d.ID)
	}
	delete(p, &w.power)
	p[&w.initial] = d.RawInitial
	p[&w.escape] = d.RawEffectRange
	w.modifier = &attackModifier{group: d.Group, duration: 5 * time.Second, priority: 1, factor: 20}
	return nil
}

// Player.addElementSeed schedules independent removals. Only the two latest
// expiries per element can affect a CT0 condition, even with many helpers.
type seedWindows [3][2]time.Time

func (v *seedWindows) add(id int32, until time.Time) {
	pair := &v[id-1285]
	if until.After(pair[0]) {
		pair[1], pair[0] = pair[0], until
	} else if until.After(pair[1]) {
		pair[1] = until
	}
}
func (v seedWindows) permits(id int32, now time.Time) bool {
	if id == 1288 {
		count := 0
		for _, p := range v {
			if now.Before(p[0]) {
				count++
			}
		}
		return count >= 2
	}
	return id < 1289 || id > 1291 || now.Before(v[id-1289][1])
}
func (s *play) spellAttribute(n *npc, w *attackSkill, now time.Time) float64 {
	// Formulas.calcAttributeBonus uses the strongest active attack element
	// for neutral Energy Bolt. Seed windows track prerequisites, not power.
	if w.id == 1274 && w.element < 0 {
		var power elements
		if b := s.boosts[423]; b.spirit != nil && now.Before(b.until) {
			power[0] = int32(b.amount)
		}
		for i := range int32(3) {
			if b := s.boosts[1285+i]; now.Before(b.until) {
				power[i] += int32(b.amount)
			}
		}
		bolt := *w
		bolt.element, bolt.elementPower = power.attack(w)
		return n.elementBonus(&bolt, now)
	}
	if b := s.boosts[423]; b.spirit != nil && now.Before(b.until) && w.element <= 0 {
		power := *w
		power.element = 0
		power.elementPower += int32(b.amount)
		w = &power
	}
	if w.element >= 0 && w.element < 3 {
		if b, ok := s.boosts[1285+w.element]; ok && now.Before(b.until) {
			powered := *w
			powered.elementPower += int32(b.amount)
			return n.elementBonus(&powered, now)
		}
	}
	return n.elementBonus(w, now)
}
