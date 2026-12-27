package siegepreview

import (
	"math"
	"slices"
)

// C4EquipmentItemSkills (L2Solo a09aef1), skills 3557–3563. Read the
// paperdoll directly so changing gear never leaves a dispellable buff behind.
type jewelSet uint8

const (
	antharas jewelSet = 1 << iota
	valakas
	baium
	zaken
	queenAnt
	orfen
	core
)

func (u *Fighter) jewels() jewelSet {
	var j jewelSet
	if u != nil && u.Bag != nil {
		for _, id := range u.Bag.Equipped {
			if id >= 6656 && id <= 6662 {
				j |= 1 << uint(id-6656)
			}
		}
	}
	return j
}
func (j jewelSet) has(v jewelSet) bool { return j&v != 0 }

func (j jewelSet) vulnerability(effect string) float64 {
	n := 1.
	switch effect {
	case "bleed":
		if j.has(antharas) {
			n *= .2
		}
		if j.has(zaken) {
			n *= .4
		}
		if j.has(orfen) {
			n *= .6
		}
	case "stun", "shock", "derangement":
		if j.has(antharas) {
			n *= .3
		}
		if j.has(zaken) {
			n *= .4
		}
	case "root":
		if j.has(baium) {
			n *= .4
		}
		if j.has(queenAnt) {
			n *= .6
		}
	case "poison":
		if j.has(baium) {
			n *= .2
		}
		if j.has(queenAnt) {
			n *= .4
		}
		if j.has(core) {
			n *= .6
		}
	case "sleep":
		if j.has(valakas) {
			n *= .2
		}
	case "fire", "surrender_to_fire":
		if j.has(valakas) {
			n *= .85
		}
	case "earth", "surrender_to_earth", "decay":
		if j.has(antharas) {
			n *= .85
		}
	}
	return n
}

func (c *combatant) vulnerability(effect string) float64 {
	n, ok := c.Resist[effect]
	if !ok {
		n = 1
	}
	return n * c.jewels().vulnerability(effect)
}

func (j jewelSet) physical(p Physical) Physical {
	for _, item := range []jewelSet{queenAnt, baium} {
		if j.has(item) {
			p.Accuracy += 2
			if p.CritDamageMul == 0 {
				p.CritDamageMul = 1
			}
			p.CritDamageMul *= 1.15
		}
	}
	if j.has(core) {
		p.Accuracy++
	}
	return p
}

func (j jewelSet) heal(n int64) int64 {
	f := 1.
	if j.has(antharas) {
		f *= 1.1
	}
	if j.has(zaken) {
		f *= 1.1
	}
	if j.has(orfen) {
		f *= 1.06
	}
	return int64(math.Round(float64(n) * f))
}
func (c *combatant) lifeSteal() float64 {
	if c.Weapon.Kind == "Weapon.Bow" {
		return 0
	}
	n := c.protection(1268, 6, 7, 8, 9) + c.protection(310, 8)
	j := c.jewels()
	if j.has(antharas) {
		n += 4
	}
	if j.has(zaken) {
		n += 4
	}
	return n
}

func (j jewelSet) speed() float64 {
	if j.has(baium) {
		return 1.04
	}
	return 1
}
func (j jewelSet) cost(n int64) int64 {
	if j.has(antharas) && n > 0 {
		return max(1, int64(math.Round(float64(n)*.95)))
	}
	return n
}
func (j jewelSet) reuse(ms int64) int64 {
	if j.has(valakas) {
		return int64(math.Round(float64(ms) * .9))
	}
	return ms
}
func (c *combatant) magicAttack() float64 {
	if c.jewels().has(valakas) {
		return c.MAtk * 1.08
	}
	return c.MAtk
}

func (u *Fighter) syncEpicHP() {
	add := int64(0)
	if u.jewels().has(valakas) {
		add = 445
	}
	if add != u.EpicHP {
		u.MaxHP += add - u.EpicHP
		u.EpicHP = add
		u.HP = min(u.HP, u.MaxHP)
	}
}

func (p Physical) expectedCrit() float64 {
	mult := p.CritDamageMul
	if mult == 0 {
		mult = 1
	}
	return 1 + min(1, max(0, p.Critical/1000))*(2*mult-1)
}

// Prefer a less resisted control within its existing tactical role. Never
// reorder the learned skill slice, which belongs to the fighter snapshot.
func (c *combatant) controlOrder(o *combatant) []Skill {
	j := o.jewels()
	if j == 0 {
		return c.Skills
	}
	skills := slices.Clone(c.Skills)
	for i, s := range skills {
		if s.Kind != "control" && s.Kind != "debuff" || j.vulnerability(s.Effect) >= 1 {
			continue
		}
		best := i
		chance := func(v Skill) float64 { return v.BaseChance * o.vulnerability(v.Effect) }
		for k := i + 1; k < len(skills); k++ {
			v := skills[k]
			if v.Kind == s.Kind && chance(v) > chance(skills[best]) {
				best = k
			}
		}
		skills[i], skills[best] = skills[best], skills[i]
	}
	return skills
}

// Score normal attacks with the expected critical multiplier and healing
// from actual HP loss, excluding shielded CP and reflected damage.
func (c *combatant) meleeValue(o *combatant, base float64) float64 {
	j := c.jewels()
	if !j.has(queenAnt | baium | zaken | antharas) {
		return min(float64(o.HP), base)
	}
	n := base * c.profile().expectedCrit()
	if c.Weapon.Kind == "Weapon.Bow" {
		return min(float64(o.HP), n) * j.speed()
	}
	dealt, _ := reflectHit(int64(n), o.reflectRate(), o.MaxHP)
	lost := min(o.HP, max(0, dealt-o.CP))
	heal := absorbHP(c.lifeSteal(), lost, c.HP, c.MaxHP)
	return (min(float64(o.HP+o.CP), float64(dealt)) + float64(heal)) * j.speed()
}
