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

func qaStrikeForClass(class, id int32) bool {
	switch id {
	case 92:
		return class == 4 || class == 5
	case 223:
		return class == 32 || class == 33
	case 260:
		return class == 46 || class == 57
	case 190:
		return class == 46
	}
	return false
}

func qaFirstLesson(class, id int32) bool {
	switch class {
	case 4, 19, 32, 5, 20, 33:
		if id == 262 {
			return class == 5
		}
		if id == 45 {
			return class == 4 || class == 5
		}
		return qaStrikeForClass(class, id) || id == 112 || id == 147 || id == 153 || id == 191 || id == 217 || id == 232
	case 45, 56, 46, 57:
		if id == 94 || id == 176 || id == 139 || id == 121 || id == 287 {
			return class == 45 || class == 46
		}
		return qaStrikeForClass(class, id) || id == 34 || id == 148 || id == 100 || id == 211 || id == 212 || id == 227 || id == 231 ||
			id == 205 && (class == 56 || class == 57) || id == 257 && (class == 45 || class == 46)
	}
	return false
}

func (s *play) qaShieldEquipped() bool {
	return slices.ContainsFunc(s.bag(), func(h held) bool {
		return h.EquippedSlot == 8 && h.def.isShield()
	})
}

func (s *play) qaLessonFits(v skillLearn) bool {
	switch v.ID {
	case 287:
		t := s.base()
		return qaFirstLesson(t.class, v.ID) && orcLionheartLesson(t.class, v) && t.level >= v.Required && float64(v.Def.Attack.cost) <= t.mp*.75
	case 94, 139, 176:
		t := s.base()
		return qaFirstLesson(t.class, v.ID) && orcSpiritLesson(t.class, v) && t.level >= v.Required && float64(v.Def.Attack.cost) <= t.mp*.75
	case 121:
		t := s.base()
		return qaFirstLesson(t.class, v.ID) && battleRoarLesson(t.class, v) && t.level >= v.Required && float64(v.Def.Attack.cost) <= t.mp*.75
	case 34:
		t := s.base()
		return qaFirstLesson(t.class, v.ID) && bandageLesson(t.class, v) && t.level >= v.Required && float64(v.Def.Attack.cost) <= t.mp*.75
	case 262:
		// This is a drop-only book in the regular CT0 world.
		return v.Level == v.Def.DisplayLevel && combatBook(v) && qaHolyBlessing(s.base(), v.Def)
	case 112:
		return s.qaArrowLesson(v)
	case 191:
		d := v.Def
		if !qaFirstLesson(s.selected.ClassID, v.ID) || d.Mode != "P" || d.TargetKind != "SELF" || len(v.Books) != 0 || len(d.passive) != 1 {
			return false
		}
		op := d.passive[0]
		return op.stat == "regMp" && op.value > 0 && !op.multiply && op.when == ""
	case 148:
		return v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0 && v.Level == v.Def.DisplayLevel && qaVitalForce(s.selected.ClassID, v.Def)
	case 147:
		return v.Def.Mode == "P" && v.Def.Bonus > 0
	case 153:
		return v.Def.Mode == "P" && v.Def.block.stat == "rShld" && v.Def.block.value > 1 && s.qaShieldEquipped()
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
	case 92, 190, 223, 260:
		if !qaStrikeForClass(s.selected.ClassID, v.ID) || !qaStrikeDefinition(v.Def) {
			return false
		}
	case 45, 58, 70, 77, 91:
		if !qaKnightSpell(s.selected.ClassID, v) {
			return false
		}
	case 3, 16, 29, 56, 100:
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
	if v.ID == 92 {
		return s.qaShieldEquipped()
	}
	if w.physical() {
		for _, item := range s.bag() {
			if item.EquippedSlot == 7 {
				return slices.Contains(w.weapons, item.def.weaponType)
			}
		}
		return false
	}
	if v.ID == 45 || v.ID == 58 {
		return w.heal > 0
	}
	if v.ID == 70 {
		return w.drain > 0 && w.power > 0
	}
	return w.selfBuff()
}

// bindStrike resolves the rank-specific CT0 costs, damage and stun.
func qaStrikeDefinition(d skillDefinition) bool {
	w := d.Attack
	if d.disabled || d.TargetKind != "ONE" || w == nil || w.id != d.ID || w.rank <= 0 || w.rank != d.DisplayLevel || w.initial != 0 ||
		w.cost <= 0 || w.hit <= 0 || w.reuse <= 0 || w.reach <= 0 || w.area != 0 || w.aura {
		return false
	}
	if d.ID == 92 {
		return d.Mode == "A2" && w.power == 0 && w.reach == 40 && w.escape == 400 && w.trait == "SHOCK" && w.curse != nil && w.curse.group == "STUN" && w.curse.con && w.curse.life == 9*time.Second
	}
	if w.power <= 0 {
		return false
	}
	switch d.ID {
	case 223:
		return d.Mode == "A2" && w.reach == 40 && w.escape == 400 && w.follow && w.overHit &&
			w.trait == "BLEED" && w.curse != nil && w.curse.group == "BLEEDING" && w.curse.con && w.curse.value > 0 &&
			slices.Equal(w.weapons, []string{"SWORD", "DAGGER", "DUAL"})
	case 260:
		return d.Mode == "A2" && w.curse != nil && w.curse.group == "STUN" && slices.Equal(w.weapons, []string{"BLUNT"})
	case 190:
		return d.Mode == "A1" && w.curse == nil && slices.Equal(w.weapons, []string{"SWORD", "BLUNT"})
	}
	return false
}

// Both combat modes use the ordinary CT0 target and cast handlers.
// Knights can use Shield Stun from their first transfer.
func (s *play) qaSecondStrike(now time.Time, n *npc, t template) int32 {
	switch t.class {
	case 4:
		if t.level < 20 {
			return 0
		}
	case 32:
		if t.level < 24 {
			return 0
		}
	case 5, 33, 46, 57:
		if t.level < 40 {
			return 0
		}
	default:
		return 0
	}
	if !s.qaPilot || n == nil || n.data == nil || !huntSpawn(n) ||
		s.visible[n.id] != n || s.physicalMuted(now) || !finitePositive(t.mp) {
		return 0
	}
	var best int32
	for i := range t.skills {
		d := &t.skills[i]
		if !qaStrikeForClass(t.class, d.ID) || !qaStrikeDefinition(*d) {
			continue
		}
		w := d.Attack
		if float64(s.mp-w.cost) < t.mp*.25 || !s.canUsePhysical(now, w) {
			continue
		}
		best = d.ID
		if best == 260 {
			break
		}
	}
	if best != 0 {
		n.mu.Lock()
		// Sting also deals immediate damage. An active bleed does not
		// block a new hit after reuse, even if the old bleed is stronger.
		alive := n.hp > 0 && !n.resolving && (best != 92 || !now.Before(n.curses["STUN"].until))
		n.mu.Unlock()
		if !alive {
			return 0
		}
	}
	return best
}

// Unlike Divine Heal, Holy Blessing requires an explicit ONE target.
func qaHolyBlessing(t template, d skillDefinition) bool {
	w := d.Attack
	return t.class == 5 && t.level >= 40 && d.ID == 262 && d.Mode == "A1" && d.MagicKind == "1" &&
		d.TargetKind == "ONE" && !d.disabled && w != nil && w.id == d.ID && w.rank == d.DisplayLevel &&
		w.rank > 0 && w.rank <= 37 && w.reach == 600 && w.escape == 1100 && w.hit > 0 && w.reuse > 0 &&
		w.initial == 0 && w.cost > 0 && w.heal > 0 && float64(w.cost) <= t.mp*.75
}

func (s *play) qaSelfSkill(now time.Time, t template) int32 {
	var aura, heal int32
	for _, d := range t.skills {
		if d.ID == 121 {
			if s.qaBattleRoarReady(now, t, d) {
				return d.ID
			}
			continue
		}
		if d.ID == 34 {
			if s.qaBandageReady(now, t, d) {
				return d.ID
			}
			continue
		}
		w := d.Attack
		if d.disabled || w == nil || w.id != d.ID || w.rank != d.DisplayLevel || !s.canCastModifier(now, t, w) || float64(s.mp-w.initial-w.cost) < t.mp*.25 {
			continue
		}
		if d.ID == 262 && s.health < t.hp*.55 && qaHolyBlessing(t, d) {
			return d.ID
		}
		if !w.selfOnly() || !qaStarterLesson(t.class, d.ID) && (d.ID != 45 || !qaFirstLesson(t.class, d.ID)) {
			continue
		}
		if d.ID == 45 || d.ID == 58 {
			if w.heal > 0 && s.health < t.hp*.55 {
				heal = d.ID
			}
			continue
		}
		if w.modifier == nil || s.health < t.hp*.7 {
			continue
		}
		active := false
		for id, b := range s.boosts {
			if now.Before(b.until) && (id == d.ID || w.modifier.group != "" && b.group == w.modifier.group) {
				// The learned second rank can supersede an active first
				// rank in the same CT0 abnormal group. Keep unknown buffs.
				if b.priority > 0 && b.priority < w.modifier.priority {
					continue
				}
				active = true
				break
			}
		}
		if !active && (aura == 0 || d.ID == 91) {
			aura = d.ID
		}
	}
	if heal != 0 {
		return heal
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
