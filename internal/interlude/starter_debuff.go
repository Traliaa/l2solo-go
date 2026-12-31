// CT0 Formulas.calcEffectSuccess, DamOverTime, Sleep and CreatureAI.onActionAfraid.
package interlude

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

type npcCurse struct {
	blocksTrait, abyss, fractionalDot bool
	resist                            [6]float64
	vortex                            *vortexEffect
	group                             string
	priority                          int32
	life, period                      time.Duration
	value                             float64
	con                               bool
}
type appliedCurse struct {
	*npcCurse
	until, next time.Time
	away        point
}

func hostileMagic(id int32) bool {
	switch id {
	case 1092, 1095, 1097, 1100, 1168, 1184, 1206:
		return true
	}
	return false
}
func (d skillDefinition) resolveCurse(w *attackSkill) error {
	bad := fmt.Errorf("invalid starter curse %d", d.ID)
	single := d.MagicKind == "1" && d.TargetKind == "ONE" && w.id != 4036
	area := w.id == 4036 && d.TargetKind == "AREA" && d.MagicKind == "1"
	if (!single && !area) || d.Debuff != "true" || len(d.Effects) == 0 {
		return bad
	}
	rank, err := d.scalar(d.Priority)
	if err != nil {
		return err
	}
	secs, err := strconv.Atoi(d.Lifetime)
	if err != nil || secs <= 0 {
		return bad
	}
	m := &npcCurse{group: d.Group, priority: int32(rank), life: time.Duration(secs) * time.Second, con: d.Property == "CON"}
	e := d.Effects[0]
	if w.id == 1184 {
		if e.Name != "MagicalDamage" || len(d.Effects) != 2 {
			return bad
		}
		e = d.Effects[1]
	}
	switch e.Name {
	case "DamOverTime":
		supported := m.group == "POISON" || m.group == "DOT_ATTR" || w.id == 4088 && m.group == "BLEEDING"
		if e.Ticks <= 0 || !supported {
			return bad
		}
		m.fractionalDot = hostileMagic(w.id)
		m.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		m.value, err = d.scalar(e.Power)
	case "Debuff":
		if len(e.Mul) != 1 || m.group != "SPEED_DOWN" && m.group != "ATTACK_TIME_UP" {
			return bad
		}
		m.value, err = d.scalar(e.Mul[0].Raw)
	case "Fear", "Sleep":
		if w.id == 1097 {
			if m.group != "SLEEP" || e.Name != "Sleep" || d.Trait != "SLEEP" || d.Wake != "true" || len(d.Effects) != 2 || d.Effects[1].Name != "DefenceTrait" || d.Effects[1].ResistSleep != "100" {
				return bad
			}
			m.blocksTrait = true
		}
		if m.group != "TURN_FLEE" && m.group != "SLEEP" {
			return bad
		}
	default:
		return bad
	}
	w.curse = m
	return err
}
func (w *attackSkill) curseChance(d *npcData, mods *statMods, magic, shot float64) float64 {
	return w.elementChance(d, mods, magic, shot, 1)
}
func (w *attackSkill) elementChance(d *npcData, mods *statMods, magic, shot, attribute float64) float64 {
	if w.id == 1289 || w.id == 1291 {
		return 100
	}
	stat := d.Stats.Men
	if w.curse != nil && w.curse.con {
		stat = d.Stats.Con
	}
	if shot != 4 {
		shot = 1
	}
	chance := float64((w.magicLevel-d.Level+3)*w.levelBonus + w.activation + 30 - stat)
	if w.id != 302 && !w.physicalDot() && !hateAura(w.id) && !fighterStrike(w.id) {
		def := math.Trunc(d.Stats.Defence.Magic) * factor(&mods.men, d.Stats.Men) * float64(d.Level+89) / 100
		if def <= 0 {
			return 0
		}
		chance = chance * math.Sqrt(magic*shot) * 11 / def
	}
	if w.id == 223 {
		chance *= d.stingTraitBonus()
	}
	// CT0 DefenceTrait 4045. Apply the multiplier before the skill chance clamp.
	if w.id == 92 || w.id == 1336 || w.id == 1338 || controlStrike(w.id) || stunStrike(w.id) || w.id == 361 || w.id == 48 || w.id == 452 || w.id == 107 || w.id == 404 || w.id == 437 || w.id == 1247 || w.id == 1092 || w.id == 1097 || w.id == 1072 || w.id == 1208 || w.id == 1246 || w.id == 1272 {
		for _, r := range d.SkillList {
			if r.ID == 4045 {
				if w.id == 1336 || w.id == 1338 || w.id == 353 || w.id == 358 || w.id == 437 || w.id == 1092 || w.id == 1246 || w.id == 1272 {
					return 0
				}
				chance *= .1
				break
			}
		}
	}
	// Player.ini overrides the Java defaults for these CT0 spells.
	if hostileMagic(w.id) || w.id == 1164 || elementalSpell(w.id) || w.reflectable {
		return max(0, min(25, chance*attribute*1.01))
	}
	return max(10, min(90, chance*attribute*1.01))
}
func (s *play) curseHit(n *npc, h impact, now time.Time, roll int) error {
	w := h.spell
	if n.castleTower || n.castleGuard && !s.guardHostile(n) || s.health <= 0 || s.mp < w.cost || s.game.geo == nil || distance3(position(s.selected), n.location()) > float64(w.escape)+s.base().radius[s.selected.Sex] || !s.game.geo.canSeeTarget(position(s.selected), n.location()) {
		return s.send(packet{0x49}.ints(s.selected.ObjectID))
	}
	t, _, _ := s.attributes()
	s.mp -= w.cost
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	if h.damage > 0 {
		if err := s.land(n, now, h.damage); err != nil {
			return err
		}
	}
	m := w.curse
	landed := float64(roll) < w.curseChance(n.data, t.mods, t.magic, h.shot)
	n.mu.Lock()
	if n.hp > 0 && !n.resolving {
		n.provoke(s.actor)
		if landed {
			// A refresh must not erase damage already due from the old effect.
			if len(n.curses) > 0 {
				n.tickCurses(now)
			}
			n.setCurse(now, m, position(s.selected), s.game.geo)
		}
	}
	n.mu.Unlock()
	if h.announced {
		return s.send(s.mana())
	}
	return s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, n.id), s.mana())
}
func (n *npc) provoke(a *participant) {
	if n.castleGuard {
		n.guardAggro(guardFocus{owner: a}, 0, 1)
		return
	}
	if n.hate == nil {
		n.hate = map[*participant]int64{}
		n.damage = map[*participant]int64{}
	}
	n.hate[a]++
}
func fearDestination(p, src point, geo *region) point {
	radians := math.Atan2(float64(p.y-src.y), float64(p.x-src.x))
	return geo.getValidLocation(p, point{int32(float64(p.x) + 500*math.Cos(radians)), int32(float64(p.y) + 500*math.Sin(radians)), p.z}, geoPolicy{})
}
func (n *npc) setCurse(now time.Time, m *npcCurse, src point, geo *region) {
	// A refresh must not discard due ticks between two AI pulses.
	if m.group == "BLEEDING" {
		if old, ok := n.curses[m.group]; ok && old.period > 0 && !now.Before(old.next) {
			n.tickCurses(now)
		}
	}
	if m.group == "PA_DOWN" && now.Before(n.weakUntil) {
		if m.priority < n.weakness.priority {
			return
		}
		n.weakUntil = time.Time{}
	}
	if m.blocksTrait && (m.group == "ROOT_PHYSICALLY" || m.group == "ROOT_MAGICALLY") {
		if now.Before(n.curses["ROOT_PHYSICALLY"].until) || now.Before(n.curses["ROOT_MAGICALLY"].until) {
			return
		}
		n.running = false
		n.travel = 0
		n.step = now
	}
	if old, ok := n.curses[m.group]; ok && now.Before(old.until) && (old.blocksTrait || old.priority > m.priority) {
		return
	}
	if n.curses == nil {
		n.curses = map[string]appliedCurse{}
	}
	v := appliedCurse{npcCurse: m, until: now.Add(m.life), next: now.Add(m.period)}
	if m.group == "TURN_FLEE" {
		n.fleeOnce = nil
		v.away = fearDestination(n.location(), src, geo)
		n.step = now
		n.travel = 0
	}
	n.curses[m.group] = v
}

