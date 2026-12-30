package interlude

import (
	"math/rand/v2"
	"time"
)

// Betray.onStart attacks Summon.asPlayer(), i.e. its owner. No commands
// or target pointers are transferred between player sessions.
type betrayalState struct {
	seat                    *matchSeat
	pet, rank               int32
	until, step, ready, hit time.Time
	damage                  int32
}

func (s *play) betrayed(now time.Time) bool {
	b := &s.companion.betrayal
	if b.seat == nil {
		return false
	}
	if b.seat != s.seat || s.actor == nil || s.actor.match.Load() != s.seat || !now.Before(b.until) || !s.liveRecoveryPet(b.pet, now) {
		*b = betrayalState{}
		return false
	}
	return true
}
func (s *play) startBetrayal(h enemyHit, now time.Time) {
	until := h.at.Add(10 * time.Second)
	if !now.Before(until) || s.betrayed(now) && s.companion.betrayal.rank > h.spell.rank {
		return
	}
	c := &s.companion
	c.stop()
	s.dragonTarget = nil
	if s.career != nil {
		s.career.pet.cast = nil
		s.career.attack = duelAttack{}
	}
	c.betrayal = betrayalState{seat: s.seat, pet: h.pet, rank: h.spell.rank, until: until, step: now, ready: c.ready}
}
func (s *play) betrayTick(now time.Time) error {
	if !s.betrayed(now) || s.game.geo == nil {
		return nil
	}
	b := &s.companion.betrayal
	if !b.hit.IsZero() {
		if now.Before(b.hit) {
			return nil
		}
		b.hit = time.Time{}
		if b.damage > 0 && !s.invincible(now) {
			absorbed := min(s.matchCP, b.damage)
			s.matchCP -= absorbed
			s.health -= float64(b.damage - absorbed)
			if s.health <= 0 {
				s.health = 1
				s.game.mu.Lock()
				if s.actor.match.Load() == s.seat {
					s.seat.defeated = true
					s.game.endMatchLocked(s.actor, s.seat)
				}
				s.game.mu.Unlock()
				return s.syncMatch()
			}
			s.publishPeer()
			return s.send(s.info())
		}
		return nil
	}
	p, to := s.pet.pos, position(s.selected)
	d := s.pet.template.npc
	rooted := false
	var x companionStats
	hit := accuracy(d.Stats.Dex, d.Level, d.Stats.Attack.Hit) + s.servitorAccuracy(now)
	if s.career != nil && !s.pet.servitor() {
		pet := &s.career.pet
		if now.Before(pet.effects[4515]) || now.Before(pet.effects[4711]) || now.Before(pet.ailments["STUN"].until) {
			b.step = now
			return nil
		}
		rooted = now.Before(pet.ailments["ROOT_MAGICALLY"].until)
		v := s.petStats(now)
		x.attack, x.speed, x.reach, x.run, x.critical, x.spread = v.attack, v.speed, v.reach, v.run, v.critical, v.spread
		hit = v.hit
	} else {
		x = s.companionStats(now)
	}
	t, _, _ := s.attributes()
	reach := float64(x.reach) + d.Radius.Value + t.radius[s.selected.Sex]
	if distance3(p, to) > reach {
		elapsed := now.Sub(b.step)
		if elapsed < 100*time.Millisecond {
			return nil
		}
		b.step = now
		if rooted || distance3(p, to) > 3000 {
			return nil
		}
		path := s.game.geo.segment(p, to)
		i := min(len(path)-1, int(elapsed.Seconds()*float64(x.run)))
		for i > 0 && distance3(path[i-1], to) <= reach {
			i--
		}
		if i <= 0 || s.castleBlocks(path[:i+1]) {
			return nil
		}
		s.pet.pos = path[i]
		s.publishPeer()
		return s.send(s.pet.moveFrom(p))
	}
	b.step = now
	if now.Before(b.ready) || x.speed <= 0 || !s.game.geo.canSeeTarget(p, to) {
		return nil
	}
	period := time.Duration(500000/x.speed) * time.Millisecond
	b.ready, b.hit = now.Add(period), now.Add(period/2)
	b.damage = 0
	flags := byte(128)
	mod, bonus := s.game.bonus.facing(p, to, s.selected.Heading, gameMinutes(s.game.reference, now) < 360)
	if rand.IntN(1000) < hitRate(hit, t.evasion, mod) {
		flags = 0
		if rand.Int32N(1000) < x.critical {
			flags = 32
			bonus *= 2 * s.servitorBonus(1242, now, 1)
		}
		sh := s.bag().blockMelee(to, s.selected.Heading, p, t, rand.Int32N)
		b.damage = physicalSkillDamage(x.attack, 0, bonus, max(1, t.defence+float64(sh.defence)), rollFactor(x.spread, rand.Int32N), false)
		if sh.perfect {
			b.damage = 1
		}
	}
	return s.send(packet{5}.ints(b.pet, s.actor.id, b.damage).bytes(flags).ints(p.x, p.y, p.z).short(0).ints(to.x, to.y, to.z))
}
