package interlude

import "time"

// Deflect Arrow is a physical self buff. The bow belongs to the attacker,
// and the knight needs neither a shield nor a specific weapon.
func qaArrowDefinition(t template, d skillDefinition) bool {
	w := d.Attack
	if d.ID != 112 || d.disabled || d.Mode != "A2" || d.TargetKind != "SELF" || d.MagicKind != "" ||
		w == nil || w.id != d.ID || w.rank != d.DisplayLevel || w.rank < 1 || w.rank > 4 ||
		w.initial != 0 || w.cost <= 0 || w.hit <= 0 || w.reuse <= 0 || !finitePositive(t.mp) {
		return false
	}
	switch t.class {
	case 4, 19, 32:
		if w.rank > 2 {
			return false
		}
	case 5, 20, 33:
		if t.level < 40 {
			return false
		}
	default:
		return false
	}
	m := w.modifier
	return t.level >= [...]int32{24, 32, 43, 49}[w.rank-1] && m != nil && m.group == "PD_UP_BOW" &&
		m.priority == w.rank && m.duration == 20*time.Minute && m.factor > 1
}

func (s *play) qaArrowLesson(v skillLearn) bool {
	t := s.base()
	return v.ID == 112 && v.NPC && !v.Auto && len(v.Books) == 0 && v.Level == v.Def.DisplayLevel &&
		qaArrowDefinition(t, v.Def) && float64(v.Def.Attack.cost) <= t.mp*.75
}

func (s *play) qaArrowReady(now time.Time, n *npc, t template) bool {
	if !s.qaPilot || n == nil || n.data == nil || !huntSpawn(n) || s.visible[n.id] != n ||
		s.game.npcWeaponKind(n) != "BOW" || t.pSpeed <= 0 || s.physicalMuted(now) ||
		now.Before(s.skillReuse[112]) || now.Before(s.ready) || len(s.pending) != 0 || s.health <= 0 {
		return false
	}
	for _, d := range t.skills {
		if !qaArrowDefinition(t, d) || float64(s.mp-d.Attack.cost) < t.mp*.25 {
			continue
		}
		for id, b := range s.boosts {
			if (id == d.ID || b.group == d.Attack.modifier.group) && now.Before(b.until) &&
				(b.priority <= 0 || b.priority >= d.DisplayLevel) {
				return false
			}
		}
		n.mu.Lock()
		alive := n.hp > 0 && !n.resolving
		n.mu.Unlock()
		return alive
	}
	return false
}
