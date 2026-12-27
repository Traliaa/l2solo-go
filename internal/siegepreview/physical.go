package siegepreview

import "math"

// Signed headings are stored in radians. Missing heading means a frontal hit.
func (c *combatant) face(pos Point) {
	from := c.Actor.Position
	if pos.X != from.X || pos.Y != from.Y {
		c.Heading = math.Atan2(pos.Y-from.Y, pos.X-from.X)
		c.Oriented = true
	}
}
func angle(c, o *combatant) float64 {
	a, b := c.Actor.Position, o.Actor.Position
	if !o.Oriented || a.X == b.X && a.Y == b.Y {
		return 0
	}
	return math.Abs(math.Remainder(math.Atan2(a.Y-b.Y, a.X-b.X)-o.Heading, 2*math.Pi)) * 180 / math.Pi
}
func hitChance(acc, evasion, angle, z float64, night bool) float64 {
	m := 100.
	if z > 50 {
		m += 3
	} else if z < -50 {
		m -= 3
	}
	if angle > 120 {
		m += 10
	} else if angle > 60 {
		m += 5
	}
	if night {
		m -= 10
	}
	return min(.98, max(.2, (80+2*(acc-evasion))*10*m/100/1000))
}
func (s Skill) blow() bool { return s.ID == 16 || s.ID == 30 || s.ID == 263 || s.ID == 344 }
func (s Skill) landRate(dex int, angle float64) float64 {
	if s.ID == 30 && angle <= 120 {
		return 0
	}
	if !s.blow() || s.ID == 30 || s.ID == 344 {
		return 100
	}
	rate := 60.
	if angle > 120 {
		rate = 70
	} else if angle <= 60 {
		rate = 50
	}
	if dex == 0 {
		dex = 20
	}
	return rate * (1 + float64(dex-20)/100)
}

type physicalHit struct {
	damage                 int64
	critical, shield, miss bool
}
type strike struct {
	a, d                      Physical
	attack, defence, angle, z float64
	bow, night                bool
	skill                     Skill
	charge                    Charge
}

// HitRules.melee and physicalSkill. The normal attack and dagger land gates
// are resolved before the defender's shield. C4 perfect block defaults to zero.
func (h strike) resolve(roll func() float64) physicalHit {
	s := h.skill
	if s.ID == 0 && roll() > hitChance(h.a.Accuracy, h.d.Evasion, h.angle, h.z, h.night) {
		return physicalHit{miss: true}
	}
	if s.blow() {
		chance := s.landRate(h.a.DEX, h.angle)
		if chance <= 0 || s.ID != 30 && s.ID != 344 && chance < roll()*100 {
			return physicalHit{miss: true}
		}
	}
	result := physicalHit{}
	def := h.defence
	if h.d.ShieldRate > 0 && h.angle <= h.d.ShieldAngle/2 {
		rate := h.d.ShieldRate * dexMod(min(99, h.d.DEX))
		if h.bow {
			rate *= 1.3
		}
		roll() // perfect block check, zero in the source
		if rate > roll()*100 {
			result.shield = true
			def += h.d.ShieldDef
		}
	}
	def = max(1, def)
	power := h.attack*h.charge.boost() + float64(s.Power)
	mult := h.a.CritDamageMul
	if mult == 0 {
		mult = 1
	}
	if s.blow() {
		result.damage = int64(math.Round(70*(mult*power+h.a.CritDamageAdd*6.5)/def + h.a.Spread*roll()))
		return result
	}
	result.critical = s.ID == 0 && h.a.Critical > roll()*1000
	damage := 70 * power / def
	if result.critical {
		damage = 2*mult*damage + 70*h.a.CritDamageAdd/def
	}
	variation := math.Floor(roll()*(2*h.a.Spread+1)) - h.a.Spread
	result.damage = int64(math.Round(damage * (1 + variation/100)))
	if (s.ID == 345 || s.ID == 346 || s.ID == 347) && 150*strMod(h.a.STR) > roll()*1000 {
		result.critical = true
		result.damage *= 2
	}
	return result
}
func (c *combatant) profile() Physical {
	if c.Physical != nil {
		return c.jewels().physical(*c.Physical)
	}
	level := max(c.member.Level, c.NPCLevel)
	dex := c.NPCDex
	if dex <= 0 {
		dex = 30
	}
	base := float64(level) + 6*math.Sqrt(float64(dex))
	return c.jewels().physical(Physical{DEX: dex, Accuracy: base + c.NPCAccuracy, Evasion: base, Spread: c.NPCSpread})
}
func (e *encounter) physical(c, o *combatant, s Skill, q Charge) int64 {
	n := e.weaponDamage(c, o, s, q)
	if v := o.Resist["bow"]; v > 0 && c.Weapon.Kind == "Weapon.Bow" {
		return int64(float64(n) * v)
	}
	return n
}
func (e *encounter) weaponDamage(c, o *combatant, s Skill, q Charge) int64 {
	if c.Physical == nil && o.Physical == nil && !s.blow() && s.ID != 347 && s.ID != 345 && s.ID != 346 {
		return int64(e.rawDamage(c, o, s, q))
	}
	h := strike{a: c.profile(), d: o.defensiveProfile(), attack: c.attackPower() * c.factor("might", "curse_weakness"), defence: o.pDef(),
		angle: angle(c, o), z: c.Actor.Position.Z - o.Actor.Position.Z, bow: c.Weapon.Kind == "Weapon.Bow", night: e.world.Night, skill: s, charge: q}
	result := h.resolve(e.world.roll)
	if result.miss {
		e.log("miss", c, o, int64(s.ID))
		return 0
	}
	if result.shield {
		e.log("block", c, o, int64(s.ID))
	}
	if result.critical {
		e.log("physical_crit", c, o, int64(s.ID))
	}
	return result.damage
}
