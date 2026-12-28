// CT0 Attackable.addDamageHate, Creature.doAttackHitSimple and Formulas.
// Passive starting monsters are driven by their current opponent's game tick.
package interlude

import (
	"l2solo/internal/storage"
	"math"
	"math/rand/v2"
	"time"
)

type homeLeg struct {
	steps   int
	heading int32
}

type battle struct {
	chaos                   raidChaos
	magic                   *monsterMagic
	spoil                   *spoilClaim
	curses                  map[string]appliedCurse
	homeLegs                []homeLeg
	facing                  int32
	turned                  bool
	bowEffects              *activeBowTraits // Owned by this spawn, guarded by npc.mu.
	running                 bool             // Active ground chase, guarded by npc.mu.
	homePath                []point
	weakness                attackModifier
	weakUntil               time.Time
	resolving               bool
	damage, hate            map[*participant]int64
	regen, ready, hit, step time.Time
	fraction, travel        float64
	victim                  *participant
	amount                  int32
}

// Called under npc.mu when starting an attack or moving along a segment.
func (n *npc) face(from, to point) {
	n.facing, n.turned = combatHeading(from, to), true
}

func (n *npc) pose() (point, int32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.turned {
		return n.location(), n.facing
	}
	return n.location(), n.heading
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
	return s.landMeasured(n, now, damage, overHit, nil)
}

