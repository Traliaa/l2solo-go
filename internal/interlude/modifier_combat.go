// CT0 EffectList, Formulas.calcEffectChance, Skill and PlayerConfig. See NOTICE.
package interlude

import (
	"math"
	"time"
)

func (n *npc) weaken(now time.Time, m attackModifier) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || now.Before(n.weakUntil) && m.priority < n.weakness.priority {
		return
	}
	if c, ok := n.curses["PA_DOWN"]; ok && now.Before(c.until) {
		if m.priority < c.priority {
			return
		}
		delete(n.curses, "PA_DOWN")
	}
	n.weakness = m
	n.weakUntil = now.Add(m.duration)
}

// Called under n.mu at the start of the swing. Hits already in flight retain
// their announced damage. Resetting battle on respawn also clears weakness.
func (n *npc) attackPower(power float64, now time.Time) float64 {
	if now.Before(n.weakUntil) {
		power *= n.weakness.factor
	}
	return power * n.curseFactor("PA_DOWN")
}

func (w *attackSkill) selfBuff() bool {
	if secondBoon(w.id).ranks > 0 {
		return w.peerShield()
	}
	return resurrectionBlessing(w.id) || w.id == 341 || w.id == 1409 || w.modifier != nil && (w.selfOnly() || memberBlessing(w.id) || protection(w.id) || seedSpell(w.id) || w.id == 1323 || w.id == 1010 || w.id == 1040 || w.id == 1068 || w.id == 1243 || w.id == 1304)
}

func (s *play) canCastModifier(now time.Time, t template, w *attackSkill) bool {
	return s.actor != nil && s.health > float64(w.hpCost) && (w.id != 341 || t.pSpeed > 0) && len(s.pending) == 0 && !now.Before(s.ready) &&
		!now.Before(s.skillReuse[w.id]) && t.mSpeed > 0 && s.mp >= w.initial && s.mp-w.initial >= w.cost
}

func (s *play) castModifier(now time.Time, n *npc, t template, w *attackSkill) error {
	return s.castAt(now, n, t, w, knownPeer{})
}
func (s *play) castAt(now time.Time, n *npc, t template, w *attackSkill, peer knownPeer) error {
	ownServitor := servitorOne(w.id) && s.target != 0 && s.target == s.pet.id && peer.actor == nil && n == nil
	if w.id == 1013 && peer.actor == nil && !ownServitor || ownServitor && !s.validPetCast(s.target, w, now) || !s.canCastModifier(now, t, w) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if w.consumeID != 0 && (w.id == 1401 || w.id == 1402 || resurrectionBlessing(w.id) || w.id == 1409 || memberBlessing(w.id)) {
		if ok, err := s.consumeBlessing(w); !ok || err != nil {
			return err
		}
	} else if w.consumeID != 0 {
		if ok, err := s.payNobleCast(w, t); !ok || err != nil {
			return err
		}
	}
	c := s.selected
	id, to := c.ObjectID, position(c)
	if n != nil {
		id, to = n.id, n.location()
	} else if peer.actor != nil {
		id, to = peer.actor.id, peer.view.point
	} else if ownServitor {
		id, to = s.pet.id, s.pet.pos
	}
	hit, shot := s.magicCharge(int32(float64(w.hit) * 333 / float64(t.mSpeed)))
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	if w.id == 341 {
		hit = max(500, int32(float64(w.hit)*300/float64(t.pSpeed)))
		reuse = int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
		shot = 1
	}
	if w.id == 1410 {
		reuse = w.reuse
	}
	s.startReuse(w.id, w.rank, now, reuse)
	s.mp -= w.initial
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	h := impact{recipient: peer, target: n, at: s.ready, spell: w, shot: shot}
	if w.heal > 0 && (peer.actor != nil || partyHeal(w.id)) {
		h.witness = s.beginWitness(t, w, peer.actor, now)
	}
	if id != c.ObjectID && peer.actor == nil && n == nil {
		h.servitorID = id
		h.charged = shot > 1
	}
	if partyHeal(w.id) {
		s.capturePartyHeal(&h, now)
	}
	if peer.actor != nil || h.servitorID != 0 || partyHeal(w.id) {
		h.at = s.ready.Add(-shieldFlight)
		h.launch = true
		h.checkSight = hit > 550
	}
	s.pending = []impact{h}
	// Creature.beginCast preserves the heading on self-casts.
	if id != c.ObjectID {
		c.Heading = combatHeading(position(c), to)
	}
	return s.sendCastStart(&s.pending[0], id, to, hit, reuse)
}

func (s *play) sendCastStart(h *impact, id int32, to point, hit, reuse int32) error {
	c, w := s.selected, h.spell
	use := s.partyMagic(packet{0x48}.ints(c.ObjectID, id, w.id, w.rank, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, to.x, to.y, to.z))
	// These paths have one fixed target. Other casts build their
	// launch list at a later stage or have a dedicated delivery path.
	if s.actor != nil && !s.actor.mapBot && s.seat == nil && h.servitorID == 0 && !partyHeal(w.id) &&
		(h.target != nil || w.modifier != nil || w.heal > 0 || w.cure > 0) {
		h.announced = true
		return s.send(use, packet{0x76}.ints(c.ObjectID, w.id, w.rank, 1, id), s.mana())
	}
	return s.send(use, s.mana())
}