// All observers share the same next tick under npc.mu. Periodic damage is nonlethal.
func (n *npc) tickCurses(now time.Time) {
	if n.magic != nil && len(n.curses) > 0 {
		n.tickVortexMana(now)
	}
	for key, v := range n.curses {
		if v.vortex == nil && !v.manaTicks() && v.period > 0 && !now.Before(v.next) {
			for !now.Before(v.next) && v.next.Before(v.until) {
				damage := v.value * float64(float32(v.period.Milliseconds())/1000)
				if v.fractionalDot {
					// DamOverTime passes a double to CreatureStatus. Preserve the
					// same HP remainder used by regeneration and never kill.
					hp := float64(n.hp) + n.fraction
					if n.hp > 0 && hp > 1 && damage > 0 {
						left := max(1, hp-damage)
						n.hp = int32(left)
						n.fraction = left - float64(n.hp)
						delete(n.curses, "SLEEP")
					}
				} else if amount := min(n.hp-1, int32(damage)); amount > 0 {
					n.hp -= amount
					delete(n.curses, "SLEEP")
				}
				v.next = v.next.Add(v.period)
			}
			n.curses[key] = v
		}
		if !now.Before(v.until) {
			if key == "HP_REGEN_DOWN" {
				n.regenerate(now)
			}
			delete(n.curses, key)
			if key == "SLEEP" || key == "TURN_FLEE" {
				n.step = time.Time{}
				n.running = false
			}
		}
	}
}
func (n *npc) curseFactor(group string) float64 {
	factor := 1.0
	if c, ok := n.curses["ULTIMATE_DEBUFF"]; ok && c.abyss {
		switch group {
		case "SPEED_DOWN":
			factor = .9
		case "MA_DOWN", "mCritRate":
			factor = .7
		case "vortexCast":
			factor = .8
		}
	} else if ok {
		switch group {
		case "SPEED_DOWN":
			factor = .8
		case "PA_DOWN":
			factor = .9
		case "ATTACK_TIME_UP", "critRate", "critDmg":
			factor = .7
		}
	}
	if v, ok := n.curses["CASTING_TIME_UP"]; ok && group == "vortexCast" {
		factor *= v.value
	}
	if v, ok := n.curses["ALL_SPEED_DOWN"]; ok {
		switch group {
		case "SPEED_DOWN":
			factor *= .9
		case "ATTACK_TIME_UP", "vortexCast":
			factor *= v.value
		}
	}
	if v, ok := n.curses["ALL_ATTACK_DOWN"]; ok && (group == "PA_DOWN" || group == "MA_DOWN") {
		factor *= v.value
	}
	if v, ok := n.curses[group]; ok {
		factor *= v.value
	}
	if group == "SPEED_DOWN" {
		if c, ok := n.curses["SPEED_UP"]; ok {
			factor *= c.value
		}
	}
	for _, v := range n.curses {
		if x := v.vortex; x != nil {
			switch group {
			case "SPEED_DOWN":
				factor *= x.run
			case "ATTACK_TIME_UP":
				factor *= x.attack
			case "vortexCast":
				factor *= x.cast
			}
		}
	}
	return factor
}
