package interlude

import (
	"fmt"
	"math"
	"time"
)

func poleAura(id int32) bool { return id == 245 || id == 347 || id == 36 || id == 48 || id == 452 }

func (d skillDefinition) bindPole(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected pole skill %d", d.ID)
	if d.Conditions.Using.Kind != "POLE" || d.ID != 245 && d.RawRange != "" {
		return bad
	}
	w.weapons = []string{d.Conditions.Using.Kind}
	w.aura = true
	w.element = -1
	if d.ID == 245 || d.ID == 347 {
		if d.Mode != "A1" || d.OverHit != "true" || len(d.Effects) == 0 || d.Effects[len(d.Effects)-1].Name != "PhysicalDamage" {
			return bad
		}
		w.overHit = true
		p[&w.area], p[&w.hate] = d.AreaRange, d.EffectPoints
		if d.ID == 245 {
			if len(d.Effects) != 1 || d.AffectLimit != "5-12" || d.NextAttack != "true" || d.RawEffectRange != "400" {
				return bad
			}
			w.aura = false
			w.follow = true
			w.minTargets, w.extraTargets = 5, 12
			p[&w.cool], p[&w.escape] = d.RawCool, d.RawEffectRange
			return nil
		}
		if len(d.Effects) != 2 || d.Effects[0].Name != "TargetCancel" || d.Effects[0].Chance != "60" || d.IgnoreShield != "true" || d.AffectLimit != "6-12" || d.Element != "3" || d.RawCool != "" {
			return bad
		}
		w.element = 3
		p[&w.escape], p[&w.activation] = d.AreaRange, d.Effects[0].Chance
		p[&w.elementPower], p[&w.hpCost], p[&w.physicalCrit] = d.ElementPower, d.HPConsume, d.BaseCritRate
		delete(p, &w.reach)
		return nil
	}
	delete(p, &w.reach)
	p[&w.area], p[&w.escape], p[&w.hate], p[&w.cool] = d.AreaRange, d.AreaRange, d.EffectPoints, d.RawCool
	if d.ID == 452 {
		if d.RawPower != "" || d.OverHit != "" || len(d.Effects) != 2 || d.Effects[0].Name != "Stun" || d.Effects[1].Name != "TargetCancel" || d.Effects[1].Chance != "50" {
			return bad
		}
		delete(p, &w.power)
	} else {
		if d.OverHit != "true" || d.IgnoreShield != "true" || d.AffectLimit != "6-12" || len(d.Effects) == 0 || d.Effects[0].Name != "PhysicalDamage" {
			return bad
		}
		w.overHit = true
		if d.ID == 36 {
			if d.Mode != "A1" || len(d.Effects) != 1 {
				return bad
			}
			return nil
		}
		if len(d.Effects) != 2 || d.Effects[1].Name != "Stun" {
			return bad
		}
	}
	if d.Mode != "A2" || d.Group != "STUN" || d.Priority != "1" || d.Lifetime != "9" || d.Debuff != "true" || d.Property != "CON" || d.Trait != "SHOCK" || d.Activation != "50" || d.LevelBonus != "1" {
		return bad
	}
	w.curse = &npcCurse{group: d.Group, priority: 1, life: 9 * time.Second, con: true}
	p[&w.activation], p[&w.levelBonus] = d.Activation, d.LevelBonus
	return nil
}

// CT0 Formulas.calcPhysDam: the charge doubles P.Atk before adding skill power.
func (s *play) areaStrike(n *npc, t template, w *attackSkill, now time.Time, charged bool, roll func(int) int) error {
	_, pos := s.game.bonus.condition(position(s.selected), n, gameMinutes(s.game.reference, now) < 360)
	def := n.activeFactor("PD_UP", now) * n.shadeDefence(now) * math.Trunc(n.data.Stats.Defence.Physical) * float64(n.data.Level+89) / 100
	attr := 1.0
	if lethalSkill(w.id) {
		element, power := t.traits.power.attack(w)
		if element < 0 && t.traits.fire > 0 {
			element, power = 0, t.traits.fire
		}
		attr = n.elementBonus(&attackSkill{element: element, elementPower: power}, now)
		if lethalDagger(w.id) {
			shot := 1.0
			if charged {
				shot = 2
			}
			return s.landLethal(n, w, now, w.blowDamage(t, def, pos, shot, 1, attr, roll), attr, roll)
		}
	}
	attack := t.attack
	if charged {
		attack *= 2
	}
	draw := func(k int32) int32 { return int32(roll(int(k))) }
	if def <= 0 {
		return nil
	}
	damage := 76 * (attack + float64(w.power)) * pos / def
	if w.physicalCrit > 0 && w.physicalCritical(t, roll(1000)) {
		damage = damage*2*max(1, t.traits.criticalDamage)*t.criticalPosition(pos)*s.powerStat(4699, "critDmg", 1) + t.critAdd*77/def
	}
	damage *= rollFactor(t.spread, draw)
	damage *= rollFactor(t.spread, draw)
	if damage > 0 && damage < 1 {
		damage = 1
	}
	if bowStrike(w.id) || w.id == 24 || w.id == 407 && s.bag().hasBow() {
		damage *= n.bowMultiplier(now)
	}
	if w.id == 343 {
		return s.landLethal(n, w, now, int32(damage*attr), attr, roll)
	}
	if w.id == 223 {
		power := t.strikePower(w)
		damage *= n.elementBonus(&power, now)
	} else if w.id == 347 || w.id == 280 || t.traits.fire > 0 {
		damage *= s.spellAttribute(n, w, now)
	}
	return s.landSkill(n, now, int32(damage), w.overHit)
}
