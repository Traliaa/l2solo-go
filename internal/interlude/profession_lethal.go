package interlude

import (
	"fmt"
	"math"
	"time"
)

func lethalSkill(id int32) bool { return id == 343 || id == 344 }

func (d skillDefinition) bindLethal(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected lethal strike %d", d.ID)
	weapon, hit, full, follow, over := "BOW", "PhysicalDamage", "6", "", "true"
	if d.ID == 344 {
		weapon, hit, full, follow, over = "DAGGER", "FatalBlow", "8", "true", ""
		if d.Blow != "20" {
			return bad
		}
		w.blow = 20
	}
	if d.Mode != "A1" || d.TargetKind != "ONE" || d.MagicKind != "" || d.Trait != "DEATH" || d.Conditions.Using.Kind != weapon || d.IgnoreShield != "" || d.NextAttack != follow || d.OverHit != over || d.Reagent != "" || len(d.Effects) != 2 || d.Effects[0].Name != hit || d.Effects[1].Name != "Lethal" || d.Effects[1].Full != full || d.Effects[1].Half != "2" {
		return bad
	}
	w.weapons = []string{weapon}
	w.trait, w.overHit, w.follow = d.Trait, over != "", follow != ""
	p[&w.fullLethal], p[&w.halfLethal] = d.Effects[1].Full, d.Effects[1].Half
	p[&w.escape], p[&w.hate], p[&w.physicalCrit] = d.RawEffectRange, d.EffectPoints, d.BaseCritRate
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
