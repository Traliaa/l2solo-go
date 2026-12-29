// CT0 0.1.27 Formulas.calcBlowSuccess, calcBlowDamage and Heal.
// Skill parameters come from the selected rank in the operator pack.
package interlude

import "math"

func starterAttack(id int32) bool {
	switch id {
	case 1012, 42, 254, 3, 16, 29, 56, 70, 1090, 1147, 1177:
		return true
	}
	return restorative(id) || hostileMagic(id)
}
func restorative(id int32) bool {
	return id == 262 || id == 1218 || id == 58 || id == 1011 || id == 1015 || id == 1027
}
func (w *attackSkill) selfOnly() bool {
	switch w.id {
	case 58, 77, 91, 438, 1007, 1027:
		return true
	}
	return false
}
func blowRate(w *attackSkill, dex, pos float64) float64 {
	side := 1.0
	switch pos {
	case 1.1:
		side = 1.5
	case 1.2:
		side = 2
	}
	return w.blow * dex * side
}
func (t template) mortalBlow(w *attackSkill, attack, dex, pos, def, spread float64, charged bool, roll int, critAdd float64) int32 {
	if def <= 0 || float64(roll) >= blowRate(w, dex, pos) {
		return 0
	}
	if charged {
		attack *= 1.458
	}
	return int32(max(1, (77*(float64(w.power)+attack)/def*pos*t.blowPosition(pos)+critAdd*6.1*77/def)*spread))
}

func (q *shieldInbox) takeHealing() (float64, int32) {
	q.mu.Lock()
	defer q.mu.Unlock()
	hp := q.healing
	q.healing = 0
	cure := q.cure
	q.cure = 0
	return hp, cure
}
func (w *attackSkill) restoration(magic, shot float64) float64 {
	mul, bonus := 2.0, 0.0
	if shot == 4 {
		mul = 4
	}
	if shot > 1 && w.id != 58 && w.id != 262 {
		bonus = float64(w.healShotCost)
		if w.healShotCost == 0 {
			bonus = float64(w.cost)
		}
		if shot == 4 {
			bonus *= 2.4
		}
	}
	return w.heal + bonus + math.Sqrt(magic*mul)
}
func (s *play) finishRestoration(h impact) error {
	w := h.spell
	id := s.selected.ObjectID
	cancel := func() error { return s.send(packet{0x49}.ints(id)) }
	if s.health <= 0 || s.mp < w.cost {
		return cancel()
	}
	t, _, _ := s.attributes()
	amount := 0.0
	if w.heal > 0 {
		amount = w.restoration(t.magic, h.shot)
	}
	target := id
	if a := h.recipient.actor; a != nil {
		a.shields.mu.Lock()
		if s.writes != nil && s.writes.solo != nil {
			if r := s.actor.roster(); r == nil || a.roster() != r {
				a.shields.mu.Unlock()
				return cancel()
			}
		}
		if s.shieldView(h.recipient, w) == nil {
			a.shields.mu.Unlock()
			return cancel()
		}
		a.shields.healing += amount
		a.shields.cure = max(a.shields.cure, w.cure)
		a.shields.mu.Unlock()
		target = a.id
	} else {
		s.health = s.recoverHP(t.hp, s.healAmount(amount))
		if s.curePoison(w.cure) {
			if err := s.send(s.effects(h.at)); err != nil {
				return err
			}
		}
	}
	s.mp -= w.cost
	if h.shot > 1 {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, target), s.vitals())
}
func (s *play) curePoison(rank int32) bool {
	if rank <= 0 {
		return false
	}
	for id, v := range s.boosts {
		if v.group == "POISON" && v.priority <= rank {
			delete(s.boosts, id)
			return true
		}
	}
	return false
}
