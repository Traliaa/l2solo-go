package interlude

import (
	"fmt"
	"time"
)

func controlStrike(id int32) bool { return id == 352 || id == 353 || id == 358 }
func needsShield(id int32) bool   { return id == 352 || id == 353 || id == 368 || id == 92 }
func (d skillDefinition) bindControl(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected control skill %d", d.ID)
	if d.MagicKind != "" || d.RawPower != "" || d.Reagent != "" || d.ChargeConsume != "" || d.EffectPoints == "" {
		return bad
	}
	delete(p, &w.power)
	p[&w.hate] = d.EffectPoints
	if d.ID == 368 {
		if d.Mode != "A3" || d.TargetKind != "AURA" || d.Group != "PD_UP_SPECIAL" || d.Lifetime != "30" || d.Priority != "3" || d.Conditions.Using.Kind != "SHIELD" || len(d.Effects) != 1 || d.Effects[0].Name != "TargetMeProbability" || len(d.SelfEffects) != 1 {
			return bad
		}
		e := d.SelfEffects[0]
		if e.Name != "ImmobileBuff" || len(e.Add) != 2 || e.Add[0].Stat != "pDef" || e.Add[0].Value != "5400" || e.Add[1].Stat != "mDef" || e.Add[1].Value != "4050" || e.Sub.Stat != "cancelVuln" || e.Sub.Value != "80" {
			return bad
		}
		w.aura = true
		delete(p, &w.reach)
		p[&w.area], p[&w.escape], p[&w.activation] = d.AreaRange, d.AreaRange, d.Effects[0].Chance
		return nil
	}
	group, trait, property, kind, effect, life, follow := "STUN", "SHOCK", "CON", "SHIELD", "Stun", "2", "true"
	cancel := 0
	switch d.ID {
	case 353:
		group, trait, property, effect, life = "SILENCE_PHYSICAL", "DERANGEMENT", "MEN", "PhysicalMute", "60"
	case 358:
		trait, kind, life, follow = "DERANGEMENT", "DAGGER,DUALDAGGER", "9", ""
		if len(d.Effects) != 4 || d.Effects[0].Name != "Bluff" || d.Effects[2].Name != "DeleteHateOfMe" {
			return bad
		}
		cancel = 1
		w.weapons = []string{"DAGGER", "DUALDAGGER"}
		p[&w.turnRate], p[&w.forgetRate] = d.Effects[0].Chance, d.Effects[2].Chance
	}
	if d.Mode != "A2" || d.TargetKind != "ONE" || d.Group != group || d.Priority != "1" || d.Lifetime != life || d.Property != property || d.Trait != trait || d.Debuff != "true" || d.Conditions.Using.Kind != kind || d.NextAttack != follow || len(d.Effects) != 2+2*cancel || d.Effects[cancel].Name != "TargetCancel" || d.Effects[len(d.Effects)-1].Name != effect {
		return bad
	}
	duration, err := time.ParseDuration(life + "s")
	if err != nil {
		return bad
	}
	w.trait, w.follow = trait, follow != ""
	w.curse = &npcCurse{group: group, priority: 1, life: duration, con: property == "CON"}
	p[&w.escape], p[&w.activation], p[&w.levelBonus], p[&w.cancelRate] = d.RawEffectRange, d.Activation, d.LevelBonus, d.Effects[cancel].Chance
	return nil
}

func (s *play) physicalMuted(now time.Time) bool {
	for _, b := range s.boosts {
		if b.group == "SILENCE_PHYSICAL" && now.Before(b.until) {
			return true
		}
	}
	return false
}

type controlHit struct {
	rotate, cancel, forget, provoke bool
	heading                         int32
}

// CT0 calcProbability uses INT for each instantaneous effect. The timed
// effect has its own CON/MEN roll and is the only part redirected by Mirror.
func (w *attackSkill) controlRoll(level, intel, heading int32, bonus float64, player bool, roll func(int) int) controlHit {
	test := func(rate int32) bool {
		return rate > 0 && float64(roll(100)) < float64(w.magicLevel+rate-level+30-intel)*bonus
	}
	if w.id == 368 {
		return controlHit{provoke: player && test(w.activation)}
	}
	if !controlStrike(w.id) {
		return controlHit{}
	}
	h := controlHit{rotate: test(w.turnRate), cancel: test(w.cancelRate), forget: !player && test(w.forgetRate)}
	if h.rotate {
		h.heading = heading
	}
	return h
}
func turnPackets(id, old, next int32) []packet {
	return []packet{packet{0x62}.ints(id, old, 1, 65535), packet{0x63}.ints(id, next, 65535).bytes(0)}
}

