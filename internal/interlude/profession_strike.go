package interlude

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"
)

func stunStrike(id int32) bool { return id == 260 || id == 281 }
func fighterStrike(id int32) bool {
	return id == 81 || id == 95 || stunStrike(id) || id == 1 || id == 190 || id == 280
}
func (d skillDefinition) bindStrike(w *attackSkill, p map[*int32]string) error {
	if d.ID == 95 {
		return d.bindCripple(w, p)
	}
	kind := "DUAL"
	switch d.ID {
	case 190:
		kind = "SWORD,BLUNT"
	case 260:
		kind = "BLUNT"
	case 81, 280, 281:
		kind = "DUALFIST"
	}
	mode := "A1"
	// The patch lists a single instantaneous PhysicalDamage effect for
	// Punch of Doom. A3 alone does not populate Skill's SELF effect scope.
	if d.ID == 81 {
		mode = "A3"
		if d.RawCost != "" || d.BaseCritRate != "25" || d.HPConsume != "#hpConsume" {
			return fmt.Errorf("invalid Punch of Doom")
		}
		delete(p, &w.cost)
		p[&w.hpCost], p[&w.physicalCrit] = d.HPConsume, d.BaseCritRate
	}
	if stunStrike(d.ID) {
		mode = "A2"
		if d.Group != "STUN" || d.Priority != "1" || d.Lifetime != "9" || d.Debuff != "true" || d.Property != "CON" || d.Trait != "SHOCK" || d.Activation != "50" || d.LevelBonus != "1" || len(d.Effects) != 2 || d.Effects[0].Name != "PhysicalDamage" || d.Effects[1].Name != "Stun" {
			return fmt.Errorf("invalid stun %d", d.ID)
		}
		w.curse = &npcCurse{group: d.Group, priority: 1, life: 9 * time.Second, con: true}
		w.trait = d.Trait
		p[&w.activation], p[&w.levelBonus] = d.Activation, d.LevelBonus
	}
	if d.Mode != mode || d.TargetKind != "ONE" || d.MagicKind != "" || d.OverHit != "true" || d.NextAttack != "true" || d.IgnoreShield != "true" || d.Conditions.Using.Kind != kind || d.Reagent != "" || d.ChargeConsume != "" {
		return fmt.Errorf("invalid fighter strike %d", d.ID)
	}
	w.weapons = strings.Split(kind, ",")
	w.element = -1
	w.follow, w.overHit = true, true
	p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
	if d.RawCool != "" {
		p[&w.cool] = d.RawCool
	}
	if d.ID == 280 {
		if d.Element != "0" {
			return fmt.Errorf("unexpected Burning Fist element")
		}
		w.element = 0
		p[&w.elementPower] = d.ElementPower
	}
	return nil
}

