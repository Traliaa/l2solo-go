package interlude

import (
	"math"
	"slices"
	"time"
)

// A guard keeps a single target across observers. Only the target owner's
// connection applies damage. Never store a mutable play in shared NPC state.
type guardFocus struct {
	owner *participant
	pet   int32
}

func (n *npc) forgetGuardTarget() {
	n.threats = nil
	n.setFocus(guardFocus{})
}
func (n *npc) setFocus(k guardFocus) {
	if k == n.focus {
		return
	}
	n.focus = k
	n.attackTimeout = time.Time{}
	n.hate = nil
	n.victim = nil
	n.petBlow = 0
	n.step = time.Time{}
	n.running = false
}

// Guard ledger is protected by npc.mu. An owner and each incarnation
// of their summon are separate Creature objects in Attackable.addDamageHate.
type guardThreat struct{ damage, hate int64 }

func (n *npc) reduceGuardHate(now time.Time, k guardFocus, delta int64) {
	if delta >= 0 {
		return
	}
	positive := false
	for target, v := range n.threats {
		if k.owner == nil || k == target {
			v.hate += delta
			n.threats[target] = v
		}
		positive = positive || v.hate > 0
	}
	if !positive {
		n.forgetGuardTarget()
		n.passiveUntil = now.Add(25 * time.Second)
	}
}
func (n *npc) guardAggro(k guardFocus, damage, hate int64) {
	if k.owner == nil || damage < 0 || hate <= 0 {
		return
	}
	if n.threats == nil {
		n.threats = make(map[guardFocus]guardThreat)
	}
	v := n.threats[k]
	const capValue = 1_000_000_000_000_000
	v.damage += min(capValue-v.damage, damage)
	v.hate += min(capValue-v.hate, hate)
	n.threats[k] = v
}
func (n *npc) guardHit(now time.Time, damage int32, k guardFocus) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.guardHitLocked(now, damage, k)
}
func (n *npc) guardHitLocked(now time.Time, damage int32, k guardFocus) {
	if n.stone(now) || n.hp <= 0 || damage <= 0 {
		return
	}
	if n.healthLocked(now, damage) == 0 {
		n.forgetGuardTarget()
		return
	}
	n.passiveUntil = time.Time{}
	n.attackTimeout = now.Add(30 * time.Second)
	n.guardAggro(k, int64(damage), 1+int64(damage)*100/int64(n.data.Level+7))
}
func (k guardFocus) objectID() int32 {
	if k.pet != 0 {
		return k.pet
	}
	return k.owner.id
}
func (s *play) guardCareerPet() bool {
	return s.career != nil && s.career.pet.actor != nil && s.career.pet.actor.id == s.pet.id && s.career.pet.actor.master == s.actor
}

func (s *play) guardPetAlive() bool {
	if s.pet.id == 0 || s.pet.dead {
		return false
	}
	if s.career != nil && !s.pet.servitor() {
		return s.guardCareerPet() && s.career.pet.hp > 0 && s.career.pet.actor.here.Load() != nil
	}
	return s.companion.hp > 0
}

// Resolve the hit under the guard lock, then let the owner persist it
// after unlocking. Never transfer an in-flight hit to a replacement.
type guardPetHit struct {
	id, damage int32
	launch     packet
}

func (s *play) guardDamage(hit *guardPetHit, amount int32) []packet {
	if s.guardCareerPet() {
		hit.id, hit.damage = s.pet.id, amount
		return nil
	}
	return s.damageCompanion(amount)
}

func (s *play) finishGuardHit(n *npc, now time.Time, hit guardPetHit, out []packet) error {
	if hit.id != 0 {
		if hit.id == s.pet.id && s.guardCareerPet() {
			status, err := s.applyDuelPetDamage(n, now, hit.damage)
			if err != nil {
				return err
			}
			out = append(status, out...)
		}
	} else if err := s.persistPet(now, true); err != nil {
		return err
	}
	if hit.launch != nil {
		out = append([]packet{hit.launch}, out...)
	}
	if len(out) > 0 {
		return s.send(out...)
	}
	return nil
}

