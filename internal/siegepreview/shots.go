package siegepreview

import "math"

type Weapon struct {
	Slot                 int
	Stats                equipmentStats
	Kind, Rank           string
	Soulshot, Spiritshot int
}
type Loadout struct {
	Training                                  *Training
	Weapon                                    Weapon
	Shots                                     map[int]int
	WIT                                       int
	CritMultiplier, CritAdd                   float64
	CastSpeed, AttackSpeed, SeatedMPPerSecond float64
}

type Charge struct {
	Item, Count int
	Blessed     bool
}

// ShotStock. A partial stack does not charge an action.
func (u *Fighter) charge(magic bool) Charge {
	w := u.Weapon
	grade, ok := map[string]int{"none": 0, "d": 1, "c": 2, "b": 3, "a": 4, "s": 5}[w.Rank]
	if !ok {
		return Charge{}
	}
	count := w.Soulshot
	normal := 1462 + grade
	if grade == 0 {
		normal = 1835
	}
	if magic {
		count = w.Spiritshot
		normal = 2509 + grade
	}
	if count <= 0 {
		return Charge{}
	}
	if magic && u.Shots[3947+grade] >= count {
		return Charge{3947 + grade, count, true}
	}
	if u.Shots[normal] >= count {
		return Charge{normal, count, false}
	}
	if grade == 0 {
		id := 5789
		if magic {
			id++
		}
		if u.Shots[id] >= count {
			return Charge{id, count, false}
		}
	}
	return Charge{}
}
func (e *encounter) spend(c *combatant, q Charge) {
	if q.Count == 0 {
		return
	}
	c.Shots[q.Item] -= q.Count
	e.log("shot", c, c, int64(q.Item))
}
func (q Charge) boost() float64 {
	if q.Blessed {
		return 4
	}
	if q.Count > 0 {
		return 2
	}
	return 1
}
func (q Charge) heal(amount int64) int64 {
	if q.Blessed {
		return amount * 15 / 10
	}
	if q.Count > 0 {
		return amount * 13 / 10
	}
	return amount
}

func (u *Fighter) critRate() float64 {
	mult := u.CritMultiplier
	if mult == 0 {
		mult = 1
	}
	wit := 1.
	if u.Weapon.Kind != "" {
		wit = .4
		for i := 0; i < min(200, u.WIT); i++ {
			wit += wit * .049719998399
		}
	}
	return min(300., max(0., 8*wit*mult+u.CritAdd))
}

func (w *World) roll() float64 {
	w.SpellSeed = w.SpellSeed*1664525 + 1013904223
	return float64(w.SpellSeed) / 4294967296
}

func (c *combatant) castTime(s Skill, q Charge) float64 {
	speed := c.CastSpeed
	if s.Physical {
		speed = c.AttackSpeed
	}
	if speed <= 0 {
		speed = 333
	}
	if !s.Physical {
		speed *= c.factor("acumen", "dance_of_concentration")
	} else {
		speed *= c.factor("dance_of_fury", "haste")
	}
	speed *= c.jewels().speed()
	ms := float64(s.CastMS) / speed * 333
	if !s.Physical && q.Count > 0 {
		ms = math.Floor(ms * .7)
	}
	if s.CastMS >= 500 {
		ms = max(500, ms)
	}
	return ms
}
