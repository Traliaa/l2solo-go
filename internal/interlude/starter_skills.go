// CT0 0.1.27 Formulas.calcBlowSuccess, calcBlowDamage and Heal.
// Skill parameters come from the selected rank in the operator pack.
package interlude

import "math"

func (w *attackSkill) directMysticAttack() bool {
	return w != nil && (w.id == 1177 || w.id == 1147 || w.id == 1090 || w.id == 70)
}

func (h impact) capturedPlayerHeal() bool {
	return h.servitorID == 0 && h.spell != nil && (h.spell.id == 1011 || h.spell.id == 1015 || h.spell.id == 262) && h.spell.heal > 0
}

// MagicUseTask owns its target independently of the player's selection.
func (s *play) keepsCastTarget() bool {
	if len(s.pending) != 1 {
		return false
	}
	h := s.pending[0]
	return h.spell != nil && trackedFighterSelf(h.spell.id) || s.castingStarterStrike() || h.capturedPlayerHeal() || h.target != nil && h.spell != nil && (h.spell.directMysticAttack() || wizardBolt(h.spell.id) || h.spell.id == 223)
}

func starterAttack(id int32) bool {
	switch id {
	case 1012, 42, 254, 3, 16, 29, 56, 70, 1090, 1147, 1177:
		return true
	}
	return recoverySkill(id) || greaterHeal(id) || restorative(id) || hostileMagic(id)
}
func restorative(id int32) bool {
	return id == 45 || id == 262 || id == 1218 || id == 58 || id == 1011 || id == 1015 || id == 1027
}
func (w *attackSkill) selfOnly() bool {
	switch w.id {
	case 45, 58, 77, 91, 438, 1007, 1027, 1219, 1402:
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

func (q *shieldInbox) takeHealing() (float64, int32, int32) {
	hp, cure, bleed, _ := q.takeWitnessHealing()
	return hp, cure, bleed
}

func (q *shieldInbox) takeWitnessHealing() (float64, int32, int32, *witnessCast) {
	q.mu.Lock()
	defer q.mu.Unlock()
	hp := q.healing
	q.healing = 0
	cure := q.cure
	q.cure = 0
	bleed := q.bleed
	q.bleed = 0
	cast := q.witness
	q.witness = nil
	if q.witnessAmount != hp {
		cast = nil
	}
	return hp, cure, bleed, cast
}
func (w *attackSkill) restoration(magic, shot float64) float64 {
	mul, bonus := 2.0, 0.0
	if shot == 4 {
		mul = 4
	}
	if shot > 1 && w.id != 45 && w.id != 58 && w.id != 262 {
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
	if partyHeal(w.id) && h.launch {
		return s.launchPartyHeal(h)
	}
	if h.servitorID != 0 && directServitorRecovery(w.id) {
		if s.target != h.servitorID || !s.liveRecoveryPet(h.servitorID, h.at) {
			return cancel()
		}
		if s.pet.servitor() {
			return s.servitorImpact(h, h.at)
		}
	}
	t, _, _ := s.attributes()
	amount := 0.0
	if w.heal > 0 && w.id != 1013 {
		amount = w.restoration(t.magic, h.shot)
	}
	if h.servitorID != 0 && directServitorRecovery(w.id) {
		return s.directCollarHeal(h, amount)
	}
	petUpdated := false
	target := id
	if a := h.recipient.actor; a != nil {
		a.shields.mu.Lock()
		if s.writes != nil && s.writes.solo != nil {
			if r := s.actor.roster(); r == nil || a.roster() != r {
				a.shields.mu.Unlock()
				return cancel()
			}
		}
		if s.shieldImpactView(h) == nil {
			a.shields.mu.Unlock()
			return cancel()
		}
		switch w.id {
		case 1013:
			d := shieldDelivery{recharge: w}
			if len(a.shields.pending) < 8 {
				d.witness = h.witness
			}
			a.shields.pending = append(a.shields.pending, d)
		case 1217:
			s.queueGreater(&a.shields, h, amount)
		default:
			a.shields.healing += amount
		}
		if w.id != 1013 {
			a.shields.noteWitness(h.witness, amount)
		}
		if w.id == 1020 {
			a.shields.bleed = max(a.shields.bleed, w.cure)
		}
		a.shields.cure = max(a.shields.cure, w.cure)
		a.shields.mu.Unlock()
		target = a.id
	} else {
		if w.id == 1013 {
			return cancel()
		}
		if partyHeal(w.id) {
			var err error
			petUpdated, err = s.deliverPartyPets(h, amount)
			if err != nil {
				return err
			}
			for _, peer := range h.allies {
				q := &peer.actor.shields
				q.mu.Lock()
				if s.chantPeer(peer, w) != nil {
					if w.id == 1219 {
						s.queueGreater(q, h, amount)
					} else {
						q.healing += amount
					}
					q.noteWitness(h.witness, amount)
				}
				q.mu.Unlock()
			}
		}
		if !s.blocksInstantRecovery(h.at) {
			s.health = s.recoverHP(t.hp, s.healAmount(amount))
		}
		if greaterHeal(w.id) {
			s.applyModifier(h.at, w.greaterEffect(h.at))
		}
		cleared := s.curePoison(w.cure)
		if w.id == 1020 && s.cureSlot("BLEEDING", w.cure) || cleared {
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
	if petUpdated {
		if err := s.send(s.recoveryInfo()); err != nil {
			return err
		}
	}
	if w.id == 1402 {
		return s.send(s.vitals())
	}
	if greaterHeal(w.id) && target == id {
		if w.id == 1217 && !h.announced {
			return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, id), s.vitals(), s.effects(h.at))
		}
		return s.send(s.vitals(), s.effects(h.at))
	}
	if h.announced {
		return s.send(s.vitals())
	}
	return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, target), s.vitals())
}
func (s *play) curePoison(rank int32) bool { return s.cureSlot("POISON", rank) }
func (s *play) cureSlot(group string, rank int32) bool {
	if rank <= 0 {
		return false
	}
	for id, v := range s.boosts {
		if v.group == group && v.priority <= rank {
			delete(s.boosts, id)
			return true
		}
	}
	return false
}
