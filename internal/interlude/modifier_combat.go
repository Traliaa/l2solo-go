// CT0 EffectList, Formulas.calcEffectChance, Skill and PlayerConfig. See NOTICE.
package interlude

import (
	"math"
	"time"
)

// Ordinary starter monsters have no elemental or trait modifier, immunity,
// vulnerability or bonus abnormal resistance for this MEN-based curse.
func (w *attackSkill) weaknessChance(d *npcData, mods *statMods, magic, shot float64) float64 {
	def := math.Trunc(d.Stats.Defence.Magic) * factor(&mods.men, d.Stats.Men) * float64(d.Level+89) / 100
	if def <= 0 {
		return 0
	}
	rate := (float64(w.magicLevel-d.Level+3)*float64(w.levelBonus) + float64(w.activation) + 30 - float64(d.Stats.Men)) * math.Sqrt(magic*shot) * 11 / def
	return max(10, min(90, rate))
}

func (n *npc) weaken(now time.Time, m attackModifier) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || now.Before(n.weakUntil) && m.priority < n.weakness.priority {
		return
	}
	n.weakness = m
	n.weakUntil = now.Add(m.duration)
}

// Called under n.mu at the start of the swing. Hits already in flight retain
// their announced damage. Resetting battle on respawn also clears weakness.
func (n *npc) attackPower(power float64, now time.Time) float64 {
	if now.Before(n.weakUntil) {
		return power * n.weakness.factor
	}
	return power
}

func (w *attackSkill) selfBuff() bool {
	return w.modifier != nil && (w.id == 1010 || w.id == 1040 || w.id == 1068)
}

func (s *play) canCastModifier(now time.Time, t template, w *attackSkill) bool {
	return s.actor != nil && s.health > 0 && len(s.pending) == 0 && !now.Before(s.ready) &&
		!now.Before(s.skillReuse[w.id]) && t.mSpeed > 0 && s.mp >= w.initial && s.mp-w.initial >= w.cost
}

func (s *play) castModifier(now time.Time, n *npc, t template, w *attackSkill) error {
	if !s.canCastModifier(now, t, w) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	c := s.selected
	id, to := c.ObjectID, position(c)
	if n != nil {
		id, to = n.id, n.location()
	}
	hit, shot := s.magicCharge(int32(float64(w.hit) * 333 / float64(t.mSpeed)))
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	s.startReuse(w.id, now, reuse)
	s.mp -= w.initial
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.pending = []impact{{target: n, at: s.ready, spell: w, shot: shot}}
	return s.send(packet{0x48}.ints(c.ObjectID, id, w.id, w.rank, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, to.x, to.y, to.z), s.mana())
}

func (s *play) modifierImpact(now time.Time, h impact, roll int) error {
	w := h.spell
	c := s.selected
	cancel := func() error { return s.send(packet{0x49}.ints(c.ObjectID)) }
	if s.actor == nil || s.health <= 0 || s.mp < w.cost {
		return cancel()
	}
	n := h.target
	id := c.ObjectID
	t, _, _ := s.attributes()
	if w.id == 1164 {
		if n == nil || n != s.visible[s.target] || n.health(now, 0) == 0 {
			return cancel()
		}
		to := n.location()
		if distance3(position(c), to) > float64(w.escape)+t.radius[c.Sex] || s.game.geo == nil || !s.game.geo.canSeeTarget(position(c), to) {
			return cancel()
		}
		id = n.id
	} else if s.target != id || !w.selfBuff() || n != nil {
		return cancel()
	}
	s.mp -= w.cost
	if h.shot > 1 {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	out := []packet{packet{0x76}.ints(c.ObjectID, w.id, w.rank, 1, id), s.mana()}
	m := w.modifier
	if n != nil {
		if float64(roll) < w.weaknessChance(n.data, s.game.mods, t.magic, h.shot) {
			n.weaken(now, *m)
		}
	} else {
		if s.boosts == nil {
			s.boosts = map[int32]herbEffect{}
		}
		// CT0 EffectList replaces ordinary buffs of equal or lower abnormal level.
		for key, old := range s.boosts {
			if key != w.id && (m.group == "" || old.group != m.group) {
				continue
			}
			if now.Before(old.until) && old.priority > m.priority {
				return s.send(out...)
			}
			delete(s.boosts, key)
		}

		s.boosts[w.id] = herbEffect{group: m.group, id: w.id, level: w.rank, priority: m.priority, stat: modifierStat(w.id), amount: m.factor, until: now.Add(m.duration)}
		out = append(out, s.effects(now), s.info())
	}
	return s.send(out...)
}