// Capture effective damage while owning the target lock. A lost race for
// the last hit must not heal a second caster.
func (s *play) landMeasured(n *npc, now time.Time, damage int32, overHit bool, applied *int32) error {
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
	if applied != nil {
		*applied = min(damage, n.hp)
	}
	delete(n.curses, "SLEEP")
	if n.damage == nil {
		n.damage = map[*participant]int64{}
	}
	if n.hate == nil {
		n.hate = map[*participant]int64{}
	}
	n.damage[s.actor] += int64(damage)
	n.hate[s.actor] += int64(damage) * 100 / int64(n.data.Level+7)
	if n.regen.IsZero() {
		n.regen = now.Add(regenPeriod)
	}
	if damage < n.hp {
		if n.homePath != nil {
			n.homePath, n.homeLegs = nil, nil
			n.step = time.Time{}
			n.travel = 0
		}
		n.hp -= damage
		n.mu.Unlock()
		if n.raid != nil {
			n.raid.assist(n, s.actor)
		}
		s.game.catchSpeech(n, 1, "")
		return nil
	}
	var finisher *participant
	if overHit {
		finisher = s.actor
	}
	rates := s.game.rates.current()
	shares, owner := n.splitRated(finisher, damage-n.hp, rates)
	var death *storage.CommitRaidDeathParams
	if n.raid != nil && n.raid.boss == n {
		delay := time.Duration(n.raid.minMS+rand.Int32N(n.raid.spanMS)) * time.Millisecond
		death = &storage.CommitRaidDeathParams{BossID: n.data.ID, KilledMs: now.UnixMilli(), RespawnMs: now.Add(delay).UnixMilli()}
	}
	n.resolving = true
	n.mu.Unlock()
	firstKill := (n.data.ID == 18342 || n.data.ID == 20001) && s.quest.Stage == 1
	settle := func(err error) error {
		n.mu.Lock()
		n.resolving = false
		if err != nil {
			n.damage[s.actor] -= int64(damage)
			n.hate[s.actor] -= int64(damage) * 100 / int64(n.data.Level+7)
			if n.damage[s.actor] == 0 {
				delete(n.damage, s.actor)
				if n.hate[s.actor] == 0 {
					delete(n.hate, s.actor)
				}
			}
			n.mu.Unlock()
			return err
		}
		n.homePath, n.homeLegs = nil, nil
		n.hp = 0
		spoiledByKiller := n.spoil != nil && n.spoil.owner == s.actor.id
		if n.spoil != nil {
			n.rollSpoil(s.base().level, rand.Float64, rand.Int32N)
		}
		if death != nil {
			n.raid.hideUntil(time.UnixMilli(death.RespawnMs))
		} else if n.raid != nil {
			n.raid.deathLocked(n, now, rand.Int32N)
		} else if n.respawn > 0 {
			n.revive = now.Add(n.respawn)
		}
		n.mu.Unlock()
		s.game.catchSpeech(n, 1, "")
		s.game.catchSpeech(n, 2, "")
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
		// A hit queued before the summon's deadline may land after despawn.
		summonExpired := false
		if n.data.ID == 27045 || n.data.ID == 27056 || n.data.ID == 27058 {
			_, live := s.game.spirits.claim(n, now)
			summonExpired = !live
		}
		if oracleMob(n.data.ID) {
			s.game.removeOracle(n)
		}
		if s.game.report.ElvenMystics && (s.journal[408] > 0 && mageHunt(n.data.ID) || s.journal[409] > 0 && oracleMob(n.data.ID)) {
			if err := s.mageKill(n.data.ID); err != nil {
				return err
			}
		}
		// CT0 Attackable.doDie credits the killer, independently of loot ownership.
		if s.duty != nil && s.game.report.PaladinTrials && (s.journal[217] > 0 && (trialField(n.data.ID) || n.data.ID == 27120 || n.data.ID == 27121) || s.journal[226] > 0 && trialSummon(n.data.ID) && n.data.ID >= 27123) {
			s.duty.pending = append(s.duty.pending, dutyKill{now.Add(2500 * time.Millisecond), n.data.ID, n.location()})
		}
		if s.duty != nil && s.journal[212] > 0 && (dutyHunt(n.data.ID) || n.data.ID == 27119) {
			s.duty.pending = append(s.duty.pending, dutyKill{now.Add(2500 * time.Millisecond), n.data.ID, n.location()})
		}
		if s.knight != nil && s.journal[402] > 0 && s.selected.ClassID == 0 && knightHunt(n.data.ID) {
			s.knight.pending = append(s.knight.pending, knightKill{now.Add(2500 * time.Millisecond), n.data.ID})
		}
		if s.game.wing != nil && s.journal[420] > 0 {
			if err := s.wingKill(n); err != nil {
				return err
			}
		}
		if s.game.wolf != nil && s.journal[419] == 1 {
			if _, ok := wolfHunts[n.data.ID]; ok {
				if err := s.wolfEvent(nil, wolfEvent{npc: n.data.ID, action: pathKill}); err != nil {
					return err
				}
			}
		}
		if !summonExpired && s.game.report.ShamanScavenger {
			if err := s.northernKill(n, spoiledByKiller); err != nil {
				return err
			}
		}
		if !summonExpired && s.game.report.OrcPaths && s.selected.ClassID == 44 {
			if err := s.orcKill(n); err != nil {
				return err
			}
		}
		if s.game.report.DarkMystics && s.selected.ClassID == 38 {
			if err := s.darkMysticKill(n.data.ID); err != nil {
				return err
			}
		}
		if s.game.report.DarkFighters && s.selected.ClassID == 31 {
			var q int32
			switch n.data.ID {
			case 20049, 20038, 20043:
				q = 410
			case 20369, 27036:
				q = 411
			}
			if q != 0 && s.journal[q] > 0 {
				if err := s.fighterEvent(q, pathEvent{npc: n.data.ID, cmd: pathKill}, nil); err != nil {
					return err
				}
			}
		}
		if s.game.pathPages != nil && (s.journal[401] > 0 || s.journal[403] > 0 || s.journal[406] > 0 || s.journal[407] > 0) && (pathMob(n.data.ID) || elvenMob(n.data.ID)) {
			if err := s.fighterKill(n.data.ID); err != nil {
				return err
			}
		}
		if s.journal[405] == 1 && s.game.clericPages != nil && clericMob(n.data.ID) {
			if err := s.clericEvent(n.data.ID, clericKill, nil); err != nil {
				return err
			}
		}
		if s.game.wizardPages != nil && s.journal[404] > 0 {
			if err := s.wizardKill(n.data.ID); err != nil {
				return err
			}
		}
		return s.tutorialKill(n, now)
	}
	// Tutorial progress and its XP must stay in the same transaction.
	if death == nil && s.writes != nil && !firstKill && len(shares) > 0 {
		s.writes.kills = append(s.writes.kills, pendingKill{n, shares, settle})
		return nil
	}
	return settle(s.award(shares, firstKill, death))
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
	return s.respondWithRoll(n, now, rand.Int32N)
}
func (s *play) respondWithRoll(n *npc, now time.Time, roll func(int32) int32) error {
	if s.health <= 0 || !n.combatResponder() {
		return nil
	}
	guard := n.raid != nil && n != n.raid.boss
	var leader point
	var running bool
	if guard {
		b := n.raid.boss
		b.mu.Lock()
		leader, running = b.location(), b.running
		b.mu.Unlock()
	}
	n.mu.Lock()
	if n.resolving || n.hp == 0 || (!guard && len(n.hate) == 0 && n.homePath == nil && (n.magic == nil || len(n.magic.targets) == 0)) {
		n.mu.Unlock()
		return nil
	}
	n.tickCurses(now)
	if _, sleep := n.curses["SLEEP"]; sleep {
		n.running = false
		if n.magic != nil {
			n.magic.target = nil
			n.magic.targets = nil
		}
		n.mu.Unlock()
		return nil
	}
	// An observer may have resolved the same cast earlier in this frame.
	if n.magic != nil && !n.magic.resolved.IsZero() && !now.After(n.magic.resolved) {
		n.mu.Unlock()
		return nil
	}
	if n.magic != nil && len(n.magic.targets) > 0 {
		out := s.finishAreaPoison(n, now, roll)
		n.mu.Unlock()
		return s.send(out...)
	}
	enemy := n.enemy()
	if n.raid != nil && enemy != nil {
		enemy = n.reconsiderRaid(enemy, now, roll)
	}
	if len(n.hate) == 0 {
		if n.magic != nil {
			n.magic.target = nil
		}
		if guard {
			s.followBoss(n, leader, running, now, roll)
		} else {
			s.walkHome(n, now)
		}
		n.mu.Unlock()
		return nil
	}
	var dmg int32
	if n.victim == s.actor && !now.Before(n.hit) {
		dmg = n.amount
		n.victim = nil
	}
	if n.magic != nil && n.magic.target != nil {
		if pos := n.magic.target.here.Load(); pos == nil || !nearCell(cellID(pos.point), cellID(n.location())) {
			n.magic.target = nil
		} else if n.magic.target == s.actor {
			out := s.finishMonsterDot(n, now, roll)
			n.mu.Unlock()
			return s.send(out...)
		} else {
			n.mu.Unlock()
			return nil
		}
	}
	var msg, block packet
	var from point
	if enemy == s.actor && !now.Before(n.ready) && s.health > float64(dmg) {
		from = n.location()
		msg = s.beginMonsterDot(n, now, roll)
		if msg == nil {
			msg, block = s.counterWithRoll(n, now, roll)
		}
	}
	n.mu.Unlock()
	var out []packet
	if dmg > 0 {
		// PlayerStatus.reduceHp reports the full hit before clamping HP.
		out = append(out, packet{0x64}.ints(36, 2, 0).text(n.data.Name).ints(1, dmg))
		out = append(out, s.monsterDamage(float64(dmg), now, roll)...)
	}
	if block != nil {
		out = append(out, block)
	}
	if msg != nil {
		out = append(out, msg)
	}
	if err := s.send(out...); err != nil {
		return err
	}
	if msg != nil && msg[0] != 0x48 {
		s.observeAttack(n, from, position(s.selected), msg)
	}
	return nil
}
func (s *play) counterWithRoll(n *npc, now time.Time, roll func(int32) int32) (packet, packet) {
	c := s.selected
	p, from := position(c), n.location()
	t, _, _ := s.attributes()
	d := n.data.Stats
	a := d.Attack
	dex := s.game.mods.dexAt(d.Dex)
	if fear, ok := n.curses["TURN_FLEE"]; ok {
		if now.Sub(n.step) >= 100*time.Millisecond {
			path := s.game.geo.segment(from, fear.away)
			n.travel += now.Sub(n.step).Seconds() * float64(d.Run.Speed) * dex * n.curseFactor("SPEED_DOWN")
			n.step = now
			i := min(len(path)-1, int(n.travel))
			n.travel -= math.Trunc(n.travel)
			if i > 0 {
				to := path[i]
				n.face(from, to)
				n.moved.Store(&to)
				n.running = i < len(path)-1
			}
		}
		return nil, nil
	}
	reach := float64(a.Reach) + t.radius[c.Sex] + n.data.Radius.Value
	if distance3(from, p) > reach {
		if n.step.IsZero() {
			n.running = false
			n.step = now
			return nil, nil
		}
		if now.Sub(n.step) < 100*time.Millisecond {
			return nil, nil
		}
		n.running = false
		elapsed := now.Sub(n.step).Seconds()
		n.step = now
		route := s.game.geo.destinations(from, p)
		if len(route) == 0 {
			return nil, nil
		}
		path := s.game.geo.segment(from, route[0])
		if len(path) < 2 {
			return nil, nil
		}
		n.travel += elapsed * float64(d.Run.Speed) * dex * n.curseFactor("SPEED_DOWN")
		i := min(len(path)-1, int(n.travel))
		n.travel -= math.Trunc(n.travel)
		if i == 0 {
			return nil, nil
		}
		to := path[i]
		n.face(from, route[0])
		n.running = i < len(path)-1
		n.moved.Store(&to)
		return nil, nil // syncNPCs broadcasts the movement to every observer.
	}
	n.running = false
	n.step = time.Time{}
	if !s.game.geo.canMoveToTarget(from, p, geoPolicy{avoidObstructed: true, pathfinding: true}) {
		return nil, nil
	}
	// Creature.doAttack turns before the miss roll.
	n.face(from, p)
	period := 500000 / max(1, int32(math.Round(float64(a.Speed)*dex*n.curseFactor("ATTACK_TIME_UP"))))
	n.ready = now.Add(time.Duration(period) * time.Millisecond)
	n.hit = now.Add(time.Duration(period/2) * time.Millisecond)
	n.victim = s.actor
	n.amount = 0
	mod, bonus := s.game.bonus.condition(from, &npc{point: p, heading: c.Heading}, gameMinutes(s.game.reference, now) < 360)
	flags := byte(0)
	var block packet
	if hitRate(accuracy(d.Dex, n.data.Level, a.Hit), t.evasion, mod) < int(roll(1000)) {
		flags = 128
	} else {
		shield := s.bag().blockMelee(p, c.Heading, from, t, roll)
		if int32(math.Round(float64(a.Critical)*dex*10)) > roll(1000) {
			flags |= 32
		}
		if shield.perfect {
			flags |= 0x40
			block = packet{0x64}.ints(1281, 0)
			n.amount = 1
		} else {
			if shield.success {
				flags |= 0x40
				block = packet{0x64}.ints(111, 0)
			}
			power := math.Trunc(a.Power) * factor(&s.game.mods.str, d.Str) * float64(n.data.Level+89) / 100
			damage := 76 * n.attackPower(power, now) * bonus / math.Max(1, t.defence+float64(shield.defence))
			if flags&32 != 0 {
				damage *= 2
			}
			// CT0 0.1.27 Creature.getRandomDamageMultiplier. An armed NPC
			// has no inventory stat functions, so unmodified RANDOM_DAMAGE is
			// zero and Rnd.get(0, 0) consumes no draw. Player.ini enables two rolls.
			if !n.data.armed {
				spread := 5 + int32(math.Sqrt(float64(n.data.Level)))
				damage *= rollFactor(spread, roll)
				damage *= rollFactor(spread, roll)
			}
			n.amount = autoPhysicalDamage(damage)
		}
	}
	return packet{5}.ints(n.id, c.ObjectID, n.amount).bytes(flags).ints(from.x, from.y, from.z).short(0).ints(p.x, p.y, p.z), block
}

