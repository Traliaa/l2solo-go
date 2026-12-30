package interlude

import (
	"math"
	"time"
)

// Guard casts belong to a spawn. Each affected connection consumes its own
// result under the spawn lock, without writing another session's character.
type guardCast struct {
	pool                    monsterMagic
	finish, reuse, nextScan time.Time
	targets                 map[*participant]flameVictim
	friend                  *npc
}

func (m *castleMap) guardSkill(d *npcData) *attackSkill {
	for _, r := range d.SkillList {
		if r.ID == 4026 || r.ID == 4027 {
			a := m.Spells[r.ID]
			return &attackSkill{id: r.ID, rank: 1, reach: a[0], hit: a[1], cost: a[2], reuse: a[3], area: a[4], power: a[5], heal: float64(a[6]), magicLevel: a[7], elementPower: a[8], escape: a[9]}
		}
	}
	return nil
}
func (s *play) guardMagic(n *npc, now time.Time, roll func(int32) int32, hit *guardPetHit) (bool, []packet) {
	w, f := n.guardSkill, s.battlefield
	if w == nil || f == nil || n.hp <= 0 || s.game.geo == nil || f.retired.Load() {
		return false, nil
	}
	from, to := n.location(), position(s.selected)
	capacity := n.data.maxMonsterMP(s.game.mods)
	if n.casting == nil {
		n.casting = &guardCast{pool: monsterMagic{mp: capacity}}
	}
	c := n.casting
	c.pool.recover(now, capacity, n.data.Stats.HP.MPRegen)
	ally := f.castle.Defenders[s.actor.clan.id]
	if !c.finish.IsZero() {
		if now.Before(c.finish) {
			return true, nil
		}
		if c.friend != nil {
			other := c.friend
			if other != n && !other.mu.TryLock() {
				return true, nil
			}
			if other.hp > 0 && distance3(from, other.location()) <= float64(w.escape) && s.game.geo.canSeeTarget(from, other.location()) {
				other.hp = min(other.maxHP, other.hp+int32(other.receivedHeal(now, guardHeal(n, w, s.game.mods))))
			}
			if other != n {
				other.mu.Unlock()
			}
			c.friend = nil
			return true, []packet{packet{0x76}.ints(n.id, w.id, 1, 1, other.id)}
		}
		if victim, ok := c.targets[s.actor]; ok {
			delete(c.targets, s.actor)
			v := s.actor.view.Load()
			if v == nil || v.generation != victim.generation || ally != (w.id == 4027) || !now.Before(c.reuse) {
				return true, nil
			}
			visible := func(pos point) bool {
				return distance3(from, pos) <= float64(w.escape) && s.game.geo.canSeeTarget(from, pos)
			}
			var out []packet
			if victim.pet != 0 && s.guardPetAlive() && s.pet.id == victim.pet && visible(s.pet.pos) {
				hit.launch = packet{0x76}.ints(n.id, w.id, 1, 1, s.pet.id)
				out = append(out, s.guardDamage(hit, s.flamePetDamage(n, w, roll, now))...)
			}
			if !victim.player || !visible(to) {
				return true, out
			}
			t, _, _ := s.attributes()
			out = append(out, packet{0x76}.ints(n.id, w.id, 1, 1, s.actor.id))
			if ally {
				if !s.blocksInstantRecovery(now) {
					s.health = s.recoverHP(t.hp, guardHeal(n, w, s.game.mods))
				}
				return true, append(out, s.vitals())
			}
			return true, append(out, s.npcMagicHit(n, w, t, now, roll)...)
		}
	}
	cost := n.spellCost(now, w.cost, true)
	if n.curses["SILENCE_ALL"].npcCurse != nil || now.Before(c.reuse) || now.Before(n.ready) || n.victim != nil || n.petBlow != 0 || c.pool.mp < float64(cost) {
		return false, nil
	}
	var friend *npc
	target := s.actor.id
	if w.id == 4027 {
		t, _, _ := s.attributes()
		if !(ally && s.health < t.hp*.6 && (s.auto != nil || now.Before(s.woundedUntil)) && n.hp > n.maxHP/2 && c.pool.mp > capacity/2 && distance3(from, to) <= float64(w.reach) && roll(100) > 5) {
			if now.Before(c.nextScan) {
				return false, nil
			}
			c.nextScan = now.Add(time.Second)
			if n.hp*3 < n.maxHP*2 {
				friend = n
			} else if c.pool.mp > capacity/2 {
				for _, other := range f.guards {
					if other == n || !alliedGuards(n, other) || distance3(from, other.location()) > float64(w.reach) || !other.mu.TryLock() {
						continue
					}
					low := other.hp > 0 && other.hp*5 < other.maxHP*3 && (other.focus.owner != nil || now.Before(other.woundedUntil))
					other.mu.Unlock()
					if low && roll(100) > 5 && s.game.geo.canSeeTarget(from, other.location()) {
						friend = other
						break
					}
				}
			}
			if friend == nil {
				return false, nil
			}
			target, to = friend.id, friend.location()
		}
	} else if ally || !s.guardHostile(n) || n.focus.owner != s.actor {
		return false, nil
	}
	if w.id == 4026 && n.focus.pet != 0 {
		if s.pet.id != n.focus.pet {
			return false, nil
		}
		to, target = s.pet.pos, s.pet.id
	}
	if distance3(from, to) > float64(w.reach) || !s.game.geo.canSeeTarget(from, to) {
		return false, nil
	}
	c.friend = friend
	c.targets = map[*participant]flameVictim{}
	if friend == nil {
		if w.area > 0 {
			radius := s.base().radius[s.selected.Sex]
			if target != s.actor.id {
				radius = s.pet.template.npc.Radius.Value
			}
			c.targets = s.flameTargets(from, to, float64(w.area)+radius)
			if len(c.targets) == 0 {
				return false, nil
			}
		} else if v := s.actor.view.Load(); v != nil {
			c.targets[s.actor] = flameVictim{generation: v.generation, player: true}
		} else {
			return false, nil
		}
	}
	n.attackTimeout = now.Add(30 * time.Second)
	c.pool.spend(now, cost)
	speed := max(1, int32(333*factor(&s.game.mods.wit, n.data.Stats.Wit)*n.curseFactor("vortexCast")))
	cast, reuse := max(550, w.hit*333/speed), w.reuse*333/speed
	c.finish = now.Add(time.Duration(cast) * time.Millisecond)
	c.reuse = now.Add(time.Duration(reuse) * time.Millisecond)
	n.ready = c.finish
	use := packet{0x48}.ints(n.id, target, w.id, 1, cast, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z)
	// The owner resolves the impact separately. Observers need both
	// packets at cast start and must never receive the owner's HP updates.
	if w.id == 4026 && n.focus.pet != 0 && c.targets[s.actor].pet == target {
		s.queueVisualAt(from, to, &animation{mob: n, guardPet: target, msg: use, launch: packet{0x76}.ints(n.id, w.id, 1, 1, target)})
	}
	return true, []packet{use}
}
func (n *npc) cancelGuardCast() {
	if c := n.casting; c != nil {
		c.targets = nil
		c.friend = nil
		c.finish = time.Time{}
	}
}
func guardHeal(n *npc, w *attackSkill, mods *statMods) float64 {
	d := n.data
	magic := n.curseFactor("MA_DOWN") * math.Trunc(d.Stats.Attack.Magic) * math.Pow(factor(&mods.intel, d.Stats.Int)*float64(d.Level+89)/100, 2)
	return w.heal + math.Sqrt(2*magic)
}

