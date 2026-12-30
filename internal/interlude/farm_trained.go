package interlude

import (
	"math"
	"time"
)

// Owned by the owner's session, not by the observer ticking a visible NPC.
type trainedBeast struct {
	n                  *npc
	owner              *participant
	step, check, ready time.Time
	spell              farmSpell
	victim             knownPeer
	think              time.Time
	generation         uint64
	mana               monsterMagic
}

// TamedBeast uses Creature.isInsideRadius3D, without collision radii.
func (b *trainedBeast) nearOwner(at point) bool { return distance3(b.n.location(), at) < 2000 }

func (s *play) trainBeast(id int32, p point, now time.Time) {
	if old := s.career.trained; old != nil {
		s.removeCareerNPC(old.n)
	}
	// FeedableBeasts passes item 6643/6644, but CheckDuration looks for
	// skill 2188/2189. No automatic feeding in CT0. The minute check uses
	// remaining < 15 min, so the first expiry is the sixth check.
	d := *s.game.careers.summons[int(id)]
	d.Title = s.actor.name
	g := s.game
	g.spirits.mu.Lock()
	n := g.spawnTemporaryLocked(&d, p, now.Add(6*time.Minute))
	g.spirits.mu.Unlock()
	s.career.objects[n] = 631
	b := &trainedBeast{n: n, owner: s.actor, step: now, check: now.Add(5 * time.Second)}
	b.mana.mp = d.maxMonsterMP(g.mods)
	b.mana.cooldowns = make(map[int32]time.Time)
	s.career.trained = b
}

func (s *play) tickTrained(now time.Time) error {
	b := s.career.trained
	if b == nil {
		return nil
	}
	n := b.n
	if b.owner != s.actor || !s.careerOwns(n, 631, now) || n.health(now, 0) <= 0 {
		s.removeCareerNPC(n)
		return s.syncNPCs()
	}
	at := position(s.selected)
	elapsed := now.Sub(b.step)
	b.step = now
	check := !now.Before(b.check)
	if check {
		b.check = b.check.Add((now.Sub(b.check)/(5*time.Second) + 1) * 5 * time.Second)
	}
	if check || !s.ownsCharacter() {
		// CheckOwnerBuffs resumes FOLLOW. No new attack without fresh aggro.
		n.mu.Lock()
		n.farmAggressor = nil
		n.mu.Unlock()
	}
	if b.spell.attack != nil {
		return s.tickFarmAttack(b, now)
	}
	if b.spell.id != 0 {
		if now.Before(b.ready) {
			return nil
		}
		w := b.spell
		b.spell = farmSpell{}
		if !s.ownsCharacter() || distance3(n.location(), at) > float64(w.escape) || !s.game.geo.canSeeTarget(n.location(), at) {
			return nil
		}
		b.mana.spend(now, w.cost)
		return s.farmImpact(n, w, now)
	}
	if check && s.ownsCharacter() && b.nearOwner(at) {
		buffs := n.data.farm.buffs
		active := 0
		for _, w := range buffs {
			if now.Before(s.boosts[w.id].until) {
				active++
			}
		}
		if active < len(buffs)*2/3 {
			if out := s.startFarmCast(b, buffs[s.pathRoll(len(buffs))], now); len(out) > 0 {
				return s.send(out...)
			}
		}
	}
	if !check && s.ownsCharacter() && !now.Before(b.think) && distance2(n.location(), at) <= 100 {
		b.think = now.Add(time.Second)
		if msgs := s.farmDefend(b, now); len(msgs) > 0 {
			return s.send(msgs...)
		}
	}
	from := n.location()
	if elapsed <= 0 || distance2(from, at) <= 100 {
		return nil
	}
	// Limit each path search even after long-distance travel.
	goal := at
	if d := distance2(from, at); d > 2800 {
		goal.x = from.x + int32(2800*float64(at.x-from.x)/d)
		goal.y = from.y + int32(2800*float64(at.y-from.y)/d)
		goal.z = from.z
	}
	route := s.game.geo.destinations(from, goal)
	if len(route) == 0 {
		return nil
	}
	path := s.game.geo.segment(from, route[0])
	if len(path) < 2 {
		return nil
	}
	stats := n.data.Stats
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving {
		return nil
	}
	n.travel += elapsed.Seconds() * float64(stats.Run.Speed) * s.game.mods.dexAt(stats.Dex) * n.curseFactor("SPEED_DOWN")
	steps := min(len(path)-1, int(n.travel), int(distance2(from, at)-100))
	n.travel -= math.Trunc(n.travel)
	if steps > 0 {
		to := path[steps]
		n.face(from, to)
		n.moved.Store(&to)
	}
	return nil
}

