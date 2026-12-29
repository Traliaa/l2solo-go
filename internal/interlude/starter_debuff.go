// CT0 Formulas.calcEffectSuccess, DamOverTime, Sleep and CreatureAI.onActionAfraid.
package interlude

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"time"
)

type npcCurse struct {
	group        string
	priority     int32
	life, period time.Duration
	value        float64
	con          bool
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
		m.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		m.value, err = d.scalar(e.Power)
	case "Debuff":
		if len(e.Mul) != 1 || m.group != "SPEED_DOWN" && m.group != "ATTACK_TIME_UP" {
			return bad
		}
		m.value, err = d.scalar(e.Mul[0].Raw)
	case "Fear", "Sleep":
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
	def := math.Trunc(d.Stats.Defence.Magic) * factor(&mods.men, d.Stats.Men) * float64(d.Level+89) / 100
	if def <= 0 {
		return 0
	}
	stat := d.Stats.Men
	if w.curse.con {
		stat = d.Stats.Con
	}
	if shot != 4 {
		shot = 1
	}
	chance := float64((w.magicLevel-d.Level+3)*w.levelBonus+w.activation+30-stat) * math.Sqrt(magic*shot) * 11 / def
	// CT0 DefenceTrait 4045. Apply the multiplier before the skill chance clamp.
	if w.id == 1092 || w.id == 1097 {
		for _, r := range d.SkillList {
			if r.ID == 4045 {
				if w.id == 1092 {
					return 0
				}
				chance *= .1
				break
			}
		}
	}
	return max(10, min(90, chance*1.01))
}
func (s *play) curseHit(n *npc, h impact, now time.Time) error {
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
	landed := float64(rand.IntN(100)) < w.curseChance(n.data, t.mods, t.magic, h.shot)
	n.mu.Lock()
	if n.hp > 0 && !n.resolving {
		n.provoke(s.actor)
		if landed {
			n.setCurse(now, m, position(s.selected), s.game.geo)
		}
	}
	n.mu.Unlock()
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
func (n *npc) setCurse(now time.Time, m *npcCurse, src point, geo *region) {
	if old, ok := n.curses[m.group]; ok && now.Before(old.until) && old.priority > m.priority {
		return
	}
	if n.curses == nil {
		n.curses = map[string]appliedCurse{}
	}
	v := appliedCurse{npcCurse: m, until: now.Add(m.life), next: now.Add(m.period)}
	if m.group == "TURN_FLEE" {
		p := n.location()
		radians := math.Atan2(float64(p.y-src.y), float64(p.x-src.x))
		v.away = geo.getValidLocation(p, point{int32(float64(p.x) + 500*math.Cos(radians)), int32(float64(p.y) + 500*math.Sin(radians)), p.z}, geoPolicy{})
		n.step = now
		n.travel = 0
	}
	n.curses[m.group] = v
}

// All observers share the same next tick under npc.mu. Periodic damage is nonlethal.
func (n *npc) tickCurses(now time.Time) {
	for key, v := range n.curses {
		if v.period > 0 && !now.Before(v.next) {
			for !now.Before(v.next) && v.next.Before(v.until) {
				amount := min(n.hp-1, int32(v.value*float64(float32(v.period.Milliseconds())/1000)))
				if amount > 0 {
					n.hp -= amount
					delete(n.curses, "SLEEP")
				}
				v.next = v.next.Add(v.period)
			}
			n.curses[key] = v
		}
		if !now.Before(v.until) {
			delete(n.curses, key)
			if key == "SLEEP" || key == "TURN_FLEE" {
				n.step = time.Time{}
				n.running = false
			}
		}
	}
}
func (n *npc) curseFactor(group string) float64 {
	if v, ok := n.curses[group]; ok {
		return v.value
	}
	return 1
}
