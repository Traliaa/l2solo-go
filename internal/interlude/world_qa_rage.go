package interlude

import "time"

// The pilot preserves an active PINCH. Prefer defence regardless of lesson
// order, then consider Frenzy if Guts is unavailable and the weapon benefits.
func (s *play) qaOrcSpirit(now time.Time, n *npc, t template) int32 {
	if !s.qaPilot || (t.class != 45 && t.class != 46) || s.actor == nil || s.health <= 0 ||
		!finitePositive(t.hp) || !finitePositive(t.mp) || t.pSpeed <= 0 || len(s.pending) > 0 || s.physicalMuted(now) || now.Before(s.ready) ||
		n == nil || n.data == nil || !huntSpawn(n) || s.visible[n.id] != n {
		return 0
	}
	low := s.health*100 <= 30*t.hp
	n.mu.Lock()
	alive := n.hp > 0 && !n.resolving
	n.mu.Unlock()
	if !alive {
		return 0
	}
	if !low {
		if s.qaLionheartReady(now, n, t) {
			return 287
		}
		if s.health < .55*t.hp {
			return 0
		}
	}
	var fallback int32
	for _, d := range t.skills {
		if !orcSpiritRank(t.class, d) || low != (d.ID != 94) || t.level < d.Attack.magicLevel || now.Before(s.skillReuse[d.ID]) {
			continue
		}
		w := t.castDefinition(d).Attack
		if float64(s.mp-w.cost) < t.mp*.25 {
			continue
		}
		for _, b := range s.boosts {
			if b.group == w.modifier.group && now.Before(b.until) && (low || b.priority >= w.rank) {
				return 0
			}
		}
		if d.ID == 139 {
			return d.ID
		}
		// No weapon is required to cast. Do not spend pilot MP for no attack gain.
		stats, _, _ := s.bag().attributes(t)
		stats.boosts = map[int32]herbEffect{d.ID: w.buff(now)}
		if stats.spiritStats().attack > 1 {
			fallback = d.ID
		}
	}
	return fallback
}
