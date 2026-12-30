package interlude

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Commands bind to the skill and level declared by the current NPC, never
// to a skill ID supplied by the client.
type companionPower struct {
	CoolTime, AbnormalLevel, Ticks                            int32
	StaticReuse                                               bool
	ID, Rank, HitTime, ReuseDelay                             int32
	CastRange, EffectRange, AffectRange                       int32
	MPConsume, MPInitialConsume, HPConsume                    int32
	MagicLevel, AbnormalTime, ActivateRate, Power, BlowChance int32
	Magic                                                     bool
	Target, Group                                             string
	Stats                                                     map[string]float64
	Dispel                                                    []string
}
type companionCast struct {
	w      *companionPower
	field  *NobleField
	target *npc
	ally   *participant
	finish time.Time
}

// Living Worlds Creature.beginCast uses 300 for physical casts, but 333 for reuse.
func (w *companionPower) timing(speed int32) (int32, int32) {
	speed = max(1, speed)
	base := w.HitTime + w.CoolTime
	scale := 300.0
	if w.Magic {
		scale = 333
	}
	hit := int32(float64(base) / float64(speed) * scale)
	if w.Magic && base > 550 {
		hit = max(hit, 550)
	} else if base >= 500 {
		hit = max(hit, 500)
	}
	reuse := w.ReuseDelay
	if !w.StaticReuse {
		reuse = int32(float32(reuse) * (333 / float32(speed)))
	}
	return hit, reuse
}

func (s *play) powerTarget(c *companionCast, finish bool, now time.Time) (point, int32, bool) {
	w := c.w
	src := s.pet.pos
	reach := w.CastRange
	if finish {
		reach = w.EffectRange
	}
	switch w.Target {
	case "AURA":
		return src, s.pet.id, s.battlefield != nil && s.inSiege(s.battlefield)
	case "SELF", "PARTY":
		return src, s.pet.id, true
	case "OWNER_PET":
		c.ally = s.actor
	}
	if c.ally != nil {
		a := c.ally
		pos := position(s.selected)
		if a != s.actor {
			v := a.view.Load()
			s.game.mu.Lock()
			same := s.actor.roster() != nil && a.roster() == s.actor.roster()
			s.game.mu.Unlock()
			if !same || v == nil || v.dead || a.here.Load() == nil {
				return point{}, 0, false
			}
			pos = v.point
		}
		return pos, a.id, distance3(src, pos) <= float64(reach) && s.game.geo.canSeeTarget(src, pos)
	}
	n := c.target
	if n == nil || s.visible[n.id] != n {
		return point{}, 0, false
	}
	pos := n.location()
	if w.Target == "AREA_CORPSE_MOB" {
		if distance3(src, pos) > float64(reach) || !s.game.geo.canSeeTarget(src, pos) {
			return point{}, 0, false
		}
		return pos, n.id, s.consumeBodyAt(n, src, now, reach, finish)
	}
	return pos, n.id, s.guardHostile(n) && n.health(now, 0) > 0 && distance3(src, pos) <= float64(reach)+n.data.Radius.Value+s.pet.template.npc.Radius.Value && s.game.geo.canSeeTarget(src, pos)
}
func (s *play) castCompanion(w *companionPower, now time.Time) error {
	fail := func() error { return s.send(packet{37}) }
	if !s.ownsCharacter() || s.health <= 0 || s.pet.dead || s.pet.id == 0 || s.game.geo == nil || s.stall != nil || s.actor.match.Load() != nil || s.mount != 0 {
		return fail()
	}
	if err := s.syncCastle(now); err != nil {
		return err
	}
	if err := s.maintainServitor(now); err != nil {
		return err
	}
	p := &s.companion
	if s.pet.id == 0 || !s.pet.servitor() && (!s.hasPetControl() || s.pet.template.npc.Level > s.base().level+20) || p.cast != nil || !p.hit.IsZero() || now.Before(p.ready) || now.Before(p.reuse[w.ID]) || p.mp < w.MPConsume+w.MPInitialConsume || p.hp <= w.HPConsume {
		return fail()
	}
	c := &companionCast{w: w, field: s.battlefield, target: s.visible[s.target]}
	if w.ID == 4707 {
		if s.target == s.actor.id {
			c.ally = s.actor
		} else {
			c.ally = s.peers[s.target].actor
		}
		if c.ally == nil {
			return fail()
		}
	}
	if c.ally == nil && (w.Target == "ONE" || w.Target == "AREA" || w.Target == "AREA_CORPSE_MOB" || w.Target == "AURA") && (c.field == nil || c.field.retired.Load() || !s.inSiege(c.field)) {
		return fail()
	}
	to, id, ok := s.powerTarget(c, false, now)
	if !ok {
		return fail()
	}
	p.stop()
	p.mp -= w.MPInitialConsume
	if err := s.persistPet(now, true); err != nil {
		return err
	}
	p.cast = c
	if p.reuse == nil {
		p.reuse = map[int32]time.Time{}
	}
	speed := s.companionStats(now).speed
	if w.Magic {
		speed = int32(math.Round(333 * factor(&s.game.mods.wit, s.pet.template.npc.Stats.Wit) * s.servitorCasting(now)))
	}
	hit, reuse := w.timing(speed)
	c.finish = now.Add(time.Duration(hit) * time.Millisecond)
	p.ready = c.finish
	p.reuse[w.ID] = now.Add(time.Duration(reuse) * time.Millisecond)
	from := s.pet.pos
	return s.send(packet{0x48}.ints(s.pet.id, id, w.ID, w.Rank, hit, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z))
}