func (s *play) modifierImpact(now time.Time, h impact, roll int) error {
	w := h.spell
	c := s.selected
	cancel := func() error { return s.send(packet{0x49}.ints(c.ObjectID)) }
	if s.actor == nil || s.health <= 0 || s.mp < w.cost {
		return cancel()
	}
	if h.servitorID != 0 {
		if secondBoon(w.id).ranks == 0 || !w.peerShield() || s.target != h.servitorID || !s.liveServitor(h.servitorID, now) {
			return cancel()
		}
		return s.servitorImpact(h, now)
	}
	if w.id == 341 && s.health <= float64(w.hpCost) {
		return cancel()
	}
	if w.id == 1324 {
		return s.completeCPMagic(h)
	}
	n := h.target
	id := c.ObjectID
	t, _, _ := s.attributes()
	if h.recipient.actor != nil {
		if !s.deliverShield(now, h) {
			return cancel()
		}
		id = h.recipient.actor.id
	} else if w.id == 1164 {
		if n == nil || n != s.visible[s.target] || n.health(now, 0) == 0 {
			return cancel()
		}
		to := n.location()
		if distance3(position(c), to) > float64(w.escape)+t.radius[c.Sex] || s.game.geo == nil || !s.game.geo.canSeeTarget(position(c), to) {
			return cancel()
		}
		id = n.id
	} else if s.target != id && !w.selfOnly() || !w.selfBuff() || n != nil {
		return cancel()
	}
	s.mp -= w.cost
	if w.id == 341 {
		s.health -= float64(w.hpCost)
	}
	if h.shot > 1 {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	var out []packet
	if !h.announced {
		out = append(out, packet{0x76}.ints(c.ObjectID, w.id, w.rank, 1, id))
	}
	out = append(out, s.mana())
	if w.id == 341 {
		out = append(out, s.vitals())
	}
	m := w.modifier
	if n != nil {
		if float64(roll) < w.curseChance(n.data, t.mods, t.magic, h.shot) {
			n.weaken(now, *m)
		}
	} else if w.id == 1409 && h.recipient.actor == nil {
		s.cleanse(now)
		out = append(out, s.effects(now), s.info())
	} else if h.recipient.actor == nil && s.applyModifier(now, w.buff(now)) {
		if w.id == 341 {
			out = append(out, s.vitals())
		}
		out = append(out, s.effects(now), s.info())
	}
	return s.send(out...)
}

func (w *attackSkill) buff(now time.Time) herbEffect {
	m := w.modifier
	var period time.Duration
	switch w.id {
	case 1229:
		period = 666 * time.Millisecond
	case 441:
		period = 3 * 666 * time.Millisecond
	case 341:
		period = 5 * 666 * time.Millisecond
	}
	return herbEffect{shieldScale: m.shieldScale, period: period, spirit: m.spirit, pvpPhysical: m.pvpPhysical, stealable: w.id != 1164, magicLevel: w.magicLevel, group: m.group, id: w.id, level: w.rank, priority: m.priority, stat: modifierStat(w.id), amount: m.factor, until: now.Add(m.duration)}
}

func (s *play) applyModifier(now time.Time, b herbEffect) bool {
	if s.boosts == nil {
		s.boosts = map[int32]herbEffect{}
	}
	var replaced int32
	// Normal effects of equal or higher abnormal level replace the previous one.
	for key, old := range s.boosts {
		if key != b.id && (b.group == "" || old.group != b.group) {
			continue
		}
		if now.Before(old.until) && (forceEffect(b.id) && old.id == b.id && old.level >= b.level || old.priority > b.priority || old.priority == b.priority && old.until.After(b.until) && b.group == "PD_UP") {
			return false
		}
		replaced = key
		delete(s.boosts, key)
		// CT0 finishes the old MAX_HP_UP before installing its replacement.
		if old.group == "MAX_HP_UP" && (key == 121 || b.id == 121) {
			s.limitAfterChant(key)
		}
	}
	if seedSpell(b.id) {
		s.seeds.add(b.id, b.until)
	}
	if b.id == 341 {
		t, _, _ := s.attributes()
		s.health = s.recoverHP(t.hp, t.hp/2)
	}
	if b.id == 1229 || b.id == 441 || b.id == 341 {
		b.next = now.Add(b.period)
	}
	if resurrectionBlessing(b.id) && b.reviver == "" {
		b.reviver = s.selected.Name
	}
	b.applied = now
	s.boosts[b.id] = b
	if b.id == 342 && s.seat != nil {
		t, _, _ := s.attributes()
		s.matchCP = min(s.matchCP, int32(t.cp))
	}
	if replaced != b.id {
		s.limitAfterChant(replaced)
	}
	return true
}

// Creature.onHitTimer sums ABSORB_DAMAGE_PERCENT before truncating once.
func meleeAbsorption(b map[int32]herbEffect, now time.Time, damage, applied int32) float64 {
	var percent float64
	if now.Before(b[1357].until) {
		percent = 5
	}
	// Preserve existing herb accounting when Vampiric Rage isn't active.
	if !now.Before(b[1268].until) {
		amount := math.Trunc(float64(damage) * percent / 100)
		if h := b[5187]; now.Before(h.until) {
			amount += math.Trunc(float64(applied) * h.amount / 100)
		}
		return amount
	}
	for _, id := range []int32{1268, 5187} {
		if h := b[id]; now.Before(h.until) {
			percent += h.amount
		}
	}
	return math.Trunc(float64(damage) * percent / 100)
}
