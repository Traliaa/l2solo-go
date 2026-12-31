package interlude

import "time"

// Rage has no equipment restriction on casting. Only the pilot checks
// whether the current weapon would benefit enough to accept both penalties.
func (s *play) qaOrcSpirit(now time.Time, n *npc, t template) int32 {
	id := int32(94)
	if s.health*100 <= 30*t.hp {
		id = 139
	} else if s.health < .55*t.hp {
		return 0
	}
	if !s.qaPilot || (t.class != 45 && t.class != 46) || s.actor == nil || s.health <= 0 ||
		!finitePositive(t.mp) || t.pSpeed <= 0 || len(s.pending) > 0 || s.physicalMuted(now) || now.Before(s.ready) || now.Before(s.skillReuse[id]) ||
		n == nil || n.data == nil || !huntSpawn(n) || s.visible[n.id] != n {
		return 0
	}
	for _, d := range t.skills {
		if d.ID != id || !rageRank(t.class, d) && !gutsRank(t.class, d) || t.level < d.Attack.magicLevel {
			continue
		}
		w := t.castDefinition(d).Attack
		if float64(s.mp-w.cost) < t.mp*.25 {
			return 0
		}
		for _, b := range s.boosts {
			if b.group == w.modifier.group && now.Before(b.until) && b.priority >= w.rank {
				return 0
			}
		}
		if id == 94 {
			stats, _, _ := s.bag().attributes(t)
			stats.boosts = map[int32]herbEffect{94: w.buff(now)}
			if stats.spiritStats().attack <= 1 {
				return 0
			}
		}
		n.mu.Lock()
		alive := n.hp > 0 && !n.resolving
		n.mu.Unlock()
		if alive {
			return id
		}
		return 0
	}
	return 0
}