func (s *play) finishCompanion(now time.Time, roll func(int) int) error {
	p := &s.companion
	c := p.cast
	if c == nil || now.Before(c.finish) {
		return nil
	}
	p.cast = nil
	w := c.w
	if !s.ownsCharacter() || s.health <= 0 || s.stall != nil || s.actor.match.Load() != nil || s.mount != 0 || s.pet.dead || s.pet.id == 0 || c.field != s.battlefield || c.field != nil && c.field.retired.Load() || p.hp <= w.HPConsume || p.mp < w.MPConsume || !s.pet.servitor() && !s.hasPetControl() {
		return nil
	}
	pos, id, ok := s.powerTarget(c, true, now)
	if !ok {
		return s.send(packet{37})
	}
	p.mp -= w.MPConsume
	p.hp -= w.HPConsume
	x := s.companionStats(now)
	out := []packet{packet{0x76}.ints(s.pet.id, w.ID, w.Rank, 1, id)}
	switch w.ID {
	case 4025:
		if s.blocksInstantRecovery(now) {
			break
		}
		factor := max(0, 100-10*max(0, s.base().level-w.MagicLevel-5))
		s.setMana(min(s.base().mp, float64(s.mp)+w.Stats["power"]*float64(factor)/100))
		out = append(out, s.mana())
	case 4378:
		p.reflect = now.Add(time.Duration(w.AbnormalTime) * time.Second)
	case 4711:
		p.defend = now.Add(time.Duration(w.AbnormalTime) * time.Second)
	case 4713:
		if s.blocksServitorRecovery(now) {
			break
		}
		p.hp = min(s.pet.template.stats["org_hp"], p.hp+int32(w.Stats["power"]+math.Sqrt(x.magic)))
	case 4707:
		heal := w.Stats["power"] + math.Sqrt(x.magic)
		if c.ally == s.actor {
			if !s.blocksInstantRecovery(now) {
				s.health = s.recoverHP(s.base().hp, s.healAmount(heal))
			}
			out = append(out, s.vitals())
		} else {
			q := &c.ally.shields
			q.mu.Lock()
			if v := c.ally.view.Load(); v != nil && !v.dead {
				q.healing += heal
			}
			q.mu.Unlock()
		}
	case 4699, 4700, 4701, 4702, 4703, 4704:
		s.shareCompanionEffect(w, now)
		out = append(out, s.info(), s.effects(now))
	default:
		for _, n := range c.field.guards {
			if w.Target == "ONE" && n != c.target || w.Target != "ONE" && distance3(pos, n.location()) > float64(w.AffectRange)+n.data.Radius.Value || !s.guardHostile(n) || !s.game.geo.canSeeTarget(s.pet.pos, n.location()) {
				continue
			}
			dmg := s.powerHit(n, w, x, now, roll)
			if w.ID == 4260 {
				p.hp = min(s.pet.template.stats["org_hp"], p.hp+int32(float64(dmg)*w.Stats["power"]))
			}
		}
		if w.ID == 4139 {
			out = append(out, s.damageCompanion(p.hp)...)
		}
	}
	if s.pet.id != 0 {
		if err := s.persistPet(now, true); err != nil {
			return err
		}
		out = append(out, s.petInfo())
	}
	return s.send(out...)
}