func (s *play) chooseGuardTarget(n *npc, now time.Time) {
	f := s.battlefield
	from := n.location()
	limit := max(n.data.AI.AggroRange, n.data.Stats.Attack.Reach)
	if n.guardSkill != nil {
		limit = max(limit, n.guardSkill.reach)
	}
	visible := func(pos point) bool {
		return (distance2(n.point, pos) <= 1800 || distance2(from, pos) <= 100) && f.castle.Inside(pos.x, pos.y, pos.z) && s.game.geo.canSeeTarget(from, pos)
	}

	if !now.Before(n.passiveUntil) && s.guardHostile(n) {
		add := func(k guardFocus, pos point) {
			if _, exists := n.threats[k]; !exists && distance3(from, pos) <= float64(limit) && visible(pos) {
				n.guardAggro(k, 0, 1)
			}
		}
		pos := position(s.selected)
		if !now.Before(s.boosts[366].until) || n.raid != nil {
			add(guardFocus{owner: s.actor}, pos)
		}
		if s.guardPetAlive() && (distance3(from, pos) > 1000 || s.game.geo.canSeeTarget(from, pos)) {
			add(guardFocus{s.actor, s.pet.id}, s.pet.pos)
		}
	}
	if n.focus.owner != nil && !n.attackTimeout.IsZero() && now.After(n.attackTimeout) {
		if n.running {
			n.running = false
			n.attackTimeout = now.Add(30 * time.Second)
		} else {
			delete(n.threats, n.focus)
		}
	}
	var best guardFocus
	var top int64
	for k, v := range n.threats {
		a := k.owner
		view := a.view.Load()
		if view == nil || view.dead || a.here.Load() == nil || f.castle.Defenders[view.clanID] {
			delete(n.threats, k)
			continue
		}
		pos, pet := view.point, view.pet
		if a == s.actor {
			pos, pet = position(s.selected), s.pet
		}
		if k.pet != 0 {
			if pet.id != k.pet || (a == s.actor && !s.guardPetAlive()) || (a != s.actor && (pet.dead || view.petDead)) {
				delete(n.threats, k)
				continue
			}
			pos = pet.pos
		}
		if !visible(pos) {
			delete(n.threats, k)
			continue
		}
		if v.hate > top || v.hate == top && top > 0 && (k == n.focus || best != n.focus && k.objectID() < best.objectID()) {
			best, top = k, v.hate
		}
	}
	n.setFocus(best)
	if best.owner != nil {
		if n.attackTimeout.IsZero() {
			n.attackTimeout = now.Add(30 * time.Second)
		}
		n.homePath = nil
		n.homeLegs = nil
	}
}
func (s *play) damageCompanion(amount int32) []packet {
	if s.pet.id == 0 || amount <= 0 || s.companion.hp <= 0 {
		return nil
	}
	s.companion.hp = max(0, s.companion.hp-amount)
	id := s.pet.id
	if s.companion.hp > 0 {
		return []packet{packet{14}.ints(id, 1, 9, s.companion.hp)}
	}
	if s.companion.stored.ControlID != 0 {
		s.companion.recovery, s.companion.chantRecovery = herbEffect{}, herbEffect{}
		s.pet.dead = true
		s.companion.stop()
		s.publishPeer()
		return []packet{packet{14}.ints(id, 1, 9, 0), packet{6}.ints(id).zero(24), packet{0x64}.ints(1519, 0)}
	}
	kind := s.pet.kind()
	if s.pet.servitor() && s.target == id {
		s.target = 0
	}
	s.pet = petView{}
	s.petControl = 0
	s.companion = siegeCompanion{}
	s.publishPeer()
	return []packet{packet{6}.ints(id).zero(24), packet{0xb6}.ints(kind, id), packet{0x12}.ints(id, 0)}
}
func (s *play) guardVsPet(n *npc, now time.Time, roll func(int32) int32, hit *guardPetHit) []packet {
	pet := s.pet
	if pet.id != n.focus.pet || !s.guardPetAlive() {
		return nil
	}
	from, to := n.location(), pet.pos
	a, d := n.data.Stats, pet.template.npc
	reach := float64(a.Attack.Reach) + n.data.Radius.Value + d.Radius.Value
	if n.petBlow != 0 {
		if now.Before(n.hit) {
			return nil
		}
		id := n.petBlow
		n.petBlow = 0
		if id == pet.id && distance3(from, to) <= reach {
			if !s.guardCareerPet() && now.Before(s.companion.reflect) && n.amount > 0 {
				n.guardHitLocked(now, min(n.amount, s.companion.hp)/5, n.focus)
			}
			return s.guardDamage(hit, n.amount)
		}
		return nil
	}
	if now.Before(n.ready) {
		return nil
	}
	dex := s.game.mods.dexAt(a.Dex)
	if distance3(from, to) > reach {
		if !n.rooted() && n.mobileHire && absDelta(from.z, to.z) < 170 {
			s.chaseGuard(n, now, to, dex)
		}
		return nil
	}
	n.step = time.Time{}
	n.running = false
	n.face(from, to)
	period := 500000 / max(1, int32(math.Round(float64(a.Attack.Speed)*dex*n.curseFactor("ATTACK_TIME_UP"))))
	n.ready = now.Add(time.Duration(period) * time.Millisecond)
	n.hit = now.Add(time.Duration(period/2) * time.Millisecond)
	n.attackTimeout = now.Add(30 * time.Second)
	n.petBlow = pet.id
	n.amount = 0
	flags := byte(0)
	mod, bonus := s.game.bonus.condition(from, &npc{point: to}, gameMinutes(s.game.reference, now) < 360)
	evasion := accuracy(d.Stats.Dex, d.Level, 0) + s.servitorEvasion(now)
	var def float64
	if s.guardCareerPet() {
		stats := s.petStats(now)
		evasion, def = stats.evasion, stats.defence
	} else {
		def = s.companionStats(now).defence
	}
	if hitRate(accuracy(a.Dex, n.data.Level, a.Attack.Hit), evasion, mod) < int(roll(1000)) {
		flags = 128
	} else {
		power := math.Trunc(a.Attack.Power) * factor(&s.game.mods.str, a.Str) * float64(n.data.Level+89) / 100
		if float64(roll(1000)) < float64(a.Attack.Critical)*dex*10 {
			flags = 32
			bonus *= 2
		}
		if pet.servitor() {
			bonus *= s.servitorElementFactor(n.data.attackPowers(), nil, now)
		}
		n.amount = physicalSkillDamage(n.attackPower(power, now), 0, bonus, def, 1, false)
	}
	return []packet{packet{5}.ints(n.id, pet.id, n.amount).bytes(flags).ints(from.x, from.y, from.z).short(0).ints(to.x, to.y, to.z)}
}
func (s *play) chaseGuard(n *npc, now time.Time, to point, dex float64) {
	if n.step.IsZero() {
		n.step = now
		return
	}
	elapsed := now.Sub(n.step)
	if elapsed < 100*time.Millisecond {
		return
	}
	n.step = now
	from := n.location()
	path := s.game.geo.segment(from, to)
	i := min(len(path)-1, int(elapsed.Seconds()*float64(n.data.Stats.Run.Speed)*dex*n.curseFactor("SPEED_DOWN")))
	if i <= 0 || s.castleBlocks(path[:i+1]) {
		return
	}
	dest := path[i]
	n.face(from, dest)
	n.moved.Store(&dest)
	n.running = true
}

