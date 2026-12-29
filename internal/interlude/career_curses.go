package interlude

import "time"

func (v appliedCurse) manaTicks() bool {
	return v.vortex != nil || v.group == "DOT_MP" || v.group == "MULTI_DEBUFF"
}

// Caller holds n.mu. Curse of Abyss and Day of Doom occupy the same slot.
func (n *npc) abyssActive(now time.Time) bool {
	c, ok := n.curses["ULTIMATE_DEBUFF"]
	return ok && c.abyss && now.Before(c.until)
}
func (n *npc) combatEvasion(now time.Time) int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	base := accuracy(n.data.Stats.Dex, n.data.Level, 0)
	if n.abyssActive(now) {
		return base - 6
	}
	return base
}

// The rate affects the final cost only. Initial MP is charged separately.
func (n *npc) spellCost(now time.Time, cost int32, magic bool) int32 {
	if !now.Before(n.curses["MULTI_DEBUFF"].until) {
		return cost
	}
	if magic {
		return int32(float64(cost) * 1.3)
	}
	return int32(float64(cost) * 1.1)
}
func (n *npc) debuffScale(now time.Time) float64 {
	if now.Before(n.curses["MULTI_DEBUFF"].until) {
		return 1.31 / 1.01
	}
	return 1
}

// Creature.breakCast leaves ordinary attacks and physical skills intact.
func (n *npc) spellTurning(w *attackSkill, now time.Time, attr float64, roll func(int) int) {
	if n.raid != nil || float64(roll(100)) >= float64(w.magicLevel+w.activation-n.data.Level+30-n.data.Stats.Int)*attr {
		return
	}
	if m := n.magic; m != nil && m.target != nil && m.spell != nil && monsterDotSpecs[m.spell.id].magic && now.Add(200*time.Millisecond).Before(n.ready) {
		m.target = nil
		m.targets = nil
		n.ready = now
	}
	if n.casting != nil && now.Add(200*time.Millisecond).Before(n.casting.finish) {
		n.cancelGuardCast()
	}
}

func (n *npc) magicDebuffScale(now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.debuffScale(now)
}

// Caller holds n.mu. Abyss affects physical defence only, unlike Armor Crush.
func (n *npc) physicalDebuffs(now time.Time) float64 {
	f := 1.
	if n.abyssActive(now) {
		f = .7
	}
	if c, ok := n.curses["PD_DOWN"]; ok && now.Before(c.until) {
		f *= c.value
	}
	if c, ok := n.curses["PD_UP"]; ok && now.Before(c.until) {
		f *= c.value
	}
	return f
}