func (s *play) powerHit(n *npc, w *companionPower, x companionStats, now time.Time, roll func(int) int) int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 {
		return 0
	}
	k := guardFocus{s.actor, s.pet.id}
	n.tickCurses(now)
	level := float64(n.data.Level+89) / 100
	def := n.curseFactor("DEBUFF_NIGHTSHADE") * n.stunDefenceLocked(now)
	var damage int32
	switch w.ID {
	case 4137, 4138, 4139, 4260, 4261, 4712, 5139, 5142:
		md := n.data.Stats.Defence.Magic * factor(&s.game.mods.men, n.data.Stats.Men) * level * def
		hit := 91 * math.Sqrt(x.magic) * float64(w.Power) / max(1, md)
		if roll(100) >= 100-int(math.Round(math.Pow(1.3, float64(n.data.Level-w.MagicLevel)))) {
			hit /= 2
		} else if roll(1000) < s.servitorMagicCritical(now) {
			hit *= 3
		}
		damage = int32(hit)
	case 4068, 4708, 4709, 4710, 5135, 5136, 5138, 5141:
		def *= n.physicalDebuffs(now)
		if w.ID == 4709 && roll(100) >= int(w.BlowChance) {
			return 0
		}
		damage = physicalSkillDamage(x.attack, float64(w.Power), 1, n.data.Stats.Defence.Physical*level*def, 1, false)
	}
	dealt := min(damage, n.hp)
	if damage > 0 {
		n.guardHitLocked(now, damage, k)
	} else {
		n.guardAggro(k, 0, 1)
	}
	if n.hp == 0 || w.AbnormalTime == 0 {
		return dealt
	}
	life := time.Duration(w.AbnormalTime) * time.Second
	put := func(group string, value float64, period time.Duration) {
		n.setCurse(now, &npcCurse{group: group, priority: w.AbnormalLevel, life: life, value: value, period: period}, s.pet.pos, s.game.geo)
	}
	if w.ActivateRate > 0 && roll(100) >= int(w.ActivateRate) {
		return dealt
	}
	switch w.ID {
	case 4259:
		put("POISON", w.Stats["power"], time.Duration(w.Ticks)*666*time.Millisecond)
	case 5140:
		put("ATTACK_TIME_UP", w.Stats["pAtkSpd"], 0)
		put("BLEEDING", w.Stats["power"], time.Duration(w.Ticks)*666*time.Millisecond)
	case 4705, 4706:
		put(w.Group, w.Stats["pDef"], 0)
		if roll(100) < int(w.Stats["chance"]) {
			var top int64
			for _, v := range n.threats {
				top = max(top, v.hate)
			}
			n.guardAggro(k, 0, top+1)
			n.setFocus(k)
		}
	case 4708, 4710, 5138:
		put("STUN", 1, 0)
		n.cancelGuardCast()
		n.victim = nil
		n.petBlow = 0
	case 5137:
		put("ROOT_MAGICALLY", 1, 0)
	}
	return dealt
}
func (n *npc) stunDefence(now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.stunDefenceLocked(now)
}
func (n *npc) stunDefenceLocked(now time.Time) float64 {
	if v, ok := n.curses["STUN"]; ok && now.Before(v.until) && v.value > 0 {
		return v.value
	}
	return 1
}
func (n *npc) shadeDefence(now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	def := n.stunDefenceLocked(now)
	if v, ok := n.curses["DEBUFF_NIGHTSHADE"]; n.castleGuard && ok && now.Before(v.until) {
		def *= v.value
	}
	return def
}
func (w *companionPower) effect(now time.Time) herbEffect {
	h := herbEffect{id: w.ID, level: w.Rank, group: w.Group, priority: w.AbnormalLevel, duration: time.Duration(w.AbnormalTime) * time.Second}
	switch w.ID {
	case 4699:
		h.stat, h.amount = "critRate", w.Stats["critRate"]
	case 4700:
		h.stat, h.amount = "pAtk", w.Stats["pAtk"]
	case 4702:
		h.stat, h.amount = "regMp", w.Stats["regMp"]
	case 4703:
		h.stat, h.amount = "mReuse", w.Stats["mReuse"]
	default:
		h.group = "SUMMON_CURE"
		h.duration = time.Second
	}
	h.until = now.Add(h.duration)
	return h
}
func (s *play) companionCure(w *companionPower) {
	for id, h := range s.boosts {
		if slices.Contains(w.Dispel, h.group) && rand.IntN(100) < int(w.Stats["rate"]) {
			delete(s.boosts, id)
		}
	}
}
func (s *play) shareCompanionEffect(w *companionPower, now time.Time) {
	h := w.effect(now)
	if distance3(position(s.selected), s.pet.pos) <= float64(w.AffectRange) {
		if len(w.Dispel) > 0 {
			s.companionCure(w)
		} else {
			s.applyModifier(now, h)
		}
	}
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	if p := s.actor.roster(); p != nil {
		for _, a := range p.members {
			if a == s.actor {
				continue
			}
			q := &a.shields
			q.mu.Lock()
			if v := a.view.Load(); v != nil && !v.dead && distance3(s.pet.pos, v.point) <= float64(w.AffectRange) {
				q.enqueue(now, shieldDelivery{herbEffect: h, from: s.pet.id})
			}
			q.mu.Unlock()
		}
	}
}
func (s *play) powerStat(id int32, key string, fallback float64) float64 {
	if h, ok := s.boosts[id]; ok && s.game.gludio != nil {
		if w := s.game.gludio.powerIndex[[2]int32{id, h.level}]; w != nil {
			return w.Stats[key]
		}
	}
	return fallback
}
