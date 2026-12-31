package interlude

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

// Living Worlds 0.1.27 Area, Skill.getAffectLimit, Creature.onMagicLaunchedTimer,
// Formulas.calcAttributeBonus and ManaDamOverTime. PvE against visible NPCs.
func isVortex(id int32) bool { return id >= 1339 && id <= 1343 }
func offensiveMagic(id int32) bool {
	_, ok := professionOffense[id]
	return ok || id == 1176 || id == 1295 || id == 1296
}

// 1049 uses AREA in XML but the local undead selector is caster-centred.
// AREA_SUMMON has a separate primary object which may not be visible.
func (w *attackSkill) fixedAreaMagic() bool {
	return w.area > 0 && offensiveMagic(w.id) && w.id != 1049 && !summonArea(w.id)
}

func elementalSpell(id int32) bool {
	return id == 320 || id == 302 || threatControl(id) || id == 15 || id == 28 || resurrectionBlessing(id) || id == 341 || id == 1409 || servitorTarget(id) || memberBlessing(id) || careerChant(id) || fighterStrike(id) || energySkill(id) || hateAura(id) || fieldMagic(id) || channelMagic(id) || protection(id) || seedSpell(id) || offensiveMagic(id) || isVortex(id)
}

type vortexEffect struct {
	element                                 int32
	resistance, accuracy, run, attack, cast float64
}

// The common XML struct keeps just the last add/sub. Validate the entire
// operation list before accepting these particular multi-stat definitions.
func checkRepeatedStats(id int32, e []passiveNode) error {
	bad := fmt.Errorf("unexpected stat layout for %d", id)
	if id == 340 {
		if len(e) != 1 {
			return bad
		}
		var adds []string
		for _, op := range e[0].Children {
			if op.Tag.Local == "add" {
				adds = append(adds, op.Attrs["stat"]+"="+strings.TrimSpace(op.Text))
			}
		}
		if strings.Join(adds, ",") != "reflectDam=30,reflectSkillPhysic=30,reflectSkillMagic=30" {
			return bad
		}
	} else {
		if len(e) != 2 {
			return bad
		}
		var subs []string
		for _, op := range e[1].Children {
			if op.Tag.Local == "sub" {
				subs = append(subs, op.Attrs["stat"]+"="+strings.TrimSpace(op.Text))
			}
		}
		if strings.Join(subs, ",") != [...]string{"fireRes=20", "waterRes=20", "windRes=20", "accCombat=6,holyRes=30", "accCombat=6,darkRes=30"}[id-1339] {
			return bad
		}
	}
	return nil
}

func (d skillDefinition) bindElement(w *attackSkill) error {
	bad := fmt.Errorf("unexpected CT0 elemental spell %d", d.ID)
	element, err := strconv.Atoi(d.Element)
	if err != nil || d.MagicKind != "1" || d.ElementPower != "20" || d.Conditions.Using.Kind != "" {
		return bad
	}
	w.element = int32(element)
	if !isVortex(d.ID) {
		if d.Mode != "A1" || d.TargetKind != "AREA" || d.AffectLimit != "5-12" || d.AreaRange != map[int32]string{1176: "200", 1295: "200", 1296: "100"}[d.ID] || element != map[int32]int{1176: 2, 1295: 1, 1296: 0}[d.ID] {
			return bad
		}
		return nil
	}
	i := d.ID - 1339
	if d.Mode != "A2" || d.TargetKind != "ONE" || len(d.Effects) != 2 || d.Debuff != "true" || d.Priority != "1" || d.Lifetime != "30" || d.Property != "MEN" || d.Group != "MULTI_DEBUFF_"+[...]string{"FIRE", "WATER", "WIND", "HOLY", "UNHOLY"}[i] || element != [...]int{0, 1, 2, 4, 5}[i] {
		return bad
	}
	if d.ID == 1343 {
		if d.Effects[0].Name != "HpDrain" {
			return bad
		}
		w.drain, err = d.scalar(d.Effects[0].Power)
		if err != nil || w.drain != .5 {
			return bad
		}
	} else if d.Effects[0].Name != "MagicalDamage" {
		return bad
	}
	e := d.Effects[1]
	if e.Name != "ManaDamOverTime" || e.Ticks != 5 {
		return bad
	}
	power, err := d.scalar(e.Power)
	if err != nil {
		return err
	}
	x := &vortexEffect{element: w.element, run: 1, cast: 1, attack: 1, resistance: 20}
	if i >= 3 {
		if len(e.Mul) != 0 {
			return bad
		}
		x.accuracy, x.resistance = 6, 30
	} else {
		if len(e.Mul) != 3 {
			return bad
		}
		for j, m := range e.Mul {
			if m.Stat != [...]string{"runSpd", "pAtkSpd", "mAtkSpd"}[j] {
				return bad
			}
			v, err := d.scalar(m.Raw)
			if err != nil {
				return err
			}
			*[3]*float64{&x.run, &x.attack, &x.cast}[j] = v
		}
	}
	w.overHit = d.OverHit == "true"
	w.curse = &npcCurse{group: d.Group, priority: 1, life: 30 * time.Second, period: time.Duration(e.Ticks) * 666 * time.Millisecond, value: power, vortex: x}
	return nil
}

