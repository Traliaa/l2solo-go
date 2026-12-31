// CT0 NpcData, AttackableAI.thinkAttack, Creature, Formulas and DamOverTime.
// Ordinary targeted spells and area poison. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

func (p *gamePack) loadMonsterDots(root string) error {
	for _, cell := range p.npcs {
		for _, n := range cell {
			d := n.data
			if (!n.monster() && d.Type != "RaidBoss" && d.Type != "GrandBoss") || d.hasDots() {
				continue
			}
			for _, ref := range d.SkillList {
				if _, ok := monsterDotSpecs[ref.ID]; !ok {
					continue
				}
				if p.dots == nil {
					if err := p.readMonsterDots(root); err != nil {
						return err
					}
				}
				rank, err := strconv.ParseInt(ref.Level, 10, 32)
				w := p.dots[[2]int32{ref.ID, int32(rank)}]
				if err != nil || w == nil || ((!w.physicalDot() || w.power > 0 && !w.directPhysical()) && !finitePositive(d.Stats.Attack.Magic)) || (w.physicalDot() && d.Stats.Attack.Speed <= 0) || !finitePositive(d.Stats.HP.MP) {
					return fmt.Errorf("invalid monster %d skill %d/%s or caster stats", d.ID, ref.ID, ref.Level)
				}
				bucket := 0
				if w.reach > 150 {
					bucket = 1
				}
				d.dotSkills[bucket] = append(d.dotSkills[bucket], w)
			}
		}
	}
	return nil
}

func (w *attackSkill) dotEffect(now time.Time) herbEffect {
	m := w.curse
	stat := ""
	if w.id == 412 && m.group == "HIT_DOWN" {
		return herbEffect{cleansable: w.cleansable, stat: "accCombat", id: w.id, level: w.rank, group: m.group, priority: m.priority, amount: -m.value, duration: m.life, until: now.Add(m.life)}
	}
	switch m.group {
	case "STUN":
		if w.id == 362 {
			stat = "armorCrush"
		}
	case "PA_DOWN":
		stat = "pAtk"
	case "ATTACK_TIME_UP":
		stat = "pAtkSpd"
	case "SPEED_DOWN":
		stat = "runSpdMul"
	}
	return herbEffect{cleansable: w.cleansable, stat: stat, id: w.id, level: w.rank, group: m.group, priority: m.priority, amount: m.value, duration: m.life, period: m.period, next: now.Add(m.period), until: now.Add(m.life)}
}

// DamOverTime defaults to canKill=false. Preserve fractional HP and process
// overdue ticks before removal, even when a session update arrived late.
func (s *play) tickDots(now time.Time) bool {
	before, mp := s.health, s.mp
	for id, h := range s.boosts {
		if id == 441 || id == 341 {
			continue
		}
		if h.period <= 0 || h.next.IsZero() || now.Before(h.next) {
			continue
		}
		if id == 1229 || greaterHeal(id) {
			s.greaterTick(now, h)
			continue
		}
		damage := h.amount * float64(float32(h.period.Milliseconds())/1000)
		for !h.next.After(now) && h.next.Before(h.until) {
			delete(s.boosts, 441)
			if h.group == "DOT_MP" {
				s.setMana(float64(s.mp) + s.mpPart - damage)
			} else if s.health > 1 {
				s.health = max(1, s.health-damage)
			}
			h.next = h.next.Add(h.period)
		}
		s.boosts[id] = h
	}
	s.meditationTick(now)
	s.touchLifeTick(now)
	return s.health != before || s.mp != mp
}

// Launch and impact are serialized under npc.mu.
type monsterMagic struct {
	capacity     float64
	spell        *attackSkill
	cooldowns    map[int32]time.Time
	resolved     time.Time
	cast         time.Duration
	targets      []knownPeer
	target       *participant
	checked      bool
	ready, regen time.Time
	mp           float64
}

func (d *npcData) maxMonsterMP(mods *statMods) float64 {
	return math.Trunc(float64(float32(d.Stats.HP.MP)) * factor(&mods.men, d.Stats.Men))
}
func (m *monsterMagic) recover(now time.Time, capacity, regen float64) {
	if m.regen.IsZero() || now.Before(m.regen) {
		return
	}
	ticks := now.Sub(m.regen)/regenPeriod + 1
	m.mp = min(capacity, m.mp+float64(ticks)*max(1, regen))
	m.regen = m.regen.Add(ticks * regenPeriod)
	if m.mp == capacity {
		m.regen = time.Time{}
	}
}
func (m *monsterMagic) spend(now time.Time, cost int32) {
	if cost <= 0 {
		return
	}
	if m.regen.IsZero() {
		m.regen = now.Add(regenPeriod)
	}
	m.mp -= float64(cost)
}