func (s *play) controlNPC(n *npc, w *attackSkill, now time.Time, roll func(int) int) error {
	power := s.attackPower(w)
	attr := n.elementBonus(&power, now)
	bonus := attr
	for _, ref := range n.data.SkillList {
		if ref.ID == 4045 {
			if w.trait == "SHOCK" {
				bonus *= .1
			} else {
				bonus = 0
			}
			break
		}
	}
	hit := w.controlRoll(n.data.Level, n.data.Stats.Int, s.selected.Heading, bonus, false, roll)
	n.mu.Lock()
	if n.hp <= 0 || n.resolving || s.actor == nil {
		n.mu.Unlock()
		return nil
	}
	s.addSkillHate(n, w)
	var out []packet
	if hit.rotate && n.raid == nil && n.data.ID != 35062 {
		old := n.heading
		if n.turned {
			old = n.facing
		}
		n.turned, n.facing = true, hit.heading
		out = turnPackets(n.id, old, hit.heading)
	}
	if hit.cancel && n.raid == nil {
		n.interruptAction()
		n.focus = guardFocus{}
		n.petBlow = 0
	}
	if hit.forget {
		if n.castleGuard {
			k := guardFocus{owner: s.actor}
			v := n.threats[k]
			v.hate = 0
			n.threats[k] = v
		} else {
			n.hate[s.actor] = 0
		}
		n.running = false
	}
	// PhysicalMute suppresses the raid AI notification but still sets the flag.
	if (n.raid == nil || w.id == 353) && float64(roll(100)) < w.elementChance(n.data, s.game.mods, 0, 1, attr*n.debuffScale(now)) {
		n.setCurse(now, w.curse, position(s.selected), s.game.geo)
		if w.curse.group == "STUN" {
			n.interruptAction()
			n.petBlow = 0
			n.travel = 0
			n.step = now
		}
	}
	n.mu.Unlock()
	s.factionCall(n, s.actor)
	if len(out) == 0 {
		return nil
	}
	for _, msg := range out {
		s.game.broadcast(s.actor, n.location(), msg)
	}
	return s.send(out...)
}
func (s *play) attackPower(w *attackSkill) attackSkill {
	t, _, _ := s.attributes()
	return t.strikePower(w)
}

func (t template) strikePower(w *attackSkill) attackSkill {
	a := t.traits.power
	if a[0] == 0 {
		a[0] = t.traits.fire
	}
	element, power := a.attack(w)
	return attackSkill{element: element, elementPower: power}
}

func (w *attackSkill) peerControl(t template, v *peerView, heading int32, roll func(int) int) controlHit {
	power := t.traits.power
	if power[0] == 0 {
		power[0] = t.traits.fire
	}
	bonus := v.traits.elementFactor(power, w) * (template{traits: v.traits}).professionResistance(w.trait)
	return w.controlRoll(v.level, v.intel, heading, bonus, true, roll)
}

func (s *play) applyControl(h controlHit, opponent *participant) error {
	c := s.selected
	var out []packet
	if h.rotate {
		out = turnPackets(c.ObjectID, c.Heading, h.heading)
		c.Heading = h.heading
		for _, p := range out {
			s.game.broadcast(s.actor, position(c), p)
		}
		s.publishPeer()
	}
	if h.cancel {
		if s.closingOn != nil || s.shieldWalk != nil {
			out = append(out, s.controlPackets("ROOT_MAGICALLY")...)
		}
		out = append(out, s.interruptCombat()...)
		s.target = 0
		out = append(out, packet{0x2a}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
	}
	if h.provoke && s.peers[opponent.id].actor == opponent && s.target != opponent.id {
		v := opponent.view.Load()
		if v.selectable(position(c)) && v.seat != nil && v.seat == opponent.match.Load() && v.seat.opponent == s.actor {
			s.target = opponent.id
			out = append(out, v.location(s.target), packet{0xa6}.ints(s.target).short(0).ints(0), v.status(s.target))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}

func (s *play) vengeanceTarget(w *attackSkill) knownPeer {
	if s.seat == nil || s.actor == nil || s.actor.match.Load() != s.seat || s.game.geo == nil {
		return knownPeer{}
	}
	a := s.seat.opponent
	p := s.peers[a.id]
	if p.actor != a || p.view == nil {
		return knownPeer{}
	}
	v := a.view.Load()
	from := position(s.selected)
	if !v.selectable(from) || v.generation != p.view.generation || v.shop != nil || v.seat == nil || v.seat.opponent != s.actor || v.seat != a.match.Load() || distance3(from, v.point) > float64(w.area) || !s.game.geo.canSeeTarget(from, v.point) {
		return knownPeer{}
	}
	p.view = v
	return p
}

func vengeanceEffect(now time.Time) herbEffect {
	const life = 30 * time.Second
	return herbEffect{id: 368, level: 1, group: "PD_UP_SPECIAL", stat: "vengeance", priority: 3, duration: life, until: now.Add(life)}
}

func (s *play) vengeance(h impact, now time.Time, roll func(int) int) error {
	w := h.spell
	if p := s.vengeanceTarget(w); p.actor != nil && p.actor == h.recipient.actor && p.view.seat == h.recipient.view.seat {
		t, _, _ := s.attributes()
		hit := w.peerControl(t, p.view, 0, roll)
		if hit.provoke {
			anim := packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, p.actor.id)
			select {
			case p.view.seat.hits <- matchHit{control: hit, animation: anim}:
			default:
			}
		}
	}
	if !s.applyModifier(now, vengeanceEffect(now)) {
		return nil
	}
	out := s.controlPackets("ROOT_MAGICALLY")
	s.publishPeer()
	return s.send(append(out, s.effects(now), s.info(), s.vitals())...)
}
