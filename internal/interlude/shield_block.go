// Adapted from CT0 Formulas.calcShldUse and LocationUtil. See NOTICE.
package interlude

import "math"

// CT0 compares the two angles directly, even across the 360/0 seam.
func shieldSector(direction float64, heading, degrees int32) bool {
	return degrees >= 360 || math.Abs(direction-float64(heading)/182.044444444) <= float64(degrees/2)
}

type shieldResult struct {
	defence          int32
	success, perfect bool
}

// Ordinary monster melee against an equipped, unmodified shield.
// Player.ini 0.1.27 uses additive defence and AltPerfectShieldBlockRate 10.
func (b bag) blockMelee(target point, heading int32, attacker point, dex float64, roll func(int32) int32) shieldResult {
	for i := range b {
		item := &b[i]
		if item.EquippedSlot != 8 {
			continue
		}
		d := &item.def
		if d.kind != 1 || d.sigil {
			return shieldResult{}
		}
		rate := float64(d.stats["rShld"]) * dex
		if rate <= 1e-6 || !shieldSector(combatDirection(target, attacker), heading, 120) {
			return shieldResult{}
		}
		if roll(100) > 90 {
			return shieldResult{perfect: true}
		}
		if rate > float64(roll(100)) {
			return shieldResult{success: true, defence: d.stats["sDef"]}
		}
		return shieldResult{}
	}
	return shieldResult{}
}
