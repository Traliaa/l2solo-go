package interlude

import (
	"math"
	"time"

	pr "l2solo/internal/interlude/profession"
)

// SummonAI approaches the ordered target and repeats attacks until cancelled.
// Creature.doAttack, PetStat and FuncPAtkMod use the pet's own level data.
type duelAttack struct {
	pickup     *pile
	step       time.Time
	fraction   float64
	target     *npc
	pet        int32
	ready, hit time.Time
	damage     int32
}

func (s *play) duelAllowed(n *npc, pet int32) bool {
	if n == nil || s.petDead() || pet == 0 || s.pet.id != pet || !s.ownsCharacter() || !s.hasPetControl() || s.visible[n.id] != n || s.career.pet.fed <= 0 {
		return false
	}
	if n.data.ID >= 27102 && n.data.ID <= 27107 {
		return s.journal[230] > 0
	}
	return n.monster()
}

func (s *play) duelTick(now time.Time) error {
	a := &s.career.attack
	if end, ok := s.career.pet.effects[4711]; ok && !now.Before(end) {
		delete(s.career.pet.effects, 4711)
		if err := s.send(s.currentPetInfo()); err != nil {
			return err
		}
	}
	if now.Before(s.career.pet.ailments["STUN"].until) {
		return nil
	}
	if s.career.pet.cast != nil {
		return s.tickPetCast(now)
	}
	if now.Before(s.career.pet.effects[4515]) {
		return nil
	}
	if a.pickup != nil {
		return s.petPickup(now)
	}
	n := a.target
	if n == nil {
		return nil
	}
	if !s.duelAllowed(n, a.pet) || n.health(now, 0) <= 0 {
		a.target = nil
		a.hit = time.Time{}
		return nil
	}
	if !a.hit.IsZero() {
		if now.Before(a.hit) {
			return nil
		}
		a.hit = time.Time{}
		if s.petRaidPenalty(n) {
			return s.cursePet(now, false)
		}
		if a.damage > 0 {
			return s.landFrom(n, now, a.damage, false, nil, a.pet)
		}
	}
	if now.Before(a.ready) {
		return nil
	}
	p := s.pet.pos
	to := n.location()
	d := s.pet.template.npc
	level, _ := s.career.pet.xp.stats(s.pet.template)
	atk := s.petStats(now)
	reach := float64(atk.reach) + d.Radius.Value + n.data.Radius.Value
	if distance2(p, to) >= reach {
		return s.chasePetTarget(now, to, reach, level)
	}
	a.step = time.Time{}
	a.fraction = 0
	if !s.game.geo.canSeeTarget(p, to) {
		s.career.pet.cast = nil
		a.target, a.pickup = nil, nil
		return s.send(packet{37})
	}
	period := 500000 / max(1, atk.speed)
	a.ready = now.Add(time.Duration(period) * time.Millisecond)
	a.hit = now.Add(time.Duration(period/2) * time.Millisecond)
	mod, pos := s.game.bonus.condition(p, n, gameMinutes(s.game.reference, now) < 360)
	chance := hitRate(atk.hit, accuracy(n.data.Stats.Dex, n.data.Level, 0), mod)
	flags := byte(0)
	a.damage = 0
	roll := func(limit int32) int32 { return int32(s.pathRoll(int(limit))) }
	def := math.Trunc(n.data.Stats.Defence.Physical) * float64(n.data.Level+89) / 100
	if chance < s.pathRoll(1000) || def <= 0 {
		flags = 0x80
	} else {
		power := atk.attack
		damage := 76 * power * pos / def
		if atk.critical > roll(1000) {
			damage *= 2
			flags = 0x20
		}
		spread := atk.spread
		a.damage = autoPhysicalDamage(damage * rollFactor(spread, roll) * rollFactor(spread, roll))
	}
	msg := packet{5}.ints(a.pet, n.id, a.damage).bytes(flags).ints(p.x, p.y, p.z).short(0).ints(to.x, to.y, to.z)
	if err := s.send(msg); err != nil {
		return err
	}
	s.observeAttack(n, p, to, msg)
	return nil
}

func (s *play) duelLoss(n *npc, now time.Time) error {
	if s.career == nil || (s.health != 0 && !s.petDead()) || s.journal[230] <= 0 || n.data.ID < 27102 || n.data.ID > 27107 {
		return nil
	}
	return s.careerTrial(230, n, pr.Request{Kind: "onDeath"}, now)
}

// Re-evaluate the moving target against the same terrain as other playable actors.
// Only publish traversed positions. Never jump to the owner during a chase.
func (s *play) chasePetTarget(now time.Time, to point, reach float64, level int32) error {
	a := &s.career.attack
	if s.petRooted(now) {
		return nil
	}
	from := s.pet.pos
	g := s.game.geo
	route := g.destinations(from, to)
	if len(route) == 0 || !g.canMoveToTarget(from, route[0], geoPolicy{avoidObstructed: true, pathfinding: true}) {
		s.career.pet.cast = nil
		a.target, a.pickup = nil, nil
		return s.send(packet{37})
	}
	if a.step.IsZero() {
		a.step = now
		return nil
	}
	if !now.After(a.step) {
		return nil
	}
	d := s.pet.template.npc.Stats
	speed := float64(d.Run.Speed) * s.game.mods.dexAt(d.Dex)
	a.fraction += now.Sub(a.step).Seconds() * speed
	a.step = now
	if a.fraction < 1 {
		return nil
	}
	path := g.segment(from, route[0])
	if len(path) < 2 {
		s.career.pet.cast = nil
		a.target, a.pickup = nil, nil
		return s.send(packet{37})
	}
	steps := min(len(path)-1, int(a.fraction))
	a.fraction -= math.Trunc(a.fraction)
	for i := 1; i <= steps; i++ {
		if distance2(path[i], to) < reach && g.canSeeTarget(path[i], to) {
			steps = i
			break
		}
	}
	s.career.pet.heading = combatHeading(from, path[steps])
	s.pet.pos = path[steps]
	s.career.pet.actor.here.Store(&presence{s.pet.pos, level})
	s.publishPeer()
	return s.send(s.pet.moveFrom(from))
}
