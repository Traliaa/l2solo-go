package siegepreview

import (
	"math"
	"slices"
)

// C4SkillRules. An empty element has no elemental modifier.
func element(id int) string {
	switch id {
	case 4683, 4690, 1171, 1181, 1230, 1296, 1083, 1191, 306:
		return "fire"
	case 309, 1223, 1233:
		return "earth"
	case 4137, 1175, 1295, 1071, 1182, 307:
		return "water"
	case 1176, 1177, 1239, 1074, 1189, 308:
		return "wind"
	}
	return ""
}

var defenseNames = map[int]string{
	86: "reflect_damage", 110: "ultimate_defense", 111: "ultimate_evasion",
	305: "song_of_vengeance", 306: "song_of_flame_guard", 307: "dance_of_aqua_guard", 308: "song_of_storm_guard", 310: "dance_of_vampire",
	1071: "surrender_to_water", 1074: "surrender_to_wind", 1083: "surrender_to_fire",
	1086: "haste", 1182: "resist_aqua", 1189: "resist_wind", 1191: "resist_fire",
	1232: "blazing_skin", 1238: "freezing_skin", 1243: "bless_shield", 1268: "vampiric_rage", 1352: "elemental_protection",
	1056: "cancel", 1350: "warrior_bane", 1351: "mage_bane",
}

func defensiveSkill(s *Skill) bool {
	name := defenseNames[s.ID]
	if name == "" {
		return false
	}
	s.Effect = name
	s.Kind = "buff"
	switch s.ID {
	case 110, 111, 86:
		s.Kind = "self"
	case 305, 306, 307, 308, 310:
		s.Aura = true
		s.Radius = 1000
	case 1086:
		s.Factor = skillLevel(s.Level, []int{115, 133}) / 100
	case 1243:
		s.Factor = skillLevel(s.Level, []int{105, 110, 115, 120, 125, 130}) / 100
	case 1071, 1074, 1083:
		s.Kind = "debuff"
	case 1056, 1350, 1351:
		s.Kind = "dispel"
		s.BaseChance = 80
		if s.ID == 1056 {
			s.BaseChance = 25
		} else {
			s.MagicLevel = 76
			if s.ID == 1351 {
				s.MagicLevel = 77
			}
		}
	}
	return true
}

func (c *combatant) modifier(id int) float64 {
	trait := element(id)
	if trait == "" {
		return 1
	}
	result := 1.
	if f := c.Resist[trait]; f > 0 {
		result = f
	}
	for _, status := range c.Effects {
		s := status.Skill
		if s.ID == 1352 {
			if trait == "fire" {
				result *= .7
			} else {
				result *= .8
			}
			continue
		}
		if element(s.ID) != trait {
			continue
		}
		switch s.ID {
		case 306, 307, 308:
			result *= .7
		case 1182, 1189, 1191:
			result *= skillLevel(s.Level, []int{85, 77, 70}) / 100
		case 1071, 1074:
			result *= 1.3
		case 1083:
			if s.Level <= 3 {
				result *= 1.25
			} else {
				result *= 1.3
			}
		}
	}
	return result * c.jewels().vulnerability(trait)
}

func (c *combatant) protection(id int, values ...int) float64 {
	for _, a := range c.Effects {
		if a.Skill.ID == id {
			return skillLevel(a.Skill.Level, values)
		}
	}
	return 0
}
func (c *combatant) pDef() float64 {
	return c.Defence*c.factor("shield", "song_of_earth", "decrease_p_def", "curse_of_shade") + c.protection(110, 1800, 3600)
}
func (c *combatant) mDef() float64 {
	md := c.MDef
	if c.Bag != nil {
		md += c.Bag.JewelDef
	}
	return md*c.shadeDef()*c.factor("curse_gloom") + c.protection(110, 1350, 2700)
}
func (c *combatant) reflectRate() float64 {
	var reflect float64
	if c.jewels().has(valakas) {
		reflect += 5
	}
	for _, a := range c.Effects {
		if a.Skill.Effect == "boss_reflect_damage" {
			reflect += a.Skill.Factor
		}
	}
	return reflect + c.protection(86, 10, 15, 20) + c.protection(1232, 10, 15, 20) + c.protection(1238, 10, 15, 20) + c.protection(305, 20)
}