func (n *npc) accuracyPenalty() float64 {
	var penalty float64
	if c, ok := n.curses["HIT_DOWN"]; ok {
		penalty = c.value
	}
	if c, ok := n.curses["ULTIMATE_DEBUFF"]; ok && !c.abyss {
		penalty += 6
	}
	for _, c := range n.curses {
		if c.vortex != nil {
			penalty += c.vortex.accuracy
		}
	}
	return penalty
}
func (n *npc) elementBonus(w *attackSkill, now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if w.element < 0 {
		return 1
	}
	diff := float64(w.elementPower - n.data.elementDefence[w.element])
	for _, c := range n.curses {
		if !now.Before(c.until) {
			continue
		}
		diff -= c.resist[w.element]
		if c.vortex != nil && c.vortex.element == w.element {
			diff += c.vortex.resistance
		}
	}
	return attributeFactor(diff)
}
func attributeFactor(diff float64) float64 {
	if diff == 0 {
		return 1
	}
	if diff < 0 {
		return max(.75, .975-math.Sqrt(-diff*diff*diff/2)*.0001)
	}
	return min(1.25, 1.025+math.Sqrt(diff*diff*diff/2)*.0001)
}

func (s *play) areaMonster(n *npc) bool {
	return n != nil && n.data != nil && n.monster() && !n.castleTower && (!n.castleGuard || s.guardHostile(n)) &&
		(n.dwarfOwner == 0 || s.actor != nil && n.dwarfOwner == s.actor.id)
}

func (s *play) spellTargets(n *npc, w *attackSkill, now time.Time, roll func(int) int) []*npc {
	return s.areaTargets(n, w, now, roll, knownPeer{})
}
func (s *play) areaTargets(n *npc, w *attackSkill, now time.Time, roll func(int) int, primary knownPeer) []*npc {
	var targets []*npc
	if n != nil {
		targets = append(targets, n)
	}
	if w.area == 0 {
		return targets
	}
	base, extra := w.minTargets, w.extraTargets
	if extra == 0 {
		base, extra = 5, 12
	}
	// CT0 Aura walks all visible targets without calling getAffectLimit.
	limit := 0
	if (!w.aura || w.id == 1049 || undeadArea(w.id)) && w.id != 1367 {
		limit = base + roll(extra)
	}
	var center point
	var radius int32
	if w.aura {
		center = position(s.selected)
		radius = int32(s.game.classes[s.selected.ClassID].radius[s.selected.Sex])
	} else if primary.actor != nil {
		center = primary.view.point
		radius = int32(primary.view.radius)
		limit--
	} else if n == nil {
		center = s.pet.pos
		radius = int32(s.pet.template.npc.Radius.Value)
	} else {
		center = n.location()
		radius = int32(n.data.Radius.Value)
		if w.id == 320 || w.id == 1174 || w.id == 245 || w.id == 9 || w.id == 17 {
			s.selected.Heading = combatHeading(position(s.selected), center)
		}
	}
	for _, other := range s.visible {
		if other == n || !s.areaMonster(other) {
			continue
		}
		to := other.location()
		if w.id == 320 || w.id == 1174 || w.id == 245 || w.id == 9 || w.id == 17 {
			diff := absDelta(combatHeading(to, position(s.selected)), s.selected.Heading)
			if diff <= 0x6000 || diff >= 0xa000 {
				continue
			}
		}
		reach := w.area + radius + int32(other.data.Radius.Value)
		if hateAura(w.id) && w.aura && !undeadArea(w.id) || w.id == 1213 {
			reach = w.area
		}
		if distance3(center, to) > float64(reach) || !s.game.geo.canSeeTarget(position(s.selected), to) || other.health(now, 0) <= 0 {
			continue
		}
		targets = append(targets, other)
		if limit > 0 && len(targets) >= limit {
			break
		}
	}
	return targets
}

