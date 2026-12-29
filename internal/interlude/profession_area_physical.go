package interlude

import (
	"fmt"
	"time"
)

func rangedArea(id int32) bool   { return id == 24 || id == 361 }
func danceArea(id int32) bool    { return id == 367 || id == 84 || id == 407 || id == 408 }
func physicalArea(id int32) bool { return poleAura(id) || rangedArea(id) || danceArea(id) }

func (d skillDefinition) bindPhysicalArea(w *attackSkill, p map[*int32]string) error {
	if poleAura(d.ID) {
		return d.bindPole(w, p)
	}
	bad := fmt.Errorf("unexpected physical area %d", d.ID)
	w.element = -1
	p[&w.area], p[&w.hate] = d.AreaRange, d.EffectPoints
	if d.ID == 367 {
		return d.bindMedusa(w, p)
	}
	weapon := map[int32]string{24: "BOW", 361: "POLE", 84: "DUAL", 408: "DUAL"}[d.ID]
	if d.Conditions.Using.Kind != weapon || len(d.Effects) == 0 {
		return bad
	}
	if weapon != "" {
		w.weapons = []string{weapon}
	}
	if rangedArea(d.ID) {
		if d.AffectLimit != "5-12" || d.OverHit != "true" || d.RawRange != "500" || d.RawEffectRange != "1000" {
			return bad
		}
		w.minTargets, w.extraTargets, w.overHit = 5, 12, true
		p[&w.escape] = d.RawEffectRange
		if d.ID == 24 {
			if d.Mode != "A1" || len(d.Effects) != 1 || d.Effects[0].Name != "PhysicalDamage" {
				return bad
			}
			p[&w.cool] = d.RawCool
			return nil
		}
	} else {
		if d.RawRange != "" || d.OverHit != "" || len(d.Effects) != 2 || d.Effects[0].Name != "PhysicalDamage" {
			return bad
		}
		w.aura = true
		delete(p, &w.reach)
		p[&w.escape] = d.AreaRange
	}
	if d.Mode != "A2" || d.Debuff != "true" || d.LevelBonus != "1" || d.Property != "CON" && d.Property != "MEN" {
		return bad
	}
	c := &npcCurse{group: d.Group, con: d.Property == "CON"}
	w.curse = c
	p[&c.priority], p[&w.activation], p[&w.levelBonus] = d.Priority, d.Activation, d.LevelBonus
	secs, err := d.scalar(d.Lifetime)
	if err != nil || secs > 120 {
		return bad
	}
	c.life = time.Duration(secs) * time.Second
	e := d.Effects[len(d.Effects)-1]
	switch d.ID {
	case 361:
		if d.Group != "STUN" || d.Trait != "SHOCK" || !c.con || d.IgnoreShield != "true" || len(d.Effects) != 3 || d.Effects[0].Name != "TargetCancel" || d.Effects[1].Name != "PhysicalDamage" || e.Name != "Stun" || len(e.Mul) != 2 || e.Mul[0].Stat != "pDef" || e.Mul[1].Stat != "mDef" || e.Mul[0].Raw != e.Mul[1].Raw {
			return bad
		}
		p[&w.cancelRate], p[&w.hpCost], p[&w.physicalCrit] = d.Effects[0].Chance, d.HPConsume, d.BaseCritRate
		c.value, err = d.scalar(e.Mul[0].Raw)
	case 84:
		if d.Group != "POISON" || !c.con || d.Trait != "POISON" || e.Name != "DamOverTime" || e.Ticks != 5 {
			return bad
		}
		p[&w.cool] = d.RawCool
		c.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		c.value, err = d.scalar(e.Power)
	case 407, 408:
		if c.con || e.Name != "Debuff" {
			return bad
		}
		if d.ID == 407 {
			if d.Group != "ALL_SPEED_DOWN" || len(e.Mul) != 3 || e.Mul[0].Stat != "runSpd" || e.Mul[0].Raw != "0.9" || e.Mul[1].Stat != "pAtkSpd" || e.Mul[2].Stat != "mAtkSpd" || e.Mul[1].Raw != e.Mul[2].Raw {
				return bad
			}
		} else if d.Group != "ALL_ATTACK_DOWN" || len(e.Mul) != 2 || e.Mul[0].Stat != "mAtk" || e.Mul[1].Stat != "pAtk" || e.Mul[0].Raw != e.Mul[1].Raw {
			return bad
		}
		c.value, err = d.scalar(e.Mul[1].Raw)
	}
	return err
}
