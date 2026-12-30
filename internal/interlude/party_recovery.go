package interlude

import (
	"math"
	"time"
)

func directServitorRecovery(id int32) bool {
	return id == 1013 || id == 1020 || id == 1217 || id == 1401
}
func servitorOne(id int32) bool { return secondBoon(id).ranks > 0 || directServitorRecovery(id) }

func petHealOverTime(id int32) bool { return id == 1229 || greaterHeal(id) }

// Chant of Life occupies its own abnormal slot. A late weaker chant
// cannot replace the stronger one, and an identical delivery is inert.
func acceptPetHeal(old, h herbEffect, now time.Time) bool {
	if !petHealOverTime(h.id) || !now.Before(h.until) {
		return false
	}
	return h.id != 1229 || !now.Before(old.until) || h.priority > old.priority || h.priority == old.priority && h.until.After(old.until)
}

type summonHealing struct {
	mana             float64
	cure, magicLevel int32
	id               int32
	amount           float64
	effect           herbEffect
}

func (s *play) healSummon(v summonHealing, now time.Time) bool {
	if !s.recoverableServitor(v.id, now) {
		return false
	}
	c := &s.companion
	if !s.blocksServitorRecovery(now) {
		c.hp += min(max(0, s.servitorMaxHP(now)-c.hp), int32(v.amount))
	}
	if h := v.effect; acceptPetHeal(c.boons[h.id], h, now) {
		if c.boons == nil {
			c.boons = map[int32]herbEffect{}
		}
		if greaterHeal(h.id) {
			delete(c.boons, 1217)
			delete(c.boons, 1219)
		}
		c.boons[h.id] = h
	}
	return true
}

func (s *play) summonHealTick(now time.Time, h herbEffect) bool {
	if h.period <= 0 || h.next.IsZero() || now.Before(h.next) || !s.recoverableServitor(s.pet.id, now) {
		return false
	}
	before := s.companion.hp
	step := int32(h.amount * float64(float32(h.period.Milliseconds())/1000))
	limit := s.servitorMaxHP(now)
	for !h.next.After(now) && h.next.Before(h.until) {
		s.companion.hp += min(max(0, limit-s.companion.hp), step)
		h.next = h.next.Add(h.period)
	}
	s.companion.boons[h.id] = h
	return s.companion.hp != before
}

func (s *play) partyPetOwner(p knownPeer) *peerView {
	if s.actor == nil || p.actor == nil || p.actor.world != &s.game.visibility || s.actor.world != p.actor.world || p.view == nil || p.actor == s.actor || s.actor.match.Load() != nil || p.actor.match.Load() != nil || s.peers[p.actor.id].actor != p.actor {
		return nil
	}
	party := s.actor.roster()
	v := p.actor.view.Load()
	if party == nil || p.actor.roster() != party || v == nil || v.pet.template == nil || v.pet.template.npc == nil || !v.pet.servitor() && (v.pet.template.controlID <= 0 || v.pet.template.controlID == manacles) || v.petDead || v.pet.id == 0 {
		return nil
	}
	return v
}

func (s *play) healRange(w *attackSkill, to point, extra float64, launch bool) bool {
	reach := float64(w.area) + math.Trunc(s.game.classes[s.selected.ClassID].radius[s.selected.Sex])
	d := distance3(position(s.selected), to)
	if launch {
		return d < reach
	}
	return d <= reach+math.Trunc(extra)
}

// Party.getTargetList runs at cast start. At launch filter the captured
// participants and summons; neither late joiners nor replacements may enter.
func (s *play) capturePartyHeal(h *impact, now time.Time) {
	if s.liveRecoveryPet(s.pet.id, now) && s.healRange(h.spell, s.pet.pos, s.pet.template.npc.Radius.Value, false) {
		h.servitorID = s.pet.id
	}
	for _, p := range s.peers {
		if v := s.chantPeer(p, h.spell); v != nil {
			h.allies = append(h.allies, knownPeer{actor: p.actor, view: v})
		}
		if v := s.partyPetOwner(p); v != nil && s.healRange(h.spell, v.pet.pos, v.pet.template.npc.Radius.Value, false) {
			h.healPets = append(h.healPets, knownPeer{actor: p.actor, view: v})
		}
	}
}

func (s *play) launchPartyHeal(h impact) error {
	w := h.spell
	launch := packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, s.actor.id)
	if h.servitorID != 0 && s.liveRecoveryPet(h.servitorID, h.at) && s.healRange(w, s.pet.pos, 0, true) {
		launch = launch.ints(h.servitorID)
	} else {
		h.servitorID = 0
	}
	players := h.allies[:0]
	for _, p := range h.allies {
		if v := s.chantPeer(p, w); v != nil && s.healRange(w, v.point, 0, true) {
			players = append(players, p)
			launch = launch.ints(p.actor.id)
		}
	}
	h.allies = players
	pets := h.healPets[:0]
	for _, p := range h.healPets {
		if v := s.partyPetOwner(p); v != nil && v.pet.id == p.view.pet.id && s.healRange(w, v.pet.pos, 0, true) {
			pets = append(pets, p)
			launch = launch.ints(v.pet.id)
		}
	}
	h.healPets = pets
	le.PutUint32(launch[13:], uint32((len(launch)-17)/4))
	h.launch = false
	h.at = h.at.Add(shieldFlight)
	s.pending = append(s.pending, h)
	return s.send(launch)
}

func (s *play) applyPartyPetHeal(h summonHealing, now time.Time) error {
	ok, err := s.receivePetHeal(h, now)
	if err != nil || !ok {
		return err
	}
	return s.send(s.recoveryInfo())
}

func (s *play) deliverPartyPets(h impact, amount float64) (bool, error) {
	heal := summonHealing{id: h.servitorID, amount: amount}
	if h.spell.id == 1229 {
		heal.effect = h.spell.buff(h.at)
		heal.effect.next = h.at.Add(heal.effect.period)
	} else if h.spell.id == 1219 {
		heal.effect = h.spell.greaterEffect(h.at)
	}
	own, err := s.receivePetHeal(heal, h.at)
	if err != nil {
		return false, err
	}
	for _, p := range h.healPets {
		q := &p.actor.shields
		q.mu.Lock()
		if v := s.partyPetOwner(p); v != nil && v.pet.id == p.view.pet.id {
			// Creature.callSkill applies the hit here. The inbox transfers the
			// mutation to the owner; leaving after this point cannot undo it.
			// At receipt still reject death, despawn or a different object.
			delivery := heal
			delivery.id = v.pet.id
			q.pending = append(q.pending, shieldDelivery{petHeal: &delivery})
		}
		q.mu.Unlock()
	}
	return own, nil
}
