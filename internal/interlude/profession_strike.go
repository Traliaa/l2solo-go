package interlude

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"
)

func stunStrike(id int32) bool     { return id == 100 || id == 101 || id == 260 || id == 281 || id == 362 }
func chargingStrike(id int32) bool { return id == 345 || id == 346 }

// CT0 PhysicalDamage includes P.Atk even when the XML has no power term.
func (w *attackSkill) dealsPhysicalDamage() bool { return w.power > 0 || w.focusLimit > 0 }
func singleHold(id int32) bool                   { return id == 402 || id == 403 }
func fighterStrike(id int32) bool {
	return secondPhysical(id) || singleHold(id) || id == 342 || controlStrike(id) || lethalSkill(id) || bowStrike(id) || chargingStrike(id) || id == 81 || id == 95 || stunStrike(id) || id == 1 || id == 190 || id == 255 || id == 280
}
func (d skillDefinition) bindStrike(w *attackSkill, p map[*int32]string) error {
	if secondPhysical(d.ID) {
		return d.bindSecondPhysical(w, p)
	}
	if singleHold(d.ID) {
		return d.bindHate(w, p)
	}
	if lethalSkill(d.ID) {
		return d.bindLethal(w, p)
	}
	if bowStrike(d.ID) {
		return d.bindBowStrike(w, p)
	}
	if d.ID == 95 {
		return d.bindCripple(w, p)
	}
	kind := "DUAL"
	switch d.ID {
	case 362:
		kind = "BLUNT,SWORD"
	case 190, 255:
		kind = "SWORD,BLUNT"
	case 100, 260:
		kind = "BLUNT"
	case 81, 280, 281, 346:
		kind = "DUALFIST"
	}
	if chargingStrike(d.ID) {
		if d.Mode != "A1" || d.TargetKind != "ONE" || d.MagicKind != "" || d.RawPower != "" || d.NextAttack != "true" || d.Conditions.Using.Kind != kind || d.IgnoreShield != "" || d.OverHit != "" || d.ChargeConsume != "" || d.Reagent != "" || len(d.SelfEffects) != 1 || d.SelfEffects[0].Name != "FocusEnergy" || d.SelfEffects[0].Charge != "7" {
			return fmt.Errorf("invalid charging strike %d", d.ID)
		}
		delete(p, &w.power)
		p[&w.hpCost], p[&w.physicalCrit], p[&w.focusLimit] = d.HPConsume, d.BaseCritRate, d.SelfEffects[0].Charge
		p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
		w.weapons = []string{kind}
		w.follow = true
		return nil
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
		priority, rate := "1", "50"
		if d.ID == 362 {
			priority, rate = "2", "40"
		}
		if d.Group != "STUN" || d.Priority != priority || d.Lifetime != "9" || d.Debuff != "true" || d.Property != "CON" || d.Trait != "SHOCK" || d.Activation != rate || d.LevelBonus != "1" || len(d.Effects) != 2 || d.Effects[0].Name != "PhysicalDamage" || d.Effects[1].Name != "Stun" {
			return fmt.Errorf("invalid stun %d", d.ID)
		}
		w.curse = &npcCurse{group: d.Group, priority: 1, life: 9 * time.Second, con: true}
		if d.ID == 362 {
			m := d.Effects[1].Mul
			if len(m) != 2 || m[0].Stat != "pDef" || m[1].Stat != "mDef" || m[0].Raw != "0.7" || m[1].Raw != m[0].Raw || d.BaseCritRate != "20" {
				return fmt.Errorf("invalid Armor Crush")
			}
			w.curse.priority, w.curse.value = 2, .7
			p[&w.hpCost], p[&w.physicalCrit] = d.HPConsume, d.BaseCritRate
		}
		w.trait = d.Trait
		p[&w.activation], p[&w.levelBonus] = d.Activation, d.LevelBonus
	}
	ignoreShield := "true"
	if d.ID == 255 && (len(d.Effects) != 1 || d.Effects[0].Name != "PhysicalDamage" || len(d.SelfEffects) != 0) {
		return fmt.Errorf("invalid Power Smash effect")
	}
	if d.ID == 100 || d.ID == 255 {
		ignoreShield = ""
	}
	if d.Mode != mode || d.TargetKind != "ONE" || d.MagicKind != "" || d.OverHit != "true" || d.NextAttack != "true" || d.IgnoreShield != ignoreShield || d.Conditions.Using.Kind != kind || d.Reagent != "" || d.ChargeConsume != "" {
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
	if controlStrike(w.id) {
		s.selected.Heading = combatHeading(pos, v.point)
	}
	anim := packet{0x48}.ints(id, target, w.id, w.rank, duration, reuse, pos.x, pos.y, pos.z, 0, v.x, v.y, v.z)
	s.ready = now.Add(time.Duration(duration) * time.Millisecond)
	fail := func() error { return s.send(packet{37}) }
	valid := func() *peerView {
		// CT0 MagicUseTask retains the original target even if a later
		// selection leaves view. Explicit cancellation removes the pending task.
		if !starterPhysical(w.id) && s.target != peer.actor.id {
			return nil
		}
		current := s.matchOpponent(peer)
		if s.health <= float64(w.hpCost) || s.seat != seat || current == nil || current.seat != v.seat || s.mp < w.initial+w.cost {
			return nil
		}
		return current
	}
	var secondary []*npc
	if w.id == 320 {
		secondary = s.areaTargets(nil, w, now, rand.IntN, knownPeer{actor: peer.actor, view: v})
	}
	land := func(at time.Time) error {
		current := valid()
		if current == nil {
			return fail()
		}
		shot := 1.
		if w.dealsPhysicalDamage() && s.shots.loaded[1] != 0 {
			shot = 2
		}
		var dmg int32
		var flags byte
		if w.dealsPhysicalDamage() {
			dmg, flags = s.matchDamage(at, t, current, w, pvpPhysical, shot, mult, rand.Int32N)
		}
		hit := matchHit{cpPercent: w.cpPercent, damage: dmg, animation: anim, attempt: s.physicalAttempt(t, w, flags)}
		// A failed Backstab still rolls Lethal, but cannot provoke a
		// physical reaction when no direct hit passed the position check.
		if w.id == 30 && dmg == 0 {
			hit.attempt = nil
		}
		if w.id == 342 {
			hit.touchDeath = w
		}
		if controlStrike(w.id) {
			hit.control = w.peerControl(t, current, s.selected.Heading, rand.IntN)
		}
		if lethalSkill(w.id) {
			power := t.traits.power
			if power[0] == 0 {
				power[0] = t.traits.fire
			}
			attr := current.traits.elementFactor(power, w)
			hit.lethal = w.lethalRoll(current.level, attr*(template{traits: current.traits}).professionResistance(w.trait), rand.IntN(1000000))
		}
		landed, reflected := w.strikeDebuff(current, t, rand.IntN)
		if landed && !reflected {
			hit.debuff = w
		}
		select {
		case v.seat.hits <- hit:
		default:
			return fail()
		}
		for _, n := range secondary {
			if s.visible[n.id] == n && (!n.castleGuard || s.guardHostile(n)) {
				s.hateImpact(n, w, at, rand.IntN)
			}
		}
		s.mp -= w.initial + w.cost
		s.health -= float64(w.hpCost)
		if n := s.energy.current(at); w.energySpend > 0 && n >= w.energySpend {
			s.energy.set(n-w.energySpend, at)
		}
		if w.id == 369 {
			if err := s.evadeShot(at, w); err != nil {
				return err
			}
		}
		if w.focusLimit > 0 {
			if err := s.send(s.gainCharge(w.focusLimit, at)); err != nil {
				return err
			}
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
	s.pending = []impact{{spell: w, at: s.ready.Add(-400 * time.Millisecond), support: func(launchAt time.Time) error {
		current := valid()
		from := position(s.selected)
		if current == nil || distance3(from, current.point) >= float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) || duration > 550 && !s.game.geo.canSeeTarget(from, current.point) {
			return fail()
		}
		s.pending = append(s.pending, impact{spell: w, at: s.ready, support: land})
		if w.id == 320 {
			kept := secondary[:0]
			for _, n := range secondary {
				if s.visible[n.id] == n && n.health(launchAt, 0) > 0 && distance3(from, n.location()) < float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) && s.game.geo.canSeeTarget(from, n.location()) {
					kept = append(kept, n)
				}
			}
			secondary = kept
		}
		launch := packet{0x76}.ints(id, w.id, w.rank, int32(1+len(secondary)), target)
		for _, n := range secondary {
			launch = launch.ints(n.id)
		}
		return s.send(launch)
	}}}
	return s.send(anim)
}

// Stun strikes and Cripple are physical debuffs with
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
	if w.id == 412 || singleHold(w.id) || w.id == 367 || w.id == 95 || w.id == 354 || w.id == 353 {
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