func reflectHit(damage int64, percent float64, maxHP int64) (int64, int64) {
	redirected := min(damage, int64(float64(damage)*max(0, percent)/100))
	return damage - redirected, min(redirected, maxHP)
}
func absorbHP(percent float64, hpDamage, hp, maxHP int64) int64 {
	return max(0, min(maxHP-hp, int64(percent/100*float64(hpDamage))))
}

// Reflection applies only to normal melee. Apply its return before healing,
// without generating another swing, cast break, or an action for the defender.
func (e *encounter) melee(h blow) {
	c, o := h.from, h.to
	if !o.Actor.Alive {
		return
	}
	if c.Weapon.Kind == "Weapon.Bow" {
		e.damage(h, "hit")
		return
	}
	before := o.HP
	dealt, reflected := reflectHit(h.damage, o.reflectRate(), o.MaxHP)
	if dealt > 0 {
		e.damage(blow{c, o, dealt}, "hit")
	}
	if reflected > 0 && c.Actor.Alive {
		e.damage(blow{o, c, reflected}, "reflect")
	}
	if !c.Actor.Alive {
		return
	}
	n := absorbHP(c.lifeSteal(), before-o.HP, c.HP, c.MaxHP)
	if n > 0 {
		c.HP += n
		e.log("vampire", c, c, n)
	}
}

func lethalChance(level, target, magic int) float64 {
	level, target = max(1, level), max(1, target)
	delta := (magic+level)/2 - 1 - target
	if magic <= 0 || delta >= -3 {
		return 2 * float64(level) / float64(target)
	}
	if delta >= -9 {
		return 0
	}
	return 2.0 / 15
}
func (e *encounter) skillHit(c, o *combatant, s Skill, n int64) {
	lethal := (s.ID == 343 || s.ID == 344) && !o.LethalImmune && o.HP > 1 && e.world.roll()*100 < lethalChance(c.member.Level, max(o.NPCLevel, o.member.Level), 76)
	e.damage(blow{c, o, n}, "skill_hit")
	if lethal && o.HP > 0 {
		o.HP = 1
		if o.id > 0 {
			o.CP = 1
		}
		e.log("lethal", c, o, int64(s.ID))
	}
}

func (s Skill) removes(a Skill) bool {
	if a.Undispellable || a.Kind != "buff" && a.Kind != "self" {
		return false
	}
	switch s.ID {
	case 1056:
		return true
	case 1350:
		return a.ID == 1086 || a.ID == 1204
	case 1351:
		return a.ID == 1059 || a.ID == 1085
	}
	return false
}
func (s Skill) removeChance(level int) float64 {
	if s.ID == 1056 {
		return max(25, min(75, 150/float64(1+max(1, level))))
	}
	return max(40, min(95, 180/float64(1+max(1, level))))
}
func (e *encounter) dispel(c, o *combatant, s Skill, q Charge) {
	if !c.enemy(o) {
		return
	}
	if !e.lands(c, o, s, q) {
		e.log("resist", c, o, int64(s.ID))
		return
	}
	o.Effects = slices.DeleteFunc(o.Effects, func(a Status) bool {
		if !s.removes(a.Skill) || e.world.roll()*100 >= s.removeChance(a.Skill.Level) {
			return false
		}
		e.log("dispel", c, o, int64(a.Skill.ID))
		return true
	})
}

func (c *combatant) defensiveProfile() Physical {
	p := c.profile()
	p.Evasion += c.protection(111, 20, 25)
	p.ShieldRate *= c.factor("bless_shield")
	return p
}
func (c *combatant) elementScore(s Skill) float64 {
	return math.Round(180 * math.Log2(max(.01, min(2, c.modifier(s.ID)))))
}
