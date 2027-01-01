package interlude

import (
	"fmt"
	"strings"
	"time"
)

// Q00999 is local to the starter area. Never travel back across the world
// to chase a missing helper or divert the party to a distant gremlin.
func (s *play) nearbyTutorial(m *courseMap, now time.Time) *courseTrip {
	if !m.racial || s.qaPilot || !s.worldBot || s.localMapBot || s.game.server.ID != 1 || s.game.tutorial == nil || s.quest.Stage >= 4 || !strings.HasPrefix(s.user, "w1_starter_") || !s.ownsCharacter() || s.activeSlot != 0 || s.game.geo == nil {
		return nil
	}
	tpl := s.base()
	if tpl.level >= 10 {
		return nil
	}
	if _, ok := starter(tpl.class); !ok {
		return nil
	}
	from := position(s.selected)
	step := courseStep{}
	if s.quest.Stage == 0 || s.quest.Stage == 3 || s.count(6353) > 0 {
		for _, v := range lessons {
			if v.race == tpl.race && (v.race != 0 || (v.helper == 30009) == (tpl.class == 0)) {
				step.npc = v.helper
				if s.quest.Stage == 3 {
					if s.count(v.letter) == 0 {
						return nil
					}
					step.npc = v.master
					step.commands = []string{fmt.Sprintf("Script Q00999_T0Tutorial %d_02", v.master)}
				}
				break
			}
		}
		if step.npc == 0 {
			return nil
		}
	} else {
		step.mobs = []int32{18342, 20001}
	}
	// Scope the search to visible targets. The normal course machinery
	// still validates the NPC, enemy ownership and line of sight at use.
	var best *npc
	bestDist := 0.
	for _, n := range s.visible {
		if n == nil || n.data == nil {
			continue
		}
		to := n.location()
		d := distance3(from, to)
		if best != nil && (d > bestDist || d == bestDist && n.id >= best.id) {
			continue
		}
		if step.npc != 0 {
			// The ordinary Orc spawn is just outside the planner's 220-unit
			// interaction radius. Allow a short verified walk, never remote talk.
			if n.data.ID != step.npc || n.monster() || d > 300 || !s.game.geo.canSeeTarget(from, to) ||
				d > 220 && !s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
				continue
			}
		} else {
			if (n.data.ID != 18342 && n.data.ID != 20001) || !n.monster() || n.raid != nil || n.health(now, 0) <= 0 || !s.qaDirectMob(n, from, to) {
				continue
			}
			n.mu.Lock()
			enemy := n.enemy()
			n.mu.Unlock()
			if enemy != nil && enemy != s.actor {
				continue
			}
		}
		best, bestDist = n, d
	}
	if best == nil {
		return nil
	}
	return &courseTrip{actor: s, step: step, target: best, until: now.Add(time.Minute)}
}
