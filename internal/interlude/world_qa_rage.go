package interlude

import "time"

// Rage has no equipment restriction on casting. Only the pilot checks
// whether the current weapon would benefit enough to accept both penalties.
func (s *play) qaRageReady(now time.Time, n *npc, t template) bool {
	if !s.qaPilot || (t.class != 45 && t.class != 46) || s.actor == nil || s.health <= 0 || s.health < .55*t.hp ||
		!finitePositive(t.mp) || t.pSpeed <= 0 || len(s.pending) > 0 || s.physicalMuted(now) || now.Before(s.ready) || now.Before(s.skillReuse[94]) ||
		n == nil || n.data == nil || !huntSpawn(n) || s.visible[n.id] != n {
		return false
	}
	for _, d := range t.skills {
		if d.ID != 94 || !rageRank(t.class, d) || t.level < d.Attack.magicLevel {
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
		stats, _, _ := s.bag().attributes(t)
		stats.boosts = map[int32]herbEffect{94: w.buff(now)}
		if stats.spiritStats().attack <= 1 {
			return false
		}
		n.mu.Lock()
		alive := n.hp > 0 && !n.resolving
		n.mu.Unlock()
		return alive
	}
	return false
}
