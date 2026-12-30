// Living Worlds Creature.doCast, PhysicalDamage, Formulas.calcPhysDam and
// Attackable.calculateOverhitExp for Power Strike and Iron Punch.
package interlude

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

func starterPhysical(id int32) bool {
	return id == 3 || id == 16 || id == 29 || id == 56
}

// Player.setTarget changes the selection, not the targets captured by
// MagicUseTask. Explicit cancel and death still discard the pending cast.
func (s *play) castingStarterStrike() bool {
	return len(s.pending) == 1 && s.pending[0].spell != nil && starterPhysical(s.pending[0].spell.id)
}

func (w *attackSkill) physical() bool {
	return w.id == 320 || w.id == 302 || daggerThreat(w.id) || w.id == 28 || fighterStrike(w.id) || energySkill(w.id) || hateAura(w.id) || starterPhysical(w.id)
}

func (s *play) canUsePhysical(now time.Time, w *attackSkill) bool {
	if s.health <= float64(w.hpCost) || s.mp < w.cost || now.Before(s.skillReuse[w.id]) {
		return false
	}
	if w.id == 342 {
		return s.health*100 <= 75*s.base().hp
	}
	if needsShield(w.id) {
		for _, item := range s.bag() {
			if item.EquippedSlot == 8 && item.def.isShield() {
				return true
			}
		}
		return false
	}
	if energySkill(w.id) {
		level := s.energy.current(now)
		if level < w.energyMin || w.energyMax > 0 && level >= w.energyMax || s.mount != 0 || w.consumeID != 0 && s.count(w.consumeID) < w.consumeCount {
			return false
		}
	}
	if w.id == 28 || w.id == 412 || singleHold(w.id) || w.id == 254 || w.id == 302 || w.id == 407 {
		return true
	}
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 {
			return slices.Contains(w.weapons, v.def.weaponType)
		}
	}
	return false
}
func (s *play) castPhysical(now time.Time, n *npc, t template, w *attackSkill) error {
	if !s.canUsePhysical(now, w) || t.pSpeed <= 0 {
		return s.send(packet{37})
	}
	if energySkill(w.id) && w.consumeID != 0 {
		if err := s.spendEnergyStones(w); err != nil {
			return s.exchangeResult(err)
		}
	}
	duration := max(500, int32(float64(w.hit+w.cool)/float64(t.pSpeed)*300))
	reuse := int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
	s.startReuse(w.id, w.rank, now, reuse)
	s.ready = now.Add(time.Duration(duration) * time.Millisecond)
	s.pending = []impact{{target: n, spell: w, launch: true, checkSight: duration > 550, at: s.ready.Add(-400 * time.Millisecond)}}
	if w.energyMax > 0 {
		c := s.selected
		return s.send(packet{0x48}.ints(c.ObjectID, c.ObjectID, w.id, w.rank, duration, reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ))
	}
	if w.id == 320 || w.id == 302 || daggerThreat(w.id) || w.id == 28 || w.id == 245 || rangedArea(w.id) || fighterStrike(w.id) || energySkill(w.id) {
		if w.id == 320 {
			limit := w.minTargets + rand.IntN(w.extraTargets)
			targets := s.spellTargets(n, w, now, func(int) int { return limit - w.minTargets })
			s.pending[0].targets = targets
			if len(targets) < limit {
				p := s.wrathPeer(w)
				if p.actor != nil && distance3(n.location(), p.view.point) <= float64(w.area)+n.data.Radius.Value+p.view.radius && inWrathFront(position(s.selected), n.location(), p.view.point) {
					s.pending[0].recipient = p
				}
			}
		} else {
			s.pending[0].targets = s.spellTargets(n, w, now, rand.IntN)
		}
	}
	if w.id == 254 {
		s.pending[0].at = s.ready
		s.pending[0].launch = false
	}
	c := s.selected
	to := n.location()
	c.Heading = combatHeading(position(c), to)
	return s.send(packet{0x48}.ints(c.ObjectID, n.id, w.id, w.rank, duration, reuse, c.PosX, c.PosY, c.PosZ, 0, to.x, to.y, to.z))
}

// CT0 Player.ini enables RandomizePhysicalSkillDamage in addition to
// the unconditional weapon roll in Formulas.calcPhysDam.
func physicalSkillSpread(spread int32, roll func(int32) int32) float64 {
	return rollFactor(spread, roll) * rollFactor(spread, roll)
}

func physicalSkillDamage(attack, power, proximity, defence, spread float64, charged bool) int32 {
	return physicalDamageWithAttribute(attack, power, proximity, defence, spread, charged, 1)
}
func physicalDamageWithAttribute(attack, power, proximity, defence, spread float64, charged bool, attr float64) int32 {
	if defence <= 0 {
		return 0
	}
	// CT0 Formulas.calcPhysDam applies the soulshot before skill power.
	if charged {
		attack *= 2
	}
	d := 76 * (attack + power) * proximity / defence * spread
	if d > 0 && d < 1 {
		d = 1
	}
	return int32(d * attr)
}

func (s *play) physicalImpact(now time.Time, h impact, n *npc) error {
	w := h.spell
	t, _, weapon := s.attributes()
	if s.health <= 0 || s.mp < w.cost {
		return s.send(packet{0x49}.ints(s.selected.ObjectID))
	}
	if h.launch {
		from, to := position(s.selected), n.location()
		if distance3(from, to) >= float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) || h.checkSight && (s.game.geo == nil || !s.game.geo.canSeeTarget(from, to)) {
			return s.send(packet{0x49}.ints(s.selected.ObjectID))
		}
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, n.id))
	}
	s.mp -= w.cost
	// A visible corpse is still in the launched skill's target list.
	// Skill.activateSkill consumes the charged shot, but cannot hit it again.
	if n.health(now, 0) == 0 {
		if s.shots.loaded[1] != 0 {
			if err := s.reload(1); err != nil {
				return err
			}
		}
		return s.send(s.mana())
	}
	_, pos := s.game.bonus.condition(position(s.selected), n, gameMinutes(s.game.reference, now) < 360)
	def := n.activeFactor("PD_UP", now) * n.stunDefence(now) * math.Trunc(n.data.Stats.Defence.Physical) * (float64(n.data.Level+89) / 100)
	charged := s.shots.loaded[1] != 0
	var damage int32
	attr := 1.0
	if t.traits.fire > 0 {
		attr = n.elementBonus(&attackSkill{element: 0, elementPower: t.traits.fire}, now)
	}
	switch w.id {
	case 16:
		damage = t.mortalBlow(w, t.attack, t.mods.dexAt(t.dex), pos, def, randomFactor(t.spread), charged, rand.IntN(100), t.critAdd)
	case 56:
		damage = physicalDamageWithAttribute(t.attack, float64(w.power), pos, def, physicalSkillSpread(t.spread, rand.Int32N)*n.bowMultiplier(now), charged, attr)
	default:
		damage = physicalDamageWithAttribute(t.attack, float64(w.power), pos, def, physicalSkillSpread(t.spread, rand.Int32N), charged, attr)
	}
	if err := s.landSkill(n, now, damage, w.overHit); err != nil {
		return err
	}
	if charged {
		if err := s.reload(1); err != nil {
			return err
		}
	}
	if err := s.send(s.mana()); err != nil {
		return err
	}
	// The target can walk out of melee range during the cast.
	if w.follow && s.target == n.id && n.health(now, 0) > 0 {
		return s.attackOrFollow(now, n, t, weapon, nil)
	}
	return nil
}
