package interlude

import "time"

// Creature.isInvul and Player.isInvul. CT0 Player.ini sets post-teleport
// protection to zero. This check is for Heal and ManaHealByLevel only.
func (s *play) blocksInstantRecovery(now time.Time) bool {
	return s.invincible(now) || s.arrival != nil && !s.arrival.ready && now.Before(s.arrival.deadline)
}

// Summon.isInvul inherits the owner's spawn protection, not the owner's
// INVUL effects. CT0 PlayerSpawnProtection lasts 600 seconds or until action.
func (s *play) blocksServitorRecovery(now time.Time) bool {
	if now.Before(s.summonSpawnUntil) {
		return true
	}
	if s.pet.servitor() {
		return invulnerableEffects(s.companion.boons, now)
	}
	if s.career == nil {
		return false
	}
	p := &s.career.pet
	return p.actor != nil && p.actor.id == s.pet.id && now.Before(p.effects[4515])
}

// CT0 Action and AttackRequest resolve the visible target before calling
// onActionRequest. Forced-attack rules and the Action selector follow it.
// A cached target ID alone is insufficient after despawn or a new login.
func (s *play) actionTargetExists(id int32, click bool, now time.Time) bool {
	if id <= 0 || s.selected == nil || s.actor == nil || s.health <= 0 {
		return false
	}
	if click {
		s.game.mu.Lock()
		d := s.actor.deal
		requested := d != nil && (d.accepted || d.invited && now.Before(d.deadline))
		s.game.mu.Unlock()
		if requested {
			return false
		}
	}
	if id == s.selected.ObjectID || id == s.pet.id && (s.pet.dead || s.liveRecoveryPet(id, now)) {
		return true
	}
	if s.seat != nil && s.enemyView(id) != nil {
		return true
	}
	if n := s.visible[id]; n != nil {
		return n.id == id && n.data != nil && n.data.Type != "EffectPoint"
	}
	if p, ok := s.peers[id]; ok {
		if p.actor == nil || p.actor.id != id || p.view == nil {
			return false
		}
		v := p.actor.view.Load()
		return v.selectable(position(s.selected)) && v.generation == p.view.generation
	}
	if v := s.seen[id]; v != nil {
		g := &s.game.ground
		g.Lock()
		present := g.items[id] == v && !v.claimed && now.Sub(v.at) < v.duration
		g.Unlock()
		return present
	}
	if _, ok := s.postings[id]; ok {
		return true
	}
	if f, _ := s.fieldRole(); f != nil && (id == f.castle.GateID || f.walls[id].ID != 0) && s.inSiege(f) {
		return true
	}
	return s.deadWolf(id).valid(s, now)
}
