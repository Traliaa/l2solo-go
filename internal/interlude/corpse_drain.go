package interlude

import (
	"time"

	"l2solo/internal/interlude/profession"
)

func corpseDrainLesson(class int32, v skillLearn) bool {
	w := v.Def.Attack
	if !v.NPC || v.Auto || v.Cost <= 0 || v.Def.ID != 1151 || v.Def.DisplayLevel != v.Level || w == nil || w.id != 1151 || w.rank != v.Level || w.power <= 0 || !combatBook(v) {
		return false
	}
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	if v.Level <= 2 {
		return firstCombatSkill(class, 1151, v.Level) || v.Level > 0 && firstCombatSkill(int32(profession.Parent(int(class))), 1151, v.Level)
	}
	return (class == 13 || class == 40) && v.Level <= 16
}

// HpByLevel restores a fixed amount, independent of spiritshots and M.Atk.
// The revive timestamp identifies this death even if the spawn object is reused.
func (s *play) castCorpseDrain(now time.Time, t template, n *npc, w *attackSkill) error {
	if n == nil || n.data == nil || !s.ownsCharacter() || !s.canCastModifier(now, t, w) || s.controlled(now, false) || len(s.move.path) != 0 || s.stall != nil || s.managing {
		return s.send(packet{37})
	}
	n.mu.Lock()
	revive := n.revive
	n.mu.Unlock()
	if revive.IsZero() || !s.consumeSameBody(n, position(s.selected), now, int32(s.attackLimit(t, n, w)), false, revive) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	hit, shot := s.magicCharge(int32(float64(w.hit) * 333 / float64(t.mSpeed)))
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	s.startReuse(w.id, w.rank, now, reuse)
	s.mp -= w.initial
	end := now.Add(time.Duration(hit) * time.Millisecond)
	s.ready = end
	cancel := func() error { return s.send(packet{0x49}.ints(s.actor.id), packet{37}) }
	body := func(at time.Time, consume bool) bool {
		return s.target == n.id && s.ownsCharacter() && s.mp >= w.cost && s.consumeSameBody(n, position(s.selected), at, w.escape, consume, revive)
	}
	finish := func(at time.Time) error {
		if !body(at, true) {
			return cancel()
		}
		s.mp -= w.cost
		stats, _, _ := s.attributes()
		before := s.health
		s.health = min(stats.hp, s.health+float64(w.power))
		if shot > 1 {
			if err := s.reload(2); err != nil {
				return err
			}
		}
		return s.send(s.vitals(), packet{0x64}.ints(1066, 1, 1, int32(s.health-before)))
	}
	s.pending = []impact{{at: end.Add(-shieldFlight), support: func(at time.Time) error {
		if !body(at, false) {
			return cancel()
		}
		s.pending = append(s.pending, impact{at: end, support: finish})
		return s.send(packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, n.id))
	}}}
	p, to := position(s.selected), n.location()
	return s.send(packet{0x48}.ints(s.actor.id, n.id, w.id, w.rank, hit, reuse, p.x, p.y, p.z, 0, to.x, to.y, to.z), s.mana())
}