// Capture both seats. Even an immediate rematch with the same player must
// not receive a hit from a previous bout.
func (s *play) matchStrike(peer knownPeer, v *peerView, t template, w *attackSkill, duration, reuse int32, mult float64, now time.Time) error {
	seat := s.seat
	id, target := s.actor.id, peer.actor.id
	pos := position(s.selected)
	anim := packet{0x48}.ints(id, target, w.id, w.rank, duration, reuse, pos.x, pos.y, pos.z, 0, v.x, v.y, v.z)
	s.ready = now.Add(time.Duration(duration) * time.Millisecond)
	fail := func() error { return s.send(packet{37}) }
	valid := func() *peerView {
		current := s.matchTarget(peer)
		if s.health <= float64(w.hpCost) || s.seat != seat || current == nil || current.seat != v.seat || s.mp < w.initial+w.cost {
			return nil
		}
		return current
	}
	land := func(at time.Time) error {
		current := valid()
		if current == nil {
			return fail()
		}
		shot := 1.
		if w.power > 0 && s.shots.loaded[1] != 0 {
			shot = 2
		}
		var dmg int32
		var flags byte
		if w.power > 0 {
			dmg, flags = s.matchDamage(at, t, current, w, pvpPhysical, shot, mult, rand.Int32N)
		}
		hit := matchHit{damage: dmg, animation: anim, attempt: s.physicalAttempt(t, w, flags)}
		landed, reflected := w.strikeDebuff(current, t, rand.IntN)
		if landed && !reflected {
			hit.debuff = w
		}
		select {
		case v.seat.hits <- hit:
		default:
			return fail()
		}
		s.mp -= w.initial + w.cost
		s.health -= float64(w.hpCost)
		if n := s.energy.current(at); w.energySpend > 0 && n >= w.energySpend {
			s.energy.set(n-w.energySpend, at)
		}
		if shot > 1 {
			if err := s.reload(1); err != nil {
				return err
			}
		}
		if landed && reflected && s.applyModifier(at, w.dotEffect(at)) {
			s.publishPeer()
			out := append(s.controlPackets(w.curse.group), s.effects(at), s.info(), s.vitals(), s.penaltyStatus())
			return s.send(out...)
		}
		return s.send(s.vitals(), s.penaltyStatus())
	}
	s.pending = []impact{{at: s.ready.Add(-400 * time.Millisecond), support: func(time.Time) error {
		current := valid()
		from := position(s.selected)
		if current == nil || distance3(from, current.point) >= float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) || duration > 550 && !s.game.geo.canSeeTarget(from, current.point) {
			return fail()
		}
		s.pending = append(s.pending, impact{at: s.ready, support: land})
		return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, target))
	}}}
	return s.send(anim)
}

// Both supported stun strikes and Cripple are physical debuffs with
// explicit activation rates. Redirect once, then test the recipient's stats.
// The match queue must accept the direct hit before either effect is applied.
func (w *attackSkill) strikeDebuff(target *peerView, caster template, roll func(int) int) (landed, reflected bool) {
	if w.curse == nil {
		return false, false
	}
	chance := target.traits.reflect + target.traits.mirrorPhys
	if chance > 0 && roll(100) < int(chance) {
		self := peerView{level: caster.level, con: caster.con, men: caster.men, traits: caster.traits}
		return w.affectsPeer(&self, roll(100)), true
	}
	return w.affectsPeer(target, roll(100)), false
}

func (w *attackSkill) affectsPeer(v *peerView, roll int) bool {
	stat := v.con
	if w.id == 95 {
		stat = v.men
	}
	base := float64((w.magicLevel-v.level+3)*w.levelBonus + w.activation + 30 - stat)
	target := template{traits: v.traits}
	return float64(roll) < max(0, min(25, base*target.professionResistance(w.trait)*v.traits.debuffFactor()))
}

func (d skillDefinition) bindCripple(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid Cripple/%d", w.rank)
	if d.Debuff != "true" || d.Activation == "-1" || d.Mode != "A2" || d.TargetKind != "ONE" || d.MagicKind != "" || d.Group != "SPEED_DOWN" || d.Lifetime != "30" || d.Property != "MEN" || d.Conditions.Using.Kind != "DUALFIST" || len(d.Effects) != 1 || len(d.Effects[0].Mul) != 1 || d.Effects[0].Mul[0].Stat != "runSpd" {
		return bad
	}
	d.DisplayLevel = w.rank
	level, err := d.scalar(d.Priority)
	if err != nil || level != 2 && level != 3 {
		return bad
	}
	value, err := d.scalar(d.Effects[0].Mul[0].Raw)
	if err != nil || value >= 1 {
		return bad
	}
	delete(p, &w.power)
	w.weapons = []string{"DUALFIST"}
	w.element = -1
	w.curse = &npcCurse{group: d.Group, priority: int32(level), life: 30 * time.Second, value: value}
	p[&w.activation], p[&w.levelBonus] = d.Activation, d.LevelBonus
	p[&w.escape], p[&w.hate], p[&w.cool] = d.RawEffectRange, d.EffectPoints, d.RawCool
	return nil
}

func (w *attackSkill) physicalCritical(t template, roll int) bool {
	str := 1.
	if t.mods != nil {
		str = factor(&t.mods.str, t.str)
	}
	return float64(w.physicalCrit)*10*str > float64(roll)
}
