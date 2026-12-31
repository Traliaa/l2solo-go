package interlude

import (
	"os"
	"time"
)

// HuntModel.action / reward / update / value / cost. Only this roster's
// own encounters contribute. No global prior, exploration noise or disk.
type raidModel struct {
	roster  *partyRoster
	roles   [3]*participant
	rows    [21]raidEstimate
	action  int
	started time.Time
	hp, mp  float64
	xp      [3]int64
}

type raidEstimate struct {
	n    int
	mean float64
}

func raidAction(delta int32, distance float64) int {
	key := int(max(-3, min(3, delta))+3) * 3
	switch {
	case distance <= 500:
		return key
	case distance <= 950:
		return key + 1
	default:
		return key + 2
	}
}

func raidReward(dead bool, seconds, hp, mp, xp float64) float64 {
	if dead {
		return -1
	}
	value := (.72+.28*max(0, min(2, xp)))*12/(8+max(0, seconds)) - .85*max(0, hp) - .35*max(0, mp)
	return max(-.85, min(1, value))
}

func (e *raidEstimate) update(value float64) {
	e.n = min(32, e.n+1)
	e.mean += (value - e.mean) / float64(e.n)
}

func (e raidEstimate) cost(distance float64) float64 {
	value := e.mean * float64(e.n) / float64(e.n+6)
	return distance - max(-430, min(430, 620*value))
}

func (t *huntingParty) allowRaidModel() bool {
	r := &t.raid
	if os.Getenv("L2SOLO_BARTZ_RAID_MODEL") != "1" || r.mass != nil || r.plan != nil || r.coalition != nil || r.regroup != nil || r.travel != nil || !t.bartzRaidEnabled() {
		return false
	}
	for _, s := range t.members {
		if !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsSessionCharacter() || !s.actor.mapBot || s.actor.looters.Load() != nil {
			return false
		}
	}
	return true
}

func (r *bartzRaid) modelRoles() [3]*participant {
	return [3]*participant{r.tank.actor, r.medic.actor, r.damage.actor}
}

func (m *raidModel) matches(r *bartzRaid) bool {
	return m.roster == r.roster && m.roles == r.modelRoles()
}

func (r *bartzRaid) modelXP() [3]int64 {
	var xp [3]int64
	for i, s := range [3]*play{r.tank, r.medic, r.damage} {
		_, xp[i] = s.qaLevelXP()
	}
	return xp
}

func (r *bartzRaid) modelVitals() (float64, float64, bool) {
	var hp, mp float64
	dead := false
	for _, s := range [3]*play{r.tank, r.medic, r.damage} {
		b := s.base()
		hp += s.health / max(1, b.hp)
		mp += float64(s.mp) / max(1, b.mp)
		dead = dead || s.health <= 0
	}
	return hp / 3, mp / 3, dead
}

func (m *raidModel) start(now time.Time, key int, r *bartzRaid) {
	m.action, m.started, m.xp = key, now, r.modelXP()
	m.hp, m.mp, _ = r.modelVitals()
}

// Dead NPCs normally report free in status(). Check the actual contributors
// under the encounter lock before attributing a result to these three bots.
func (m *raidModel) fought(n *npc, dead bool) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.resolving || n.rights.channel != nil || !dead && (n.hp > 0 || !n.raid.down.Load() || n.revive.IsZero()) {
		return false
	}
	own := false
	for a, d := range n.damage {
		if d <= 0 {
			continue
		}
		if a != m.roles[0] && a != m.roles[1] && a != m.roles[2] {
			return false
		}
		own = true
	}
	return own
}

func (t *huntingParty) finishRaidModel(now time.Time) *raidModel {
	r := &t.raid
	m := r.model
	if m == nil || !t.allowRaidModel() || !m.matches(r) {
		return nil
	}
	for _, s := range t.members {
		if s.actor.roster() != m.roster || s != r.tank && s != r.medic && s != r.damage {
			return nil
		}
	}
	if t.focus != r.boss || t.trip != nil || now.Before(m.started) || !now.Before(r.deadline) || r.target == nil {
		return m
	}
	hp, mp, dead := r.modelVitals()
	if !dead && r.target != r.boss || !m.fought(r.target, dead) {
		return m
	}
	var gain float64
	if !dead {
		for i, xp := range r.modelXP() {
			if xp < m.xp[i] {
				return m
			}
			gain += float64(xp - m.xp[i])
		}
		if gain <= 0 {
			return m
		}
		gain /= max(1, float64(r.boss.data.Reward.XP))
	}
	m.rows[m.action].update(raidReward(dead, now.Sub(m.started).Seconds(), m.hp-hp, m.mp-mp, gain))
	return m
}