// CT0 AttackableAI.thinkActive and Attackable.returnHome. Normal monsters only.
// Require a complete ground route. Caller holds n.mu across observer ticks.
func (s *play) walkHome(n *npc, now time.Time) {
	const maxDriftRange = 300 // 0.1.27 NPC.ini
	if n.homePath == nil {
		n.running = false
		n.victim = nil
		n.step = time.Time{}
		n.travel = 0
		from := n.location()
		geo := s.game.geo
		if distance2(from, n.point) <= maxDriftRange || n.data.Stats.Walk.Speed <= 0 || geo == nil {
			return
		}
		n.homePath, n.homeLegs = geo.monsterHomePath(from, n.point)
		if len(n.homePath) == 0 {
			return
		}
		n.facing, n.turned = n.homeLegs[0].heading, true
		n.step = now
		return
	}
	s.advanceReturn(n, now, float64(n.data.Stats.Walk.Speed))
}

// CT0 AttackableAI.thinkActive. Raid minions have a leader, not a fixed
// spawn of their own. Follow beyond 500 using the leader's movement mode.
func (s *play) followBoss(n *npc, leader point, running bool, now time.Time, roll func(int32) int32) {
	n.victim = nil
	n.running = running
	if n.homePath == nil {
		from := n.location()
		n.step = time.Time{}
		n.travel = 0
		if s.game.geo == nil || distance2(from, leader) <= 500 {
			return
		}
		dst := raidOffset(leader, 30, 500, roll)
		n.homePath, n.homeLegs = s.game.geo.monsterHomePath(from, dst)
		if len(n.homePath) == 0 {
			return
		}
		n.facing, n.turned = n.homeLegs[0].heading, true
		n.step = now
		return
	}
	speed := n.data.Stats.Walk.Speed
	if running {
		speed = n.data.Stats.Run.Speed
	}
	s.advanceReturn(n, now, float64(speed))
}