func alliedGuards(a, b *npc) bool {
	for _, clan := range a.data.AI.Clans {
		if clan != "" && slices.Contains(b.data.AI.Clans, clan) {
			return true
		}
	}
	return false
}

// SiegeGuardAI notifies one idle faction member per think. Never wait for
// another AI while holding the current spawn's mutex.
func (s *play) notifyGuard(n *npc, now time.Time) {
	if n.focus.owner != s.actor || now.Before(n.helpAt) || len(n.data.AI.Clans) == 0 {
		return
	}
	n.helpAt = now.Add(time.Second)
	target := position(s.selected)
	if n.focus.pet != 0 {
		target = s.pet.pos
	}
	for _, other := range s.battlefield.guards {
		if other == n || !alliedGuards(n, other) {
			continue
		}
		from := other.location()
		if distance3(from, n.location()) > 1000 || absDelta(from.z, target.z) >= 600 || distance3(from, target) > 1500 || distance2(other.point, target) >= 1800 || !other.mu.TryLock() {
			continue
		}
		if other.hp > 0 && other.focus.owner == nil && s.game.geo.canSeeTarget(from, target) {
			other.guardAggro(n.focus, 0, 1)
			other.setFocus(n.focus)
			other.homePath = nil
			other.homeLegs = nil
			other.mu.Unlock()
			return
		}
		other.mu.Unlock()
	}
}
