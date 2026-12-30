// Adapted from CT0 Formulas.calcPhysDam, calcBlowDamage and calcMagicDam.
// The caller has already resolved the attack from the session's learned skills.
package interlude

import (
	"math"
	"math/rand/v2"
	"time"
)

func (s *play) matchTarget(peer knownPeer) *peerView {
	if peer.actor == nil || s.target != peer.actor.id {
		return nil
	}
	return s.matchOpponent(peer)
}
func (s *play) matchOpponent(peer knownPeer) *peerView {
	if s.seat == nil || s.seat.deferred != nil || s.actor == nil || s.actor.match.Load() != s.seat || peer.actor != s.seat.opponent ||
		peer.actor == nil || peer.view == nil || s.peers[peer.actor.id].actor != peer.actor {
		return nil
	}
	v := peer.actor.view.Load()
	if !v.selectable(position(s.selected)) || v.generation != peer.view.generation || v.shop != nil ||
		v.seat == nil || v.seat.opponent != s.actor || v.seat != peer.actor.match.Load() {
		return nil
	}
	return v
}

func (s *play) startMatchAttack(now time.Time, peer knownPeer, t template, w *attackSkill) error {
	fail := func() error { return s.send(packet{37}) }
	v := s.matchTarget(peer)
	if v == nil || !s.ownsCharacter() || s.sitting || s.stall != nil || s.managing || t.fishingRod || len(s.move.path) != 0 || len(s.pending) != 0 || now.Before(s.ready) || s.game.geo == nil {
		return fail()
	}
	pos := position(s.selected)
	reach := t.reach
	if w != nil {
		if (starterPhysical(w.id) || w.id == 320 || energySkill(w.id) || fighterStrike(w.id)) && !s.canUsePhysical(now, w) {
			return fail()
		}
		// Shield Stun is a pure SHOCK effect. It still requires a shield
		// and must go through matchStrike for resistance and reflection.
		shieldStun := w.id == 92 && w.curse != nil && w.curse.group == "STUN" && w.trait == "SHOCK"
		if !shieldStun && w.id != 320 && !w.dealsPhysicalDamage() && w.id != 342 && w.id != 95 && !controlStrike(w.id) || w.modifier != nil || w.curse != nil && !fighterStrike(w.id) || w.area > 0 && w.id != 320 && !energySkill(w.id) || w.heal > 0 || w.cure > 0 || w.id == 42 || w.id == 254 || now.Before(s.skillReuse[w.id]) || s.mp < w.initial+w.cost {
			return fail()
		}
		reach = w.reach
	}
	if distance2(pos, v.point) > float64(reach)+t.radius[s.selected.Sex]+v.radius || !s.game.geo.canSeeTarget(pos, v.point) {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	var weapon *held
	for i := range s.bag() {
		if s.bag()[i].EquippedSlot == 7 {
			weapon = &s.bag()[i]
			break
		}
	}
	if weapon == nil {
		t.spread = 5 + int32(math.Sqrt(float64(t.level)))
	} else if weapon.def.bow {
		t.pass.weapon = "BOW"
	}
	if w == nil && weapon != nil && weapon.def.bow {
		if ok, e := s.prepareBow(now, *weapon, t.pSpeed, rand.Int32N); e != nil || !ok {
			return e
		}
	}
	if w != nil && energySkill(w.id) && w.consumeID != 0 {
		if err := s.spendEnergyStones(w); err != nil {
			return s.exchangeResult(err)
		}
	}
	s.selected.Heading = combatHeading(pos, v.point)
	b := s.bag()
	var duration, reuse int32
	kind := pvpAttack
	shot := 1
	power := 1.0
	if s.shots.loaded[1] != 0 {
		power = 2
	}
	switch {
	case w == nil:
		duration = 500000 / max(1, t.pSpeed)
	case w.physical():
		kind = pvpPhysical
		duration = max(500, int32(float64(w.hit+w.cool)*300/float64(max(1, t.pSpeed))))
		reuse = int32(float32(w.reuse) * (333 / float32(max(1, t.pSpeed))))
	default:
		kind = pvpMagic
		shot = 2
		duration, power = s.magicCharge(int32(float64(w.hit) * 333 / float64(max(1, t.mSpeed))))
		reuse = int32(float32(w.reuse) * 333 / float32(max(1, t.mSpeed)))
	}
	delay := duration
	if w != nil {
		s.startReuse(w.id, w.rank, now, reuse)
		if starterPhysical(w.id) || w.id == 320 || energySkill(w.id) || fighterStrike(w.id) {
			return s.matchStrike(peer, v, t, w, duration, reuse, b.pvpFactor(kind), now)
		}
		s.mp -= w.initial + w.cost
	} else if weapon == nil || !weapon.def.bow {
		delay /= 2
	}
	s.ready = now.Add(time.Duration(duration) * time.Millisecond)
	var dmg int32
	var flags byte
	mult := b.pvpFactor(kind)
	atHit := kind == pvpMagic && (w.id == 1159 || w.id == 1231 || now.Before(s.boosts[1231].until))
	if !atHit {
		dmg, flags = s.matchDamage(now, t, v, w, kind, power, mult, rand.Int32N)
	}
	if power > 1 && flags&0x80 == 0 {
		if w == nil {
			flags |= 0x10 | shotGrade[s.game.defs[s.shots.loaded[1]].grade]
		}
		if err := s.reload(shot); err != nil {
			return err
		}
	}
	id, target := s.actor.id, peer.actor.id
	anim := packet{5}.ints(id, target, dmg).bytes(flags).ints(pos.x, pos.y, pos.z).short(0).ints(v.x, v.y, v.z)
	if w != nil {
		anim = packet{0x48}.ints(id, target, w.id, w.rank, duration, reuse, pos.x, pos.y, pos.z, 0, v.x, v.y, v.z)
	}
	seat := s.seat
	s.pending = []impact{{at: now.Add(time.Duration(delay) * time.Millisecond), support: func(at time.Time) error {
		current := s.matchTarget(peer)
		if s.health <= 0 || s.seat != seat || current == nil || current.seat != v.seat || !s.game.geo.canSeeTarget(position(s.selected), current.point) {
			return fail()
		}
		if atHit {
			caster, _, _ := s.attributes()
			caster.spread = t.spread
			dmg, flags = s.matchDamage(at, caster, current, w, kind, power, mult, rand.Int32N)
		}
		select {
		case v.seat.hits <- matchHit{damage: dmg, animation: anim, attempt: s.physicalAttempt(t, w, flags)}:
			if w != nil && w.id == 1231 {
				if err := s.applyFlare(w, at); err != nil {
					return err
				}
			}
			if w != nil {
				return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, target))
			}
			return nil
		default:
			return fail()
		}
	}}}
	return s.send(anim, s.mana())
}