func (s *play) beginMonsterDot(n *npc, now time.Time, roll func(int32) int32) packet {
	return s.beginMonsterCast(n, now, roll, nil)
}
func (s *play) beginMonsterCast(n *npc, now time.Time, roll func(int32) int32, pet *participant) packet {
	if !n.data.hasDots() || n.running || n.victim != nil || s.game.geo == nil {
		return nil
	}
	if _, fleeing := n.curses["TURN_FLEE"]; fleeing || n.fleeOnce != nil {
		return nil
	}
	from, to := n.location(), position(s.selected)
	if pet != nil {
		to = s.pet.pos
	}
	// AttackableAI checks short range first, then long. A disabled skill
	// does not cause a reroll inside its own range list.
	for bucket, list := range n.data.dotSkills {
		if len(list) == 0 || roll(100) >= 7+roll(9) || bucket == 0 && distance2(from, to) > 150 {
			continue
		}
		w := list[0]
		if len(list) > 1 {
			w = list[roll(int32(len(list)))]
		}
		if n.curses["SILENCE_ALL"].npcCurse != nil || !monsterDotSpecs[w.id].magic && now.Before(n.curses["SILENCE_PHYSICAL"].until) || monsterDotSpecs[w.id].magic && n.curses["SILENCE"].npcCurse != nil {
			continue
		}
		// AttackableAI.checkSkillCastConditions runs before the slot roll.
		// Physical mute blocks non-static magic as well as physical skills.
		if fieldControlSkill(w.id) {
			if now.Before(n.curses["SILENCE_PHYSICAL"].until) {
				continue
			}
			mp := n.data.maxMonsterMP(s.game.mods)
			if n.magic != nil {
				n.magic.recover(now, mp, n.data.Stats.HP.MPRegen)
				mp = n.magic.mp
			}
			if float64(w.cost) >= mp {
				continue
			}
		}
		if w.reach > 0 && distance3(from, to) >= float64(w.reach) || n.magic != nil && now.Before(n.magic.cooldowns[w.id]) {
			continue
		}
		if pet != nil && w.area <= 0 {
			continue
		}
		if !s.fieldControlAllowed(n, w, from, to, roll) {
			continue
		}
		if msg := s.startMonsterCast(n, w, now, from, to, pet); msg != nil {
			return msg
		}
	}
	return nil
}
func (s *play) startMonsterCast(n *npc, w *attackSkill, now time.Time, from, to point, pet *participant) packet {
	stats := n.data.Stats
	mods := s.game.mods
	capacity := n.data.maxMonsterMP(mods)
	if n.magic == nil {
		n.magic = &monsterMagic{mp: capacity}
	}
	m := n.magic
	m.recover(now, capacity, stats.HP.MPRegen)
	cost := n.spellCost(now, w.cost, monsterDotSpecs[w.id].magic)
	if m.mp <= float64(cost) || m.mp < float64(w.initial+cost) || !s.game.geo.canSeeTarget(from, to) {
		return nil
	}
	if w.area > 0 {
		m.targets = s.monsterAreaTargets(n, w, pet)
		if len(m.targets) == 0 {
			return nil
		}
	}
	m.spend(now, w.initial)
	speed := max(1, int32(333*factor(&mods.wit, stats.Wit)*n.curseFactor("vortexCast")))
	cast := max(550, int32(float64(w.hit+w.cool)/float64(speed)*333))
	delay := int32(float64(w.reuse) * n.curseFactor("REUSE_DELAY_UP"))
	reuse := int32(float32(delay) * (333 / float32(speed)))
	if w.physicalDot() {
		speed = max(1, int32(math.Round(float64(stats.Attack.Speed)*mods.dexAt(stats.Dex)*n.curseFactor("ATTACK_TIME_UP"))))
		cast = max(500, int32(float64(w.hit+w.cool)/float64(speed)*300))
		reuse = int32(float64(delay) * (333 / float64(speed)))
	}
	if w.id == 5117 || w.id == 5118 {
		cast = w.hit + w.cool
		reuse = w.reuse
	}
	m.spell, m.target, m.checked = w, s.actor, false
	m.ready = now.Add(time.Duration(reuse) * time.Millisecond)
	if reuse > 0 {
		if m.cooldowns == nil {
			m.cooldowns = make(map[int32]time.Time)
		}
		m.cooldowns[w.id] = m.ready
	}
	m.cast = time.Duration(cast) * time.Millisecond
	n.ready = now.Add(m.cast)
	n.step = time.Time{}
	target := s.selected.ObjectID
	if pet != nil {
		target = pet.id
		m.target = pet
	}
	if monsterDotSpecs[w.id].target == "AURA" {
		to, target = from, n.id
	} else {
		n.face(from, to)
	}
	return packet{0x48}.ints(n.id, target, w.id, w.rank, cast, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z)
}

