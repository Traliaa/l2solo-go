// Adapted from CT0 Formulas.calcShldUse and LocationUtil. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"strings"
)

// CT0 compares the two angles directly, even across the 360/0 seam.
func shieldSector(direction float64, heading, degrees int32) bool {
	return degrees >= 360 || math.Abs(direction-float64(heading)/182.044444444) <= float64(degrees/2)
}

type shieldResult struct {
	defence          int32
	success, perfect bool
}

func (d itemDef) isShield() bool {
	return d.slot == 8 && d.kind == 1 && !d.sigil && d.stats["rShld"] > 0
}

// Ordinary monster melee against an shield including learned and active modifiers.
// Player.ini 0.1.27 uses additive defence and AltPerfectShieldBlockRate 10.
func (b bag) blockMelee(target point, heading int32, attacker point, t template, roll func(int32) int32) shieldResult {
	for i := range b {
		item := &b[i]
		if item.EquippedSlot != 8 {
			continue
		}
		d := &item.def
		if !d.isShield() {
			return shieldResult{}
		}
		rate, defence, angle := t.blockStats(d)
		if rate <= 1e-6 || !shieldSector(combatDirection(target, attacker), heading, angle) {
			return shieldResult{}
		}
		if roll(100) > 90 {
			return shieldResult{perfect: true}
		}
		if rate > float64(roll(100)) {
			return shieldResult{success: true, defence: defence}
		}
		return shieldResult{}
	}
	return shieldResult{}
}

type blockModifier struct {
	stat  string
	value float64
}

// Only learned passive skills contribute here. Temporary effects are read
// from the active buff groups, never from the list of available spells.
func (d *skillDefinition) resolveBlock() error {
	var stat string
	switch d.ID {
	case 153, 382, 3547, 3548, 3549, 3550, 3580:
		stat = "rShld"
	case 383, 429, 3578:
		stat = "sDef"
	case 316:
		stat = "shieldDefAngle"
	default:
		return nil
	}
	if d.Mode != "P" {
		return fmt.Errorf("expected passive shield skill %d", d.ID)
	}
	for _, e := range d.Effects {
		if e.Name != "Buff" {
			continue
		}
		raw := ""
		if stat == "shieldDefAngle" && e.Set.Stat == stat {
			raw = e.Set.Raw
		}
		for _, m := range e.Mul {
			if m.Stat != stat {
				continue
			}
			raw = m.Raw
			if d.ID == 153 {
				if m.Using.Kind != "SHIELD" {
					return fmt.Errorf("missing shield condition for %d", d.ID)
				}
				raw = m.Value
			}
		}
		if raw != "" {
			v, err := d.scalar(strings.TrimSpace(raw))
			if err != nil {
				return err
			}
			d.block = blockModifier{stat, v}
			return nil
		}
	}
	return fmt.Errorf("missing %s for skill %d", stat, d.ID)
}

func (t template) blockStats(d *itemDef) (float64, int32, int32) {
	rate, defence, angle := float64(d.stats["rShld"]), float64(d.stats["sDef"]), int32(120)
	for _, s := range t.skills {
		switch s.block.stat {
		case "rShld":
			rate *= s.block.value
		case "sDef":
			defence *= s.block.value
		case "shieldDefAngle":
			angle = int32(s.block.value)
		}
	}
	for _, b := range t.boosts {
		switch b.stat {
		case "bowDefence":
			if b.shieldScale > 0 {
				defence *= b.shieldScale
			}
		case "rShld":
			rate *= b.amount
		case "sDef":
			defence *= b.amount
		}
	}
	// CT0 applies MUL before ADD, regardless of activation order.
	var extra float64
	for _, a := range t.stances {
		rate *= a.spec.rate
		defence *= a.spec.scale
		extra += a.spec.extra
		if a.spec.angle > 0 {
			angle = 120 + a.spec.angle
		}
	}
	return rate * t.mods.dexAt(t.dex), int32(defence + extra), angle
}
