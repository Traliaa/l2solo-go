// CT0 Attackable.addDamageHate, Creature.doAttackHitSimple and Formulas.
// Passive starting monsters are driven by their current opponent's game tick.
package interlude

import (
	"math"
	"math/rand/v2"
	"time"
)

type battle struct {
	weakness                attackModifier
	weakUntil               time.Time
	resolving               bool
	damage, hate            map[*participant]int64
	regen, ready, hit, step time.Time
	fraction, travel        float64
	victim                  *participant
	amount                  int32
}

func (n *npc) location() point {
	if p := n.moved.Load(); p != nil {
		return *p
	}
	return n.point
}
func (n *npc) regenerate(now time.Time) {
	if n.resolving || n.hp <= 0 || n.hp >= n.maxHP || n.data == nil || n.regen.IsZero() || now.Before(n.regen) {
		return
	}
	ticks := now.Sub(n.regen)/regenPeriod + 1
	v := n.fraction + float64(ticks)*max(1, n.data.Stats.HP.Regen)
	n.hp = min(n.maxHP, n.hp+int32(v))
	n.fraction = v - math.Trunc(v)
	n.regen = n.regen.Add(ticks * regenPeriod)
	if n.hp == n.maxHP {
		n.regen = time.Time{}
		n.fraction = 0
	}
}
func (s *play) land(n *npc, now time.Time, damage int32) error {
	return s.landSkill(n, now, damage, false)
}
func (s *play) landSkill(n *npc, now time.Time, damage int32, overHit bool) error {
	if s.actor == nil {
		n.health(now, damage)
		return nil
	}
	if damage <= 0 {
		return nil
	}
	n.mu.Lock()
	if n.hp <= 0 || n.resolving {
		n.mu.Unlock()
		return nil
	}
	n.regenerate(now)
	if n.damage == nil {
		n.damage = map[*participant]int64{}
		n.hate = map[*participant]int64{}
	}
	n.damage[s.actor] += int64(damage)
	n.hate[s.actor] += int64(damage) * 100 / int64(n.data.Level+7)
	if n.regen.IsZero() {
		n.regen = now.Add(regenPeriod)
	}
	if damage < n.hp {
		n.hp -= damage
		n.mu.Unlock()
		return nil
	}
	var finisher *participant
	if overHit {
		finisher = s.actor
	}
	rates := s.game.rates.current()
	shares, owner := n.splitRated(finisher, damage-n.hp, rates)
	n.resolving = true
	n.mu.Unlock()
	firstKill := (n.data.ID == 18342 || n.data.ID == 20001) && s.quest.Stage == 1
	err := s.award(shares, firstKill)
	n.mu.Lock()
	n.resolving = false
	if err != nil {
		n.damage[s.actor] -= int64(damage)
		n.hate[s.actor] -= int64(damage) * 100 / int64(n.data.Level+7)
		if n.damage[s.actor] == 0 {
			delete(n.damage, s.actor)
			delete(n.hate, s.actor)
		}
		n.mu.Unlock()
		return err
	}
	n.hp = 0
	n.revive = now.Add(n.respawn)
	n.mu.Unlock()
	level := s.base().level
	if owner == 0 {
		owner = s.actor.id
	} else {
		for _, r := range shares {
			if r.a.id == owner {
				level = r.level
				break
			}
		}
	}
	s.game.ground.drop(n, owner, now, level, &s.game.gamePack, rates)
	if overHit {
		if e := s.send(packet{0x64}.ints(361, 0)); e != nil {
			return e
		}
	}
	return s.tutorialKill(n, now)
}
func (n *npc) enemy() *participant {
	var enemy *participant
	var highest int64
	for a, v := range n.hate {
		if a.here.Load() == nil {
			delete(n.hate, a)
			delete(n.damage, a)
			continue
		}
		if v > highest || v == highest && enemy != nil && a.id < enemy.id {
			enemy = a
			highest = v
		}
	}
	return enemy
}
func (s *play) respond(n *npc, now time.Time) error {
	if s.health <= 0 || !n.monster() {
		return nil
	}
	n.mu.Lock()
	if n.resolving || n.hp == 0 || len(n.hate) == 0 {
		n.mu.Unlock()
		return nil
	}
	var dmg int32
	if n.victim == s.actor && !now.Before(n.hit) {
		dmg = n.amount
		n.victim = nil
	}
	var msg packet
	if n.enemy() == s.actor && !now.Before(n.ready) && s.health > float64(dmg) {
		msg = s.counter(n, now)
	}
	n.mu.Unlock()
	var out []packet
	if dmg > 0 {
		s.health = max(0, s.health-float64(dmg))
		out = append(out, s.vitals())
		if s.health == 0 {
			s.actor.here.Store(nil)
			s.picking = 0
			s.auto = nil
			s.pending = nil
			s.cry = nil
			s.boosts = nil
			s.potion.next = time.Time{}
			s.move.path = nil
			s.move.remaining = nil
			out = append(out, packet{6}.ints(s.selected.ObjectID, 1).zero(20))
		}
	}
	if msg != nil {
		out = append(out, msg)
	}
	return s.send(out...)
}
func (s *play) counter(n *npc, now time.Time) packet {
	return s.counterWithRoll(n, now, rand.Int32N)
}

