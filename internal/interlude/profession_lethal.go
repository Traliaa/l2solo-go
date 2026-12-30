package interlude

import (
	"fmt"
	"math"
	"time"
)

func lethalDagger(id int32) bool { return id == 344 || id == 263 || id == 30 }
func lethalSkill(id int32) bool  { return id == 343 || lethalDagger(id) }

func (d skillDefinition) bindLethal(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected lethal strike %d", d.ID)
	weapon, hit, full, follow, over := "BOW", "PhysicalDamage", "6", "", "true"
	trait, half := "DEATH", "2"
	if lethalDagger(d.ID) {
		weapon, hit, full, follow, over = "DAGGER", "FatalBlow", "8", "true", ""
		if d.ID == 30 {
			hit, full, half, trait = "Backstab", "4", "1", ""
			if d.Blow != "30" || d.BaseCritRate != "20" || d.DirectHP != "true" || d.RawCool != "720" {
				return bad
			}
			w.blow = 30
			p[&w.cool] = d.RawCool
		} else {
			if d.Blow != "20" || d.DirectHP != "" {
				return bad
			}
			w.blow = 20
		}
		if d.ID == 263 {
			full, half, trait = "5", "", ""
			if d.BaseCritRate != "" || d.RawCool != "720" {
				return bad
			}
			p[&w.cool] = d.RawCool
		}
	}
	if d.Mode != "A1" || d.TargetKind != "ONE" || d.MagicKind != "" || d.Trait != trait || d.Conditions.Using.Kind != weapon || d.IgnoreShield != "" || d.NextAttack != follow || d.OverHit != over || d.Reagent != "" || len(d.Effects) != 2 || d.Effects[0].Name != hit || d.Effects[1].Name != "Lethal" || d.Effects[1].Full != full || d.Effects[1].Half != half {
		return bad
	}
	w.weapons = []string{weapon}
	w.trait, w.overHit, w.follow = d.Trait, over != "", follow != ""
	p[&w.fullLethal] = d.Effects[1].Full
	if d.ID != 263 {
		p[&w.halfLethal], p[&w.physicalCrit] = d.Effects[1].Half, d.BaseCritRate
	}
	p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
	return nil
}

type lethalResult byte

const (
	noLethal lethalResult = iota
	halfLethal
	fullLethal
)

// Lethal is a second instant effect. It gets one draw even if FatalBlow missed.
func (w *attackSkill) lethalRoll(level int32, factor float64, draw int) lethalResult {
	if level > w.magicLevel+6 || factor <= 0 {
		return noLethal
	}
	pct := float64(draw) / 10000
	if pct < min(100, float64(w.fullLethal)*factor) {
		return fullLethal
	}
	if pct < min(100, float64(w.fullLethal+w.halfLethal)*factor) {
		return halfLethal
	}
	return noLethal
}
func (n *npc) lethalAllowed() bool {
	if n.castleGuard || n.castleTower || n.data.Type != "Monster" && n.data.Type != "FeedableBeast" || n.raid != nil && n.raid.boss == n {
		return false
	}
	// NonLethalableNpcs.onSpawn in CT0.
	switch n.data.ID {
	case 35062, 35410, 35375, 35629, 35630, 35631:
		return false
	}
	return true
}

func (w *attackSkill) blowDamage(t template, def, pos, shot, mult, attribute float64, roll func(int) int) int32 {
	if w.id == 30 {
		if def <= 0 || !w.backstabSuccess(t, pos, roll) {
			return 0
		}
		return w.backstabDamage(t, def, pos, shot, mult, attribute, roll)
	}
	if def <= 0 || float64(roll(100)) >= blowRate(w, t.mods.dexAt(t.dex), pos) {
		return 0
	}
	attack := t.attack
	if shot > 1 {
		attack *= 1.458
	}
	dmg := 77*(attack+float64(w.power))/def*pos*t.blowPosition(pos)*max(1, t.traits.criticalDamage)*mult + t.critAdd*6.1*77/def
	dmg *= attribute * rollFactor(t.spread, func(k int32) int32 { return int32(roll(int(k))) })
	dmg = math.Max(1, dmg)
	if w.physicalCritical(t, roll(1000)) {
		dmg *= 2
	}
	return int32(dmg)
}

// Resolve both HP changes under the same monster lock. Only direct damage
// contributes to the normal kill, overhit and experience accounting.
func (s *play) landLethal(n *npc, w *attackSkill, now time.Time, damage int32, attr float64, roll func(int) int) error {
	effect := noLethal
	if n.lethalAllowed() && n.data.Level <= w.magicLevel+6 {
		effect = w.lethalRoll(n.data.Level, attr, roll(1000000))
	}
	if effect == noLethal {
		return s.landSkill(n, now, damage, w.overHit)
	}
	return s.landResolved(n, now, damage, w.overHit, nil, 0, dragonHit{}, nil, effect)
}
func (r lethalResult) npcHP(hp int32) int32 {
	if r == fullLethal {
		return 1
	}
	if r == halfLethal {
		return max(1, hp/2)
	}
	return hp
}
func (r lethalResult) notice(recipient bool) packet {
	if r == halfLethal {
		return packet{0x64}.ints(1983, 1, 0).text("Half-Kill!")
	}
	if recipient {
		return packet{0x64}.ints(1667, 0)
	}
	return packet{0x64}.ints(1668, 0)
}

// CT0 Backstab excludes only FRONT. SIDE and BACK use calcBlowSuccess.
func (w *attackSkill) backstabSuccess(t template, pos float64, roll func(int) int) bool {
	return pos != 1 && float64(roll(100)) < blowRate(w, t.mods.dexAt(t.dex), pos)
}

// Unlike FatalBlow, a soulshot boosts the sum of skill power and P.Atk.
// The flat critical bonus is outside both the shot and position multipliers.
func (w *attackSkill) backstabDamage(t template, def, pos, shot, mult, attr float64, roll func(int) int) int32 {
	base := 77 * (float64(w.power) + t.attack) / def
	if shot > 1 {
		base *= 1.458
	}
	dmg := base*max(1, t.traits.criticalDamage)*t.blowPosition(pos)*pos*mult + t.critAdd*6.1*77/def
	dmg *= attr
	dmg *= rollFactor(t.spread, func(k int32) int32 { return int32(roll(int(k))) })
	dmg = math.Max(1, dmg)
	if w.physicalCritical(t, roll(1000)) {
		dmg *= 2
	}
	return int32(dmg)
}