func (s *play) elementImpact(h impact, now time.Time, roll func(int) int) error {
	w := h.spell
	cancel := func() error { return s.send(packet{0x49}.ints(s.selected.ObjectID)) }
	if s.health <= 0 || s.mp < w.cost || s.game.geo == nil {
		return cancel()
	}
	t, _, weapon := s.attributes()
	if servitorTarget(w.id) {
		return s.servitorImpact(h, now)
	}
	if careerChant(w.id) {
		return s.chantImpact(h, now)
	}
	if w.energyMax > 0 {
		return s.focusImpact(h, now)
	}
	if w.field != nil {
		return s.fieldImpact(h, now)
	}
	if h.launch {
		var peerID int32
		kept := h.targets[:0]
		for _, n := range h.targets {
			// Like Wind Strike, a visible corpse stays in the captured list.
			// Impact charges MP and skips damage against a dead target.
			if s.visible[n.id] != n || !wizardBolt(w.id) && w.id != 223 && n.health(now, 0) <= 0 {
				continue
			}
			from, to := position(s.selected), n.location()
			if !groundMagic(w.id) && distance3(from, to) >= float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) || h.checkSight && !s.game.geo.canSeeTarget(from, to) {
				continue
			}
			kept = append(kept, n)
		}
		count := len(kept)
		if w.id == 320 && h.recipient.actor != nil {
			if p := s.wrathPeer(w); p.actor == h.recipient.actor && p.view.seat == h.recipient.view.seat && p.view.generation == h.recipient.view.generation {
				count++
				peerID = p.actor.id
			} else {
				h.recipient = knownPeer{}
			}
		}
		if (w.id == 367 || w.id == 368) && h.recipient.actor != nil {
			if peer := s.vengeanceTarget(w); peer.actor == h.recipient.actor && peer.view.seat == h.recipient.view.seat {
				count++
				peerID = peer.actor.id
			} else {
				h.recipient = knownPeer{}
			}
		}
		// Creature.onMagicLaunchedTimer permits an initially empty AURA.
		// Losing all original targets during range or sight checks still cancels.
		emptyAura := len(h.targets) == 0 && w.aura && w.fixedAreaMagic()
		if count == 0 && w.id != 368 && !emptyAura {
			return cancel()
		}

		h.targets = kept
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		if h.announced {
			return nil
		}
		launch := areaLaunch(s.selected.ObjectID, w, kept)
		if count > len(kept) {
			launch = launch.ints(peerID)
			le.PutUint32(launch[13:], uint32(count))
		}
		return s.send(launch)
	}
	if s.health <= float64(w.hpCost) {
		return cancel()
	}
	// As in matchStrike, queue the opponent hit before charging MP or
	// applying NPC threat. A saturated seat must reject the entire impact.
	if w.id == 320 && h.recipient.actor != nil {
		if p := s.wrathPeer(w); p.actor == h.recipient.actor && p.view.seat == h.recipient.view.seat && p.view.generation == h.recipient.view.generation {
			select {
			case p.view.seat.hits <- matchHit{cpPercent: w.cpPercent, animation: packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, p.actor.id)}:
			default:
				return s.send(packet{37})
			}
		}
	}
	charges := s.energy.current(now)
	if w.energySpend > 0 {
		// Creature ignores a failed decreaseCharges when the timer expires
		// mid-cast. EnergyDamage still adds the configured cost to the remainder.
		if charges >= w.energySpend {
			s.energy.set(charges-w.energySpend, now)
			if err := s.send(s.penaltyStatus()); err != nil {
				return err
			}
		}
		charges = s.energy.current(now) + w.energySpend
	}
	s.health -= float64(w.hpCost)
	s.mp -= w.cost
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	chargedArea := (physicalArea(w.id) || fighterStrike(w.id) || energySkill(w.id)) && w.dealsPhysicalDamage() && s.shots.loaded[1] != 0
	for _, n := range h.targets {
		if s.visible[n.id] != n || n.health(now, 0) <= 0 || n.castleTower || n.castleGuard && !s.guardHostile(n) {
			continue
		}
		if threatControl(w.id) {
			power := s.attackPower(w)
			n.applyThreatControl(s.actor, w, n.elementBonus(&power, now), roll)
			continue
		}
		if w.id == 320 {
			// CpDamPercent only affects players. Creature still adds effectPoint hate.
			s.hateImpact(n, w, now, roll)
			continue
		}
		if w.id == 302 {
			msg := s.festivalClaim(n, w, now, roll)
			if msg != 0 {
				if err := s.send(packet{0x64}.ints(msg, 0)); err != nil {
					return err
				}
			}
			continue
		}
		if w.id == 15 {
			n.applyCharm(s.actor, w.hate)
			continue
		}
		if controlStrike(w.id) {
			if err := s.controlNPC(n, w, now, roll); err != nil {
				return err
			}
			continue
		}
		if energySkill(w.id) {
			if err := s.energyStrike(n, t, w, now, charges, chargedArea, roll); err != nil {
				return err
			}
			s.hateImpact(n, w, now, roll)
			continue
		}
		if w.id == 28 || hateAura(w.id) || fighterStrike(w.id) {
			if physicalArea(w.id) || fighterStrike(w.id) {
				if w.id == 452 || w.id == 361 || w.id == 101 {
					n.cancelTarget(w, roll(100))
				}
				if w.id == 347 {
					n.cancelWithBonus(w, roll(100), s.spellAttribute(n, w, now))
				}
				if w.dealsPhysicalDamage() {
					if err := s.areaStrike(n, t, w, now, chargedArea, roll); err != nil {
						return err
					}
				}
			}
			s.hateImpact(n, w, now, roll)
			continue
		}
		attr := s.spellAttribute(n, w, now)
		landed := w.curse != nil && float64(roll(100)) < w.elementChance(n.data, t.mods, t.magic, h.shot, attr*n.magicDebuffScale(now)/n.spellDefence(now))
		if w.id == 1210 || w.id == 1399 || w.id == 1398 {
			capMP := n.data.maxMonsterMP(t.mods)
			if w.id == 1398 {
				def := n.spellDefence(now) * math.Trunc(n.data.Stats.Defence.Magic) * factor(&t.mods.men, n.data.Stats.Men) * float64(n.data.Level+89) / 100
				s.hateImpact(n, w, now, roll)
				if !magicAffected(t.magic, def, rand.NormFloat64()) {
					continue
				}
			}
			damage := manaDamage(t, n, w, h.shot, capMP, weapon != 20, now, roll)
			if err := s.burnMana(n, w, now, capMP, damage, landed); err != nil {
				return err
			}
			continue
		}
		if w.power == 0 {
			n.mu.Lock()
			if n.hp > 0 && !n.resolving {
				if (w.id == 1105 || w.id == 1069 || w.id == 1201) && s.actor != nil {
					s.addSkillHate(n, w)
				} else if w.id != 1049 && w.id != 1273 {
					n.provoke(s.actor)
				}
				if w.id == 1049 && landed && n.raid == nil {
					n.victim = nil
					n.running = false
					n.step = time.Time{}
				}
				if areaInstant(w.id) {
					if w.id == 1412 {
						n.spellTurning(w, now, attr, roll)
					} else {
						s.instantArea(n, w, now, roll)
					}
				}
				if landed {
					if w.id == 1338 {
						capMP := n.data.maxMonsterMP(t.mods)
						if n.magic == nil {
							n.magic = &monsterMagic{mp: capMP}
						}
						n.magic.capacity = capMP
						n.tickCurses(now)
					}
					n.setCurse(now, w.curse, position(s.selected), s.game.geo)
				}
			}
			n.mu.Unlock()
			continue
		}
		damage := elementDamagePower(t, n, w, h.shot, attr, weapon != 20, now, roll, w.magicPower(s.health, t.hp))
		if w.id == 1159 && damage <= 0 {
			s.hateImpact(n, w, now, roll)
			continue
		}
		var applied int32
		if err := s.landMeasured(n, now, damage, w.overHit, &applied); err != nil {
			return err
		}
		if w.id == 1231 {
			if err := s.applyFlare(w, now); err != nil {
				return err
			}
		}
		if (w.id == 1031 || w.id == 1172 || w.id == 1181 || wizardBolt(w.id) || w.id == 1159 || w.id == 1231) && s.actor != nil {
			n.mu.Lock()
			if n.hp > 0 && !n.resolving {
				s.addSkillHate(n, w)
			}
			n.mu.Unlock()
		}
		if w.id == 1417 {
			n.cancelTarget(w, roll(100))
		}
		if w.drain > 0 && applied > 0 {
			s.health = s.recoverHP(t.hp, float64(applied)*w.drain)
		}
		if landed {
			n.mu.Lock()
			if n.hp > 0 && !n.resolving {
				if w.curse.vortex != nil {
					capacity := n.data.maxMonsterMP(t.mods)
					if n.magic == nil {
						n.magic = &monsterMagic{mp: capacity}
					}
					n.magic.capacity = capacity
				}
				n.tickCurses(now)
				n.setCurse(now, w.curse, position(s.selected), s.game.geo)
			}
			n.mu.Unlock()
		}
	}
	if w.id == 367 && h.recipient.actor != nil {
		s.medusaPeer(h, t, now, roll)
	}
	if w.id == 368 {
		return s.vengeance(h, now, roll)
	}
	if w.id == 369 {
		if err := s.evadeShot(now, w); err != nil {
			return err
		}
	}
	if w.focusLimit > 0 {
		if err := s.send(s.gainCharge(w.focusLimit, now), s.penaltyStatus()); err != nil {
			return err
		}
	}
	if chargedArea {
		if err := s.reload(1); err != nil {
			return err
		}
	}
	if err := s.send(s.vitals()); err != nil {
		return err
	}
	if (w.id == 302 || w.id == 245 || fighterStrike(w.id) || energySkill(w.id)) && w.follow && h.target != nil && h.target == s.visible[s.target] && h.target.health(now, 0) > 0 {
		return s.attackOrFollow(now, h.target, t, weapon, nil)
	}
	return nil
}