func (s *play) advanceReturn(n *npc, now time.Time, speed float64) {
	if !now.After(n.step) {
		return
	}
	n.travel += now.Sub(n.step).Seconds() * speed * s.game.mods.dexAt(n.data.Stats.Dex)
	n.step = now
	if n.travel >= float64(len(n.homePath)-1) {
		end := n.homePath[len(n.homePath)-1]
		n.facing, n.turned = n.homeLegs[len(n.homeLegs)-1].heading, true
		if end == n.point {
			n.moved.Store(nil)
		} else {
			n.moved.Store(&end)
		}
		n.homePath, n.homeLegs = nil, nil
		n.step = time.Time{}
		n.travel = 0
		return
	}
	if i := int(n.travel); i > 0 {
		// Use actual waypoints, not the rounded one-unit samples.
		left := i
		for left >= n.homeLegs[0].steps {
			left -= n.homeLegs[0].steps
			n.homeLegs = n.homeLegs[1:]
		}
		n.homeLegs[0].steps -= left
		n.facing, n.turned = n.homeLegs[0].heading, true
		n.homePath = n.homePath[i:]
		n.travel -= float64(i)
		to := n.homePath[0]
		n.moved.Store(&to)
	}
}

// CT0 Creature.moveToLocation: a ground NPC searches after losing more
// than 15 units to clipping. Keep the exact spawn instead of the cell centre.
func (r *region) monsterHomePath(from, home point) ([]point, []homeLeg) {
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	if r.canMoveToTarget(from, home, policy) {
		path := r.segment(from, home)
		if len(path) < 2 {
			return nil, nil
		}
		return path, []homeLeg{{len(path) - 1, combatHeading(from, home)}}
	}
	// Ledge movement is outside this ground case.
	if absDelta(from.z, home.z) > 100 {
		return nil, nil
	}
	clipped := r.getValidLocation(from, home, policy)
	if distance2(from, home)-distance2(from, clipped) <= 15 {
		return nil, nil
	}
	turns := r.findPath(from, home, false)
	if len(turns) < 2 {
		turns = r.nearestHomeTurns(from, home)
		if len(turns) < 2 {
			return nil, nil
		}
	} else {
		turns[len(turns)-1] = home
	}
	path := []point{from}
	legs := make([]homeLeg, 0, len(turns))
	for _, to := range turns {
		segment := r.segment(from, to)
		if len(segment) < 2 {
			return nil, nil
		}
		// Check the actual cell crossings after rounding, including the
		// last leg to the exact spawn rather than the centre of its cell.
		prev := from
		for _, pos := range segment[1:] {
			if pos.x>>4 != prev.x>>4 || pos.y>>4 != prev.y>>4 {
				if !r.canMoveToTarget(prev, pos, geoPolicy{}) || !r.anyDirection(pos.x>>4, pos.y>>4, pos.z) {
					return nil, nil
				}
			}
			prev = pos
		}
		legs = append(legs, homeLeg{len(segment) - 1, combatHeading(from, to)})
		path = append(path, segment[1:]...)
		from = to
	}
	return path, legs
}

// Creature.moveToLocation samples a 500-unit grid for Attackables. Strict
// improvement preserves X-then-Y order on ties. Use the final node's height.
func (r *region) nearestHomeTurns(from, home point) []point {
	const stride = 500
	margin := int32(min(stride, max(absDelta(from.x, home.x), absDelta(from.y, home.y))))
	best := math.Inf(1)
	var chosen []point
	for x := min(from.x, home.x) - margin; x < max(from.x, home.x)+margin; x += stride {
		for y := min(from.y, home.y) - margin; y < max(from.y, home.y)+margin; y += stride {
			dest := point{x, y, home.z}
			dist := distance2(dest, home)
			if dist >= best || dist == 0 {
				continue
			}
			turns := r.findPath(from, dest, false)
			if len(turns) > 1 {
				best = dist
				chosen = turns
				last := &chosen[len(chosen)-1]
				last.x, last.y = x, y
			}
		}
	}
	return chosen
}