func (s *play) startFarmCast(b *trainedBeast, w farmSpell, now time.Time) []packet {
	return s.castFarmAt(b, w, now, knownPeer{}, position(s.selected))
}
func (s *play) castFarmAt(b *trainedBeast, w farmSpell, now time.Time, victim knownPeer, to point) []packet {
	n := b.n
	from := n.location()
	if b.spell.id != 0 || now.Before(b.mana.cooldowns[w.id]) || distance3(from, to) > float64(w.reach) || !s.game.geo.canSeeTarget(from, to) {
		return nil
	}
	d, mods := n.data, s.game.mods
	b.mana.recover(now, d.maxMonsterMP(mods), d.Stats.HP.MPRegen)
	if b.mana.mp < float64(w.initial+w.cost) {
		return nil
	}
	speed := max(1, int32(333*factor(&mods.wit, d.Stats.Wit)))
	hit, reuse := max(550, w.hit*333/speed), w.reuse*333/speed
	b.mana.spend(now, w.initial)
	b.mana.cooldowns[w.id] = now.Add(time.Duration(reuse) * time.Millisecond)
	b.ready = now.Add(time.Duration(hit) * time.Millisecond)
	b.spell = w
	target := s.actor.id
	var recipient *participant
	if victim.actor != nil {
		b.victim = victim
		b.generation = s.actor.view.Load().generation
		target = victim.actor.id
		if victim.actor != s.actor {
			recipient = victim.actor
		}
	}
	use := packet{0x48}.ints(n.id, target, w.id, w.level, hit, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z)
	launch := packet{0x76}.ints(n.id, w.id, w.level, 1, target)
	s.queueVisualAt(from, to, &animation{mob: n, recipient: recipient, msg: use, launch: launch})
	return []packet{use, launch}
}

func (s *play) farmRescue(now time.Time) []packet {
	if s.career == nil || s.career.trained == nil || !s.ownsCharacter() {
		return nil
	}
	b := s.career.trained
	if b.owner != s.actor || b.spell.id != 0 || !b.nearOwner(position(s.selected)) || !s.careerOwns(b.n, 631, now) || b.n.health(now, 0) <= 0 {
		return nil
	}
	ratio := s.health / s.base().hp
	if ratio >= .5 {
		return nil
	}
	chance := 1
	if ratio < .25 {
		chance++
	}
	if s.pathRoll(5) >= chance {
		return nil
	}
	return s.startFarmCast(b, b.n.data.farm.recovery, now)
}

func (s *play) farmImpact(n *npc, w farmSpell, now time.Time) error {
	switch w.id {
	case 5195:
		d := n.data
		magic := math.Trunc(d.Stats.Attack.Magic) * math.Pow(factor(&s.game.mods.intel, d.Stats.Int)*float64(d.Level+89)/100, 2)
		if !s.blocksInstantRecovery(now) {
			s.health = s.recoverHP(s.base().hp, (&attackSkill{heal: w.amount}).restoration(magic, 1))
		}
		return s.send(s.vitals())
	case 5200:
		t, _, _ := s.attributes()
		if !s.blocksInstantRecovery(now) {
			s.restoreManaByLevel(t, w.amount, w.magicLevel)
		}
		return s.send(s.mana())
	default:
		w.until = now.Add(w.duration)
		if s.applyModifier(now, w.herbEffect) {
			return s.send(s.effects(now), s.info())
		}
		return nil
	}
}
