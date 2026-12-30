package interlude

import (
	"slices"
	"time"
)

// Starter skills remain usable after the first transfer. available controls
// the class, minimum level, next rank and implemented server handlers.
func qaStarterLesson(class, id int32) bool {
	switch class {
	case 18, 19, 20:
		return id == 58 || id == 77 || id == 91
	case 31, 32, 33:
		return id == 77 || id == 91 || id == 294
	case 44, 45, 46:
		return id == 295
	case 53, 56, 57:
		return id == 150
	}
	return false
}

func qaFirstLesson(class, id int32) bool {
	switch class {
	case 4, 19, 32, 5, 20, 33:
		return id == 147 || id == 217 || id == 232
	case 45, 56, 46, 57:
		return id == 260 && class == 57 || id == 100 || id == 211 || id == 212 || id == 227 || id == 231 ||
			id == 205 && (class == 56 || class == 57) || id == 257 && (class == 45 || class == 46)
	}
	return false
}

func (s *play) qaLessonFits(v skillLearn) bool {
	switch v.ID {
	case 147:
		return v.Def.Mode == "P" && v.Def.Bonus > 0
	case 217, 232:
		if v.Def.Mode != "P" || v.Def.Bonus <= 0 {
			return false
		}
		t, _, _ := s.bag().attributes(s.base())
		return v.ID == 217 && t.swordOrBlunt || v.ID == 232 && t.heavyArmor
	case 205, 227, 231, 257:
		if v.Def.Mode != "P" || len(v.Def.passive) == 0 {
			return false
		}
		t, _, _ := s.bag().attributes(s.base())
		return slices.ContainsFunc(v.Def.passive, func(op passiveOp) bool { return op.enabled(&t) })
	case 211, 212:
		return v.Def.Mode == "P" && len(v.Def.passive) > 0
	case 150:
		return v.Def.Bonus > 1
	case 294, 295:
		return v.Def.Bonus > 0
	case 260:
		if !qaFirstLesson(s.selected.ClassID, v.ID) || !qaHammerDefinition(v.Def) {
			return false
		}
	case 3, 16, 29, 56, 58, 70, 77, 91, 100:
	default:
		return true
	}
	w := v.Def.Attack
	if w == nil || w.id != v.ID || w.rank != v.Level || w.initial < 0 || w.cost <= 0 || w.hit <= 0 {
		return false
	}
	// Budget at full MP, independent of temporary depletion or reuse.
	t := s.base()
	if float64(w.initial+w.cost) > t.mp*.75 {
		return false
	}
	if w.physical() {
		for _, item := range s.bag() {
			if item.EquippedSlot == 7 {
				return slices.Contains(w.weapons, item.def.weaponType)
			}
		}
		return false
	}
	if v.ID == 58 {
		return w.heal > 0
	}
	return v.ID == 70 || w.selfBuff()
}

// bindStrike resolves the rank-specific CT0 costs, damage and stun.
func qaHammerDefinition(d skillDefinition) bool {
	w := d.Attack
	return d.ID == 260 && !d.disabled && d.Mode == "A2" && d.TargetKind == "ONE" &&
		w != nil && w.id == d.ID && w.rank > 0 && w.rank == d.DisplayLevel && w.initial == 0 &&
		w.power > 0 && w.cost > 0 && w.hit > 0 && w.reuse > 0 && w.reach > 0 && w.area == 0 && !w.aura &&
		w.curse != nil && w.curse.group == "STUN" && len(w.weapons) == 1 && w.weapons[0] == "BLUNT"
}

// Prefer Hammer Crush over the inherited Stun Attack regardless of book
// order. Leave movement, final target checks and charges to the normal cast.
func (s *play) qaHammerReady(now time.Time, n *npc, t template) bool {
	if !s.qaPilot || t.class != 57 || t.level < 40 || n == nil || n.data == nil || !huntSpawn(n) ||
		s.visible[n.id] != n || s.physicalMuted(now) || !finitePositive(t.mp) {
		return false
	}
	for _, d := range t.skills {
		if !qaHammerDefinition(d) {
			continue
		}
		w := d.Attack
		if float64(s.mp-w.cost) < t.mp*.25 || !s.canUsePhysical(now, w) {
			return false
		}
		n.mu.Lock()
		alive := n.hp > 0
		n.mu.Unlock()
		return alive
	}
	return false
}

// Only at engagement, before starting an attack. Leave the selected mob
// alone: the ordinary skill handler resolves self-only casts.
func (s *play) qaSelfSkill(now time.Time, t template) int32 {
	var aura int32
	for _, d := range t.skills {
		w := d.Attack
		if d.disabled || w == nil || w.id != d.ID || w.rank != d.DisplayLevel || !qaStarterLesson(t.class, d.ID) || !w.selfOnly() || !s.canCastModifier(now, t, w) || float64(s.mp-w.initial-w.cost) < t.mp*.25 {
			continue
		}
		if d.ID == 58 {
			if w.heal > 0 && s.health < t.hp*.55 {
				return d.ID
			}
			continue
		}
		if w.modifier == nil || s.health < t.hp*.7 {
			continue
		}
		active := false
		for id, b := range s.boosts {
			if now.Before(b.until) && (id == d.ID || w.modifier.group != "" && b.group == w.modifier.group) {
				active = true
				break
			}
		}
		if !active {
			aura = d.ID
		}
	}
	return aura
}

type qaLessonRetry struct {
	npc, skill, rank int32
	until            time.Time
}

// SkillLearn.xml also lists warehouse keepers. Require the handler that
// accepts SkillList and compare both walking legs of the actual gate route.
func (m *courseMap) qaLessonDistance(s *play, n *npc, lesson skillLearn, now time.Time) (float64, bool) {
	switch n.data.Type {
	case "Trainer", "VillageMaster", "Folk":
	default:
		return 0, false
	}
	from, to := position(s.selected), n.location()
	d := distance3(from, to)
	q := s.qaTravel.lessonRetry
	if now.Before(q.until) && lesson.ID == q.skill && lesson.Level == q.rank && (n.data.ID == q.npc || d > 220) {
		return 0, false
	}
	if !qaMerchantFloor(s.game.geo, to) {
		return 0, false
	}
	speed := float64(s.speed())
	if gate, i := m.gate(s, to, now); gate != nil {
		v := s.game.gates[gate.data.ID][i]
		d = distance3(from, gate.location()) + distance3(point{v.X, v.Y, v.Z}, to) + 3*speed
	}
	// The course ends after two minutes even if every click succeeds.
	return d, d <= 120*speed
}