func elementDamage(t template, n *npc, w *attackSkill, shot, attr float64, armed bool, now time.Time, roll func(int) int) int32 {
	return elementDamagePower(t, n, w, shot, attr, armed, now, roll, float64(w.power))
}
func elementDamagePower(t template, n *npc, w *attackSkill, shot, attr float64, armed bool, now time.Time, roll func(int) int, power float64) int32 {
	def := n.spellDefence(now) * math.Trunc(n.data.Stats.Defence.Magic) * factor(&t.mods.men, n.data.Stats.Men) * float64(n.data.Level+89) / 100
	if def <= 0 {
		return 0
	}
	rate := t.magicCriticalBase()
	if armed {
		rate *= factor(&t.mods.wit, t.wit)
	}
	crit := rate > float64(roll(1000))
	damage := 91 * math.Sqrt(t.magic*shot) / def * power
	chance := 100 - int(math.Round(float64(float32(math.Pow(1.3, float64(n.data.Level-w.magicLevel))))))
	if roll(100) >= chance {
		if roll(100) < chance && n.data.Level-t.level <= 9 {
			damage /= 2
		} else {
			damage = 1
		}
	} else if crit {
		damage *= 3
	}
	spread := t.spread
	if !armed {
		spread = 5 + int32(math.Sqrt(float64(t.level)))
	}
	return int32(damage * rollFactor(spread, func(max int32) int32 { return int32(roll(int(max))) }) * attr)
}

// Catch up different elements in timestamp order. Otherwise map iteration
// can move regeneration ahead of an earlier drain after a long server tick.
func (n *npc) tickVortexMana(now time.Time) {
	m := n.magic
	for {
		var due appliedCurse
		for _, v := range n.curses {
			if v.manaTicks() && v.period > 0 && !v.next.After(now) && v.next.Before(v.until) && (due.npcCurse == nil || v.next.Before(due.next)) {
				due = v
			}
		}
		if due.npcCurse == nil {
			return
		}
		m.recover(due.next, m.capacity, n.data.Stats.HP.MPRegen)
		if m.regen.IsZero() {
			m.regen = due.next.Add(regenPeriod)
		}
		m.mp = max(0, m.mp-due.value*float64(float32(due.period.Milliseconds())/1000))
		due.next = due.next.Add(due.period)
		n.curses[due.group] = due
	}
}