func (s *play) matchDamage(now time.Time, t template, v *peerView, w *attackSkill, kind pvpKind, shot, mult float64, roll func(int32) int32) (int32, byte) {
	pos := position(s.selected)
	if h, ok := s.boosts[297]; ok && now.Before(h.until) && kind != pvpMagic && h.pvpPhysical > 0 {
		mult *= h.pvpPhysical
	}
	power := t.traits.power
	if power[0] == 0 {
		power[0] = t.traits.fire
	}
	attr := v.traits.elementFactor(power, w)
	if w == nil || !lethalDagger(w.id) {
		mult *= attr
	}
	if kind == pvpMagic {
		if now.Before(s.boosts[1231].until) {
			mult *= 0.5
		}
		d := 91 * math.Sqrt(t.magic*shot) * w.magicPower(s.health, t.hp) / float64(max(1, v.mDef))
		fail := int32(math.Round(math.Pow(1.3, float64(v.level-w.magicLevel))))
		if roll(100) >= 100-fail {
			if roll(100) >= 100-fail {
				d = 1
			} else {
				d /= 2
			}
		}
		if t.magicCriticalBase()*factor(&t.mods.wit, t.wit) > float64(roll(1000)) {
			d *= 4
		}
		return int32(d * rollFactor(t.spread, roll) * mult), 0
	}
	mod, proximity := s.game.bonus.facing(pos, v.point, v.heading, gameMinutes(s.game.reference, now) < 360)
	if w == nil && hitRate(t.accuracy, v.evasion, mod) < int(roll(1000)) {
		return 0, 0x80
	}
	// Backstab.calcSuccess runs before the shield check. Lethal is rolled
	// independently by the caller, even if the primary effect is refused.
	backstab := w != nil && w.id == 30
	draw := func(k int) int { return int(roll(int32(k))) }
	if backstab && !w.backstabSuccess(t, proximity, draw) {
		return 0, 0
	}
	def := math.Max(1, v.defence)
	ignore := w != nil && (fighterStrike(w.id) && w.id != 100 && w.id != 255 && w.focusLimit == 0 && !lethalSkill(w.id) && !bowStrike(w.id) || w.id == 261 || w.id == 284)
	if !ignore && v.blockRate > 0 && shieldSector(combatDirection(v.point, pos), v.heading, v.blockAngle) {
		if roll(100) > 90 {
			if backstab && w.physicalCritical(t, draw(1000)) {
				return 2, 0x40
			}
			return 1, 0x40
		}
		rate := v.blockRate
		if w != nil && bowStrike(w.id) {
			rate *= 1.3
		}
		if rate > float64(roll(100)) {
			def += float64(v.blockDef)
		}
	}
	if w != nil && energySkill(w.id) {
		const scale = 1 << 30
		dmg, crit := scaledEnergy(t, w, def, max(w.energySpend, s.energy.current(now)), shot > 1, float64(roll(scale))/scale, mult)
		if crit {
			return dmg, 0x20
		}
		return dmg, 0
	}

	if backstab {
		return w.backstabDamage(t, def, proximity, shot, mult, attr, draw), 0
	}
	if w != nil && lethalDagger(w.id) {
		return w.blowDamage(t, def, proximity, shot, mult, attr, func(k int) int { return int(roll(int32(k))) }), 0
	}
	if w != nil && w.id == 16 {
		if float64(roll(100)) >= blowRate(w, t.mods.dexAt(t.dex), proximity) {
			return 0, 0
		}
		attack := t.attack
		if shot > 1 {
			attack *= 1.458
		}
		// calcBlowDamage applies the PvP multiplier before the flat critical bonus.
		d := 77 * (attack + float64(w.power)) / def * proximity * t.blowPosition(proximity) * mult
		return int32(math.Max(1, d+t.critAdd*6.1*77/def)), 0
	}
	attack := t.attack * shot
	var flags byte
	if w != nil {
		// CT0 0.1.27 calcPhysDam boosts P.Atk before adding skill power.
		attack += float64(w.power)
	}
	d := 76 * attack * proximity / def
	if w != nil && fighterStrike(w.id) && w.physicalCrit > 0 && w.physicalCritical(t, int(roll(1000))) {
		d = d*2*max(1, t.traits.criticalDamage)*t.criticalPosition(proximity)*s.powerStat(4699, "critDmg", 1) + t.critAdd*77/def
		flags = 0x20
	}
	if w == nil && t.autoCritical(proximity, roll(1000)) {
		flags = 0x20
		d = d*2*max(1, t.traits.criticalDamage)*t.criticalPosition(proximity) + t.critAdd*77/def
	}
	if t.pass.weapon == "BOW" || w != nil && (bowStrike(w.id) || w.id == 56) {
		d *= bowDefenceFactor(v.bowDeflect, v.bowGuard)
	}
	if w != nil && (w.id == 3 || w.id == 29 || w.id == 56) {
		d *= physicalSkillSpread(t.spread, roll)
	} else {
		d *= rollFactor(t.spread, roll)
		if w == nil || fighterStrike(w.id) {
			d *= rollFactor(t.spread, roll)
		}
	}
	if d > 0 {
		d = max(1, d)
	}
	return int32(d * mult), flags
}