// Capture player and companion independently. A later summon must not inherit
// a spell aimed at a previous pet, even if the owner stayed in the same cell.
type flameVictim struct {
	generation uint64
	player     bool
	pet        int32
}

func (s *play) flameTargets(from, center point, radius float64) map[*participant]flameVictim {
	s.publishPeer()
	targets := map[*participant]flameVictim{}
	check := func(a *participant, v *peerView) {
		if v == nil || v.dead || s.battlefield.castle.Defenders[v.clanID] {
			return
		}
		hit := func(p point, r float64) bool {
			return distance3(center, p) <= radius+r && s.game.geo.canSeeTarget(from, p)
		}
		t := flameVictim{generation: v.generation, player: hit(v.point, v.radius)}
		if v.pet.id != 0 && !v.pet.dead && !v.petDead && hit(v.pet.pos, v.pet.template.npc.Radius.Value) {
			t.pet = v.pet.id
		}
		if t.player || t.pet != 0 {
			targets[a] = t
		}
	}
	check(s.actor, s.actor.view.Load())
	for _, peer := range s.peers {
		check(peer.actor, peer.areaView())
	}
	return targets
}
func (s *play) flamePetDamage(n *npc, w *attackSkill, roll func(int32) int32, now time.Time) int32 {
	d := n.data
	pet := s.pet.template.npc
	magic := n.curseFactor("MA_DOWN") * math.Trunc(d.Stats.Attack.Magic) * math.Pow(factor(&s.game.mods.intel, d.Stats.Int)*float64(d.Level+89)/100, 2)
	var def float64
	level := pet.Level
	if s.guardCareerPet() {
		def = s.petStats(now).mDef
		level, _ = s.career.pet.xp.stats(s.pet.template)
	} else {
		def = s.companionStats(now).mDef
	}
	raw := 91 * math.Sqrt(magic) * float64(w.power) / max(1, def)
	if float64(roll(100)) >= 100-math.Round(math.Pow(1.3, float64(level-w.magicLevel))) {
		raw /= 2
	} else if roll(1000) < int32(10*n.curseFactor("mCritRate")) {
		raw *= 3
	}
	return int32(raw * s.servitorElementFactor(d.attackPowers(), w, now))
}