func (w *attackSkill) monsterChance(d *npcData, mods *statMods, t template) float64 {
	return w.monsterChanceWithPower(d, mods, t, 1)
}
func (w *attackSkill) monsterChanceWithPower(d *npcData, mods *statMods, t template, power float64) float64 {
	if w.activation > 99 {
		return 100
	}
	stat := t.con
	if farmDebuff(w.id) || monsterDotSpecs[w.id].property == "MEN" {
		stat = t.men
	} else if monsterDotSpecs[w.id].property == "WIT" {
		stat = t.wit
	}
	base := float64((w.magicLevel-t.level+3)*w.levelBonus+w.activation+30-stat) * t.professionResistance(w.trait) * t.traits.elementFactor(d.attackPowers(), w)
	if w.physicalDot() {
		return max(0, min(25, base*t.traits.debuffFactor()))
	}
	if t.mDef <= 0 {
		return 0
	}

	magic := math.Trunc(d.Stats.Attack.Magic) * math.Pow(factor(&mods.intel, d.Stats.Int), 2) * math.Pow(float64(d.Level+89)/100, 2)
	// CT0 0.1.27 Player.ini bounds.
	return max(0, min(25, base*math.Sqrt(magic*power)*11/float64(t.mDef)*t.traits.debuffFactor()))
}

// Creature.onMagicLaunchedTimer uses the integer collision radius and
// rechecks line of sight only for skill times longer than 550 ms.
func (s *play) monsterLaunchTarget(n *npc, from, to point) bool {
	m := n.magic
	return distance3(from, to) < float64(m.spell.escape)+math.Trunc(n.data.Radius.Value) &&
		(m.cast <= 550*time.Millisecond || s.game.geo.canSeeTarget(from, to))
}

func (s *play) finishMonsterDot(n *npc, now time.Time, roll func(int32) int32, c *monsterCounter) []packet {
	w, m := n.magic.spell, n.magic
	var out []packet
	if !m.checked {
		if now.Before(n.ready.Add(-400 * time.Millisecond)) {
			return nil
		}
		from, to := n.location(), position(s.selected)
		if !s.monsterLaunchTarget(n, from, to) {
			m.target = nil
			return []packet{packet{0x49}.ints(n.id)}
		}
		m.checked = true
		out = append(out, packet{0x76}.ints(n.id, w.id, w.rank, 1, s.selected.ObjectID))
	}
	if now.Before(n.ready) {
		return out
	}
	m.target = nil
	stats := n.data.Stats
	m.recover(now, n.data.maxMonsterMP(s.game.mods), stats.HP.MPRegen)
	cost := n.spellCost(now, w.cost, monsterDotSpecs[w.id].magic)
	if m.mp < float64(cost) {
		return out
	}
	m.spend(now, cost)
	t, _, _ := s.attributes()
	if w.curse == nil {
		if w.directPhysical() {
			return append(out, s.monsterSkillHit(n, t, now, roll, c)...)
		}
		return append(out, s.raidMagicHit(n, t, now, roll)...)
	}
	// Skill.applyEffects decides the continuous part first. Instant effects
	// run independently and may kill the recipient before the DoT is installed.
	// Skill.applyEffects rejects hostile effects on invulnerable targets at impact.
	landed := !s.invincible(now) && n.acceptDebuff(w, t, s.game.mods, now, roll)
	if w.power > 0 && !w.directPhysical() {
		out = append(out, s.raidMagicHit(n, t, now, roll)...)
	} else if w.power > 0 {
		out = append(out, s.monsterSkillHit(n, t, now, roll, c)...)
	}
	if !landed || s.health <= 0 {
		return out
	}
	if s.applyModifier(now, w.dotEffect(now)) {
		out = append(out, s.controlPackets(w.curse.group)...)
		out = append(out, s.effects(now))
	}
	return out
}
