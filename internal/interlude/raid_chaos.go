// CT0 AttackableThinkTaskManager, AttackableAI.thinkAttack and targetReconsider.
package interlude

import (
	"slices"
	"time"
)

type raidChaos struct {
	next   time.Time
	choice *participant
	ticks  int
}

// Caller holds npc.mu. Passive raids consider living attackers only. The
// next AI think starts from most hated again, without rewriting hate values.
func (n *npc) reconsiderRaid(top *participant, now time.Time, roll func(int32) int32) *participant {
	c := &n.chaos
	if now.Before(c.next) {
		if c.choice != nil && c.choice.here.Load() != nil {
			if _, ok := n.hate[c.choice]; ok {
				return c.choice
			}
		}
		return top
	}
	c.next = now.Add(time.Second)
	c.choice = nil
	if n.magic != nil && n.magic.target != nil || n.maxHP <= 0 {
		return top
	}
	c.ticks++
	if c.ticks <= 30 {
		return top
	}
	scale := 200.0
	if n == n.raid.boss && len(n.raid.guards) == 0 {
		scale = 100
	}
	if float64(roll(100)) > 100-float64(n.hp)*scale/float64(n.maxHP) {
		return top
	}
	var choices []*participant
	for a := range n.hate {
		if a.here.Load() != nil {
			choices = append(choices, a)
		}
	}
	if len(choices) == 0 {
		return top
	}
	slices.SortFunc(choices, func(a, b *participant) int { return int(a.id) - int(b.id) })
	c.choice = choices[roll(int32(len(choices)))]
	c.ticks = 0
	return c.choice
}
