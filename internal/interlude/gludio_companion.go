package interlude

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"l2solo/internal/storage"
)

type siegeShot struct {
	Owner, CastRange, EffectRange, HitTime, Power, ReuseDelay, AffectRange, ItemConsumeID, ItemConsumeCount int32
	Doors                                                                                                   []int32
}

func shotSkill(cmd uint32) int32 {
	switch cmd {
	case 1000:
		return 4079
	case 32, 41:
		return 4230
	case 1039:
		return 5110
	case 1040:
		return 5111
	}
	return 0
}
func (s *play) validShot(w *siegeShot, wall int32) bool {
	if w == nil || !s.pet.servitor() || s.pet.template.summon.ID != w.Owner {
		return false
	}
	p := s.pet.pos
	return w.Owner != 448 || slices.Contains(w.Doors, wall) && !insideAreas(s.game.gludio.NoCannon)(p.x, p.y, p.z)
}

// All commands and incoming hits run on the owner's game connection.
type siegeCompanion struct {
	betrayal         betrayalState
	recovery         herbEffect
	chantRecovery    herbEffect
	blessing         herbEffect
	boons            map[int32]herbEffect
	gear             petBag
	mp               int32
	defend, reflect  time.Time
	cast             *companionCast
	stored           storage.InterludeProfessionPet
	hp               int32
	upkeep, expires  time.Time
	hold             bool
	field            *NobleField
	target           *npc
	wall             int32
	shot             int32
	reuse            map[int32]time.Time
	moveOnly         bool
	hit, ready, step time.Time
	damage           int32
}