func (s *play) counterWithRoll(n *npc, now time.Time, roll func(int32) int32) packet {
	c := s.selected
	p, from := position(c), n.location()
	t, _, _ := s.attributes()
	d := n.data.Stats
	a := d.Attack
	dex := s.game.mods.dexAt(d.Dex)
	reach := float64(a.Reach) + t.radius[c.Sex] + n.data.Radius.Value
	if distance3(from, p) > reach {
		if n.step.IsZero() {
			n.step = now
			return nil
		}
		if now.Sub(n.step) < 100*time.Millisecond {
			return nil
		}
		elapsed := now.Sub(n.step).Seconds()
		n.step = now
		route := s.game.geo.destinations(from, p)
		if len(route) == 0 {
			return nil
		}
		path := s.game.geo.segment(from, route[0])
		if len(path) < 2 {
			return nil
		}
		n.travel += elapsed * float64(d.Run.Speed) * dex
		i := min(len(path)-1, int(n.travel))
		n.travel -= math.Trunc(n.travel)
		if i == 0 {
			return nil
		}
		to := path[i]
		n.moved.Store(&to)
		return nil // syncNPCs broadcasts the movement to every observer.
	}
	n.step = time.Time{}
	if !s.game.geo.canMoveToTarget(from, p, geoPolicy{avoidObstructed: true, pathfinding: true}) {
		return nil
	}
	period := 500000 / max(1, int32(math.Round(float64(a.Speed)*dex)))
	n.ready = now.Add(time.Duration(period) * time.Millisecond)
	n.hit = now.Add(time.Duration(period/2) * time.Millisecond)
	n.victim = s.actor
	n.amount = 0
	mod, bonus := s.game.bonus.condition(from, &npc{point: p, heading: c.Heading}, gameMinutes(s.game.reference, now) < 360)
	flags := byte(0)
	if hitRate(accuracy(d.Dex, n.data.Level, a.Hit), t.evasion, mod) < int(roll(1000)) {
		flags = 128
	} else {
		power := math.Trunc(a.Power) * factor(&s.game.mods.str, d.Str) * float64(n.data.Level+89) / 100
		damage := 76 * n.attackPower(power, now) * bonus / math.Max(1, t.defence)
		if int32(math.Round(float64(a.Critical)*dex*10)) > roll(1000) {
			flags = 32
			damage *= 2
		}
		n.amount = autoPhysicalDamage(damage * rollFactor(a.Spread, roll))
	}
	return packet{5}.ints(n.id, c.ObjectID, n.amount).bytes(flags).ints(from.x, from.y, from.z).short(0).ints(p.x, p.y, p.z)
}
