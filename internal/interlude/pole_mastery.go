package interlude

import (
	"math"
	"time"
)

func (s *play) poleHostile(n *npc) bool {
	return n.monster() && !n.castleTower && (!n.castleGuard || s.guardHostile(n)) && (n.dwarfOwner == 0 || s.actor != nil && n.dwarfOwner == s.actor.id)
}

// Creature.doAttackHitByPole schedules the primary hit before entering the
// loop. Only the extra targets consume the counter. The angle comparison
// uses absolute degrees, including at the 0/360 seam.
func (s *play) poleTargets(primary *npc, t template, weapon itemDef, now time.Time) []*npc {
	limit := 1 + weapon.poleExtra + t.pass.poleBonus
	if limit <= 1 || now.Before(s.boosts[317].until) {
		return nil
	}
	from := position(s.selected)
	heading := float64(s.selected.Heading) / 182.044444444
	var extra []*npc
	for _, n := range s.visible {
		if n == nil || n == primary || !s.poleHostile(n) {
			continue
		}
		to := n.location()
		if distance3(from, to) > float64(t.reach) || math.Abs(combatDirection(from, to)-heading) > float64(weapon.poleAngle) || n.health(now, 0) <= 0 {
			continue
		}
		extra = append(extra, n)
		if len(extra) >= int(limit) {
			break
		}
	}
	return extra
}