func (c *siegeCompanion) stop() {
	c.cast = nil
	c.field = nil
	c.target = nil
	c.wall = 0
	c.hit = time.Time{}
	c.step = time.Time{}
	c.shot = 0
	c.moveOnly = false
}
func (s *play) commandCompanion(cmd uint32, now time.Time) error {
	fail := func() error { return s.send(packet{37}) }
	pet, c := s.pet, &s.companion
	shot := shotSkill(cmd)
	if !s.ownsCharacter() || pet.id == 0 || pet.servitor() != (cmd == 21 || cmd == 22 || cmd == 23 || cmd == 52 || cmd == 53 || shot != 0) {
		return fail()
	}
	if pet.dead {
		return fail()
	}
	if cmd == 19 || cmd == 52 {
		return s.dismissPet()
	}
	if err := s.maintainServitor(now); err != nil {
		return err
	}
	if s.pet.id != pet.id {
		return nil
	}
	if err := s.syncCastle(now); err != nil {
		return err
	}
	f := s.battlefield
	if f == nil || f.retired.Load() || c.hp <= 0 || s.game.geo == nil {
		return fail()
	}
	switch cmd {
	case 15, 21, 17, 23:
		c.stop()
		c.hold = (cmd == 15 || cmd == 21) && !c.hold
		return s.send(packet{0x47}.ints(pet.id, pet.pos.x, pet.pos.y, pet.pos.z, 0))
	}
	if c.cast != nil || !c.hit.IsZero() || shot != 0 && now.Before(c.reuse[shot]) {
		return fail()
	}
	n := s.visible[s.target]
	var dest point
	if w, ok := f.walls[s.target]; ok {
		if !pet.servitor() || !pet.template.summon.Siege || shot != 0 && !s.validShot(s.game.gludio.Artillery[shot], s.target) || !f.castle.Attackers[s.actor.clan.id] {
			return fail()
		}
		dest = w.nearest(pet.pos)
	} else {
		if n == nil || !s.guardHostile(n) || shot != 0 || n.health(now, 0) <= 0 {
			return fail()
		}
		dest = n.location()
	}
	if distance3(position(s.selected), dest) > 3000 || !s.game.geo.canSeeTarget(pet.pos, dest) {
		return fail()
	}
	c.stop()
	c.hold = false
	c.field = f
	c.target = n
	c.shot = shot
	c.moveOnly = cmd == 53 || cmd == 54
	if n == nil {
		c.wall = s.target
	}
	c.step = now
	return s.companionTick(now)
}
func (s *play) companionTick(now time.Time) error {
	if s.pet.id == 0 {
		return nil
	}
	if s.companion.recovery.id != 0 || s.companion.chantRecovery.id != 0 {
		if err := s.tickCollarHeal(now); err != nil {
			return err
		}
	}
	if s.expireServitor(now) {
		if err := s.send(s.petInfo()); err != nil {
			return err
		}
	}
	if e := s.maintainServitor(now); e != nil {
		return e
	}
	if s.pet.dead {
		return s.decayPet(now)
	}
	c := &s.companion
	if s.betrayed(now) {
		return s.betrayTick(now)
	}
	if c.cast != nil {
		return s.finishCompanion(now, rand.IntN)
	}
	f := c.field
	if f == nil {
		return nil
	}
	p := s.pet.pos
	if f != s.battlefield || f.retired.Load() || !s.ownsCharacter() || !s.pet.servitor() && !s.hasPetControl() || s.game.geo == nil || !f.castle.Inside(p.x, p.y, p.z) {
		c.stop()
		return nil
	}
	d := s.pet.template.npc
	stats := s.companionStats(now)
	power := stats.attack
	reach := float64(stats.reach) + d.Radius.Value
	var to point
	var defence float64
	id := c.wall
	w := s.game.gludio.Artillery[c.shot]
	if c.shot != 0 && !s.validShot(w, id) {
		c.stop()
		return nil
	}
	if n := c.target; n != nil {
		if s.visible[n.id] != n || !s.guardHostile(n) || n.health(now, 0) <= 0 {
			c.stop()
			return nil
		}
		id = n.id
		to = n.location()
		reach += n.data.Radius.Value
		defence = n.shadeDefence(now) * math.Trunc(n.data.Stats.Defence.Physical) * float64(n.data.Level+89) / 100
	} else {
		wall, ok := f.walls[id]
		f.mu.Lock()
		hp := f.durability[id]
		f.mu.Unlock()
		if !ok || hp <= 0 || !s.pet.servitor() || !s.pet.template.summon.Siege || !f.castle.Attackers[s.actor.clan.id] {
			c.stop()
			return nil
		}
		to = wall.nearest(p)
		defence = float64(wall.Defence)
		if w != nil {
			reach = float64(w.CastRange)
			if !c.hit.IsZero() {
				reach = float64(w.EffectRange)
			}
		}
	}
	dist := distance3(p, to)
	if distance3(position(s.selected), to) > 3000 || !s.game.geo.canSeeTarget(p, to) {
		c.stop()
		return nil
	}
	if !c.hit.IsZero() {
		if now.Before(c.hit) {
			return nil
		}
		c.hit = time.Time{}
		if dist > reach {
			c.stop()
			return nil
		}
		if n := c.target; n != nil {
			if c.damage > 0 {
				n.mu.Lock()
				before := n.hp
				n.guardHitLocked(now, c.damage, guardFocus{owner: s.actor, pet: s.pet.id})
				dealt := max(0, min(c.damage, before-n.hp))
				n.mu.Unlock()
				percent := s.servitorBonus(1268, now, 0)
				if s.servitorEffect(now) == 1348 {
					if percent == 0 {
						c.hp = min(s.servitorMaxHP(now), c.hp+dealt/20)
					} else {
						percent += 5
					}
				}
				if percent > 0 && dealt > 0 {
					c.hp = min(s.servitorMaxHP(now), c.hp+int32(float64(c.damage)*percent/100))
				}
			}
		} else {
			f.mu.Lock()
			if f.active {
				f.durability[id] = max(0, f.durability[id]-c.damage)
				f.castle.GateHP = f.durability[f.castle.GateID]
			}
			f.mu.Unlock()
			if w != nil {
				skill := c.shot
				if w.AffectRange > 0 && !f.retired.Load() {
					for _, guard := range f.guards {
						if s.guardHostile(guard) && distance3(guard.location(), to) <= float64(w.AffectRange)+guard.data.Radius.Value && s.game.geo.canSeeTarget(to, guard.location()) {
							def := guard.data.Stats.Defence.Physical * float64(guard.data.Level+89) / 100
							guard.guardHit(now, physicalSkillDamage(power, float64(w.Power), 1, def, 1, false), guardFocus{s.actor, s.pet.id})
						}
					}
				}
				c.stop()
				return s.send(packet{0x76}.ints(s.pet.id, skill, 1, 1, id))
			}
		}
		return nil
	}
	if dist > reach {
		if c.step.IsZero() {
			c.step = now
		}
		elapsed := now.Sub(c.step)
		if elapsed < 100*time.Millisecond {
			return nil
		}
		c.step = now
		path := s.game.geo.segment(p, to)
		i := min(len(path)-1, int(elapsed.Seconds()*float64(stats.run)))
		for i > 0 && distance3(path[i-1], to) <= reach {
			i--
		}
		if i <= 0 || s.castleBlocks(path[:i+1]) {
			c.stop()
			return nil
		}
		s.pet.pos = path[i]
		s.publishPeer()
		return s.send(s.pet.moveFrom(p))
	}
	if c.moveOnly {
		c.stop()
		c.hold = true
		return nil
	}
	if now.Before(c.ready) {
		return nil
	}
	c.step = time.Time{}
	if w != nil {
		if w.ItemConsumeCount > 0 {
			if err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
				return s.spend(ctx, q, s.findItem(w.ItemConsumeID), w.ItemConsumeCount)
			}); err != nil {
				c.stop()
				return s.exchangeResult(err)
			}
			if err := s.send(s.bag().list(0)); err != nil {
				return err
			}
		}
		c.damage = physicalSkillDamage(power, float64(w.Power), 1, defence, 1, false)
		c.hit = now.Add(time.Duration(w.HitTime) * time.Millisecond)
		if c.reuse == nil {
			c.reuse = map[int32]time.Time{}
		}
		c.reuse[c.shot] = now.Add(time.Duration(w.ReuseDelay) * time.Millisecond)
		c.ready = c.hit
		return s.send(packet{0x48}.ints(s.pet.id, id, c.shot, 1, w.HitTime, w.ReuseDelay, p.x, p.y, p.z, 0, to.x, to.y, to.z))
	}
	period := 500000 / max(1, stats.speed)
	c.ready = now.Add(time.Duration(period) * time.Millisecond)
	c.hit = now.Add(time.Duration(period/2) * time.Millisecond)
	flags := byte(0)
	c.damage = physicalSkillDamage(power, 0, 1, defence, 1, false)
	if n := c.target; n != nil {
		mod, bonus := s.game.bonus.condition(p, n, gameMinutes(s.game.reference, now) < 360)
		if hitRate(accuracy(d.Stats.Dex, d.Level, d.Stats.Attack.Hit)+s.servitorAccuracy(now), accuracy(n.data.Stats.Dex, n.data.Level, 0), mod) < rand.IntN(1000) {
			flags = 128
			c.damage = 0
		} else {
			crit, mult := float64(stats.critical), 2.0*s.servitorBonus(1242, now, 1)
			if effect := s.servitorEffect(now); effect == 1349 {
				mult *= 1.2 // Final Servitor already scales critical chance in companionStats.
			} else if effect == 1348 && bonus == 1.2 {
				crit *= 1.2
				mult *= 1.2
			}
			if rand.IntN(1000) < int(crit) {
				flags = 32
				bonus *= mult
			}
			spread := stats.spread
			c.damage = physicalSkillDamage(power, 0, bonus, defence, rollFactor(spread, rand.Int32N)*rollFactor(spread, rand.Int32N), false)
		}
	}
	msg := packet{5}.ints(s.pet.id, id, c.damage).bytes(flags).ints(p.x, p.y, p.z).short(0).ints(to.x, to.y, to.z)
	if c.target != nil {
		s.observeAttack(c.target, p, to, msg)
	}
	return s.send(msg)
}
