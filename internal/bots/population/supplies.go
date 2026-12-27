// Solo supply policy adapted from L2Solo a09aef1 HealingPotionStock,
// RestPotion, ShotStock, ConsumableTarget and KitRule. No inventory writes.
package population

import (
	"math"
)

const EscapeScroll = 736

type Inventory map[int]int64

var gradual = [...]struct {
	id   int
	heal float64
}{{1060, 112}, {727, 336}, {1061, 336}, {1539, 700}}

type PotionView struct {
	Bag                                             Inventory
	Casting, ActiveHot, DangerMoment, HandledDanger bool
	// Between fights: effective seated regen per second, income and NPC prices.
	PerSecond    Regen
	HourAdena    float64
	Prices       map[int]int64
	SurvivalLine int64
}

// CombatPotion is for a live PvE encounter with a living target.
func (h Hunter) CombatPotion(v Recovery, p PotionView) int {
	if v.HP <= 0 || v.MaxHP <= 0 || p.Casting || p.ActiveHot || p.HandledDanger && !p.DangerMoment {
		return 0
	}
	ratio := v.HP / v.MaxHP
	line := 0.35
	if h.manaRole() {
		line = 0.25
	}
	if !p.DangerMoment && ratio > line {
		return 0
	}
	if ratio <= 0.12 && p.Bag[1540] > 0 {
		return 1540
	}
	required := max(1, v.MaxHP*0.65-v.HP)
	best := 0
	for _, b := range gradual {
		if p.Bag[b.id] <= 0 {
			continue
		}
		best = b.id
		if b.heal >= required {
			break
		}
	}
	return best
}

func (h Hunter) RestPotion(v Recovery, p PotionView) int {
	missing := 0.95*v.MaxHP - v.HP
	if v.HP <= 0 || missing <= 0 || p.Casting || p.ActiveHot || p.HourAdena <= 0 || p.PerSecond.HP <= 0 || v.petLow(0.95) {
		return 0
	}
	mp := 0.0
	if h.manaRole() || h.SelfHealWithMP {
		mp = max(0, 0.95*v.MaxMP-v.MP) / max(0.01, p.PerSecond.MP)
	}
	left := func(hp float64) float64 { return max(mp, hp/max(0.01, p.PerSecond.HP)) }
	spare := -max(0, p.SurvivalLine)
	best, gain := 0, 0.0
	for _, b := range gradual {
		held := p.Bag[b.id]
		spare += max(0, held)
		if held <= 0 || b.heal > missing || p.Prices[b.id] <= 0 {
			continue
		}
		saved := (left(missing)-left(missing-b.heal))/3600*p.HourAdena - float64(p.Prices[b.id])
		if saved > gain {
			best, gain = b.id, saved
		}
	}
	if spare <= 0 {
		return 0
	}
	return best
}

// Weapon grade is 0..5 (NG,D,C,B,A,S). Spirit and PreferBlessed come from
// the resolved class and the earning decision, respectively.
type Charge struct {
	Grade                 int
	Spirit, PreferBlessed bool
	PerAction             int64
}

func (c Charge) Items(bag Inventory) (id, beginner int) {
	if c.Grade < 0 || c.Grade > 5 {
		return 0, 0
	}
	if !c.Spirit {
		if c.Grade == 0 {
			return 1835, 5789
		}
		return 1462 + c.Grade, 0
	}
	if c.Grade == 0 {
		beginner = 5790
	}
	normal, blessed := 2509+c.Grade, 3947+c.Grade
	need := max(1, c.PerAction)
	if bag[blessed] >= need || c.PreferBlessed && bag[normal] < need && (beginner == 0 || bag[beginner] < need) {
		return blessed, 0
	}
	return normal, beginner
}

type SupplyRates struct {
	ShotUse, PotionUse, RestUse                        float64
	ShotBenefit, PotionBenefit, ScrollHours, HourAdena float64
	RestockShots, ShotsPay, Closed                     bool
	// SlotHours and FreeLoad already account for planned stacks and scroll.
	SlotHours, FreeLoad, DropLoadPerHour float64
}
type Supplies struct {
	Bag       Inventory
	Wallet    int64
	Weapon    Charge
	Rates     SupplyRates
	Mass      map[int]float64
	ListPrice map[int]int64
}
type Stock struct {
	ID                         int
	Held, Target, Refill, Line int64
	Benefit                    float64
}
type Kit struct {
	Hours                  float64
	Potions, Shots, Scroll Stock
	Reserve                int64
}

func (s Supplies) hours(shot, potion int) float64 {
	r := s.Rates
	room, load := r.FreeLoad, max(0, r.DropLoadPerHour)
	for _, kind := range []struct {
		id  int
		use float64
	}{{shot, r.ShotUse}, {potion, r.PotionUse + r.RestUse}} {
		mass := max(0, s.Mass[kind.id])
		if kind.use > 0 {
			room -= mass
			load += kind.use * mass * 1.1
		}
	}
	if room <= 0 {
		return 0
	}
	if load > 0 {
		return max(0, min(r.SlotHours, room/load))
	}
	return max(0, r.SlotHours)
}
func units(n float64) int64 {
	if !(n > 0) || math.IsInf(n, 0) {
		return 0
	}
	return int64(math.Ceil(min(n, math.MaxInt32)))
}
func stock(id int, current int64, use, benefit, hours float64, canBuy bool) Stock {
	line := units(use)
	target := max(line, units(use*hours*1.1-1e-9))
	refill := target
	if !canBuy {
		target = min(current, target)
		refill = 0
	}
	return Stock{id, current, target, refill, line, max(0, benefit)}
}

func (s Supplies) Kit(level int, prices map[int]int64) Kit {
	potion := 1060
	if level >= 20 {
		potion = 1061
	}
	shot, beginner := s.Weapon.Items(s.Bag)
	held := s.Bag[shot]
	if beginner != 0 {
		held += s.Bag[beginner]
	}
	r := s.Rates
	use := r.ShotUse
	if held > 0 && !r.ShotsPay || held <= 0 && !r.RestockShots {
		use = 0
	}
	hours := s.hours(shot, potion)
	k := Kit{Hours: hours, Shots: stock(shot, held, use, r.ShotBenefit, hours, r.RestockShots),
		Potions: stock(potion, s.Bag[potion], r.PotionUse, r.PotionBenefit, hours, true),
		Scroll:  Stock{ID: EscapeScroll, Held: s.Bag[EscapeScroll], Benefit: r.ScrollHours}}
	for _, row := range []Stock{k.Shots, k.Potions} {
		price := s.ListPrice[row.ID]
		if price <= 0 {
			price = prices[row.ID]
		}
		k.Reserve += row.Refill * min(math.MaxInt32, max(0, price))
	}
	if r.RestUse > 0 {
		cap := s.Bag[potion] + max(0, s.Wallet-k.Reserve)/max(1, prices[potion])
		k.Potions.Target = max(k.Potions.Target, min(cap, units((r.PotionUse+r.RestUse)*hours*1.1-1e-9)))
	}
	if !r.Closed && (k.Scroll.Held > 0 || r.ScrollHours*r.HourAdena > float64(prices[EscapeScroll])) {
		k.Scroll.Target = 1
	}
	return k
}

// Equivalent or stronger gradual potions count toward the actual purchase.
// Quick potions are reserved for emergencies.
func (s Supplies) potionCount(id int) int64 {
	var n int64
	for _, b := range gradual {
		if b.id == 1060 && id != 1060 {
			continue
		}
		n += max(0, s.Bag[b.id])
	}
	return n
}
