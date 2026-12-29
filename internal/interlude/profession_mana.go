package interlude

import (
	"math"
	"time"
)

// CT0 Formulas.calcManaDam uses maximum, not remaining, MP. Unlike HP
// damage the resisted result halves once and has no weapon spread.
func manaDamage(t template, n *npc, w *attackSkill, shot, capacity float64, armed bool, now time.Time, roll func(int) int) float64 {
	def := n.spellDefence(now) * math.Trunc(n.data.Stats.Defence.Magic) * factor(&t.mods.men, n.data.Stats.Men) * float64(n.data.Level+89) / 100
	if def <= 0 || capacity <= 0 {
		return 0
	}
	rate := t.magicCriticalBase()
	if armed {
		rate *= factor(&t.mods.wit, t.wit)
	}
	crit := rate > float64(roll(1000))
	value := math.Sqrt(t.magic*shot) * float64(w.power) * (capacity / 97) / def
	if roll(100) >= 100-int(math.Round(float64(float32(math.Pow(1.3, float64(n.data.Level-w.magicLevel)))))) {
		value /= 2
	}
	if crit {
		value *= 3
	}
	return value
}
func (s *play) burnMana(n *npc, w *attackSkill, now time.Time, capacity, damage float64, landed bool) error {
	n.mu.Lock()
	if n.hp <= 0 || n.resolving {
		n.mu.Unlock()
		return nil
	}
	n.provoke(s.actor)
	if n.magic == nil {
		n.magic = &monsterMagic{mp: capacity}
	}
	m := n.magic
	m.capacity = capacity
	n.tickCurses(now)
	m.recover(now, capacity, n.data.Stats.HP.MPRegen)
	drained := min(m.mp, damage)
	if damage > 0 {
		delete(n.curses, "SLEEP")
		if drained > 0 && m.regen.IsZero() {
			m.regen = now.Add(regenPeriod)
		}
		m.mp -= drained
	}
	if landed {
		n.setCurse(now, w.curse, position(s.selected), s.game.geo)
	}
	n.mu.Unlock()
	return s.send(packet{0x64}.ints(1867, 1, 1, int32(drained)))
}

// TargetCancel aborts the current action without clearing accumulated hate.
func (n *npc) cancelTarget(w *attackSkill, roll int) {
	n.cancelWithBonus(w, roll, 1)
}
func (n *npc) cancelWithBonus(w *attackSkill, roll int, bonus float64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	base := w.activation
	if w.cancelRate > 0 {
		base = w.cancelRate
	}
	chance := float64(w.magicLevel + base - n.data.Level + 30 - n.data.Stats.Int)
	if w.id == 452 || w.id == 361 {
		for _, r := range n.data.SkillList {
			if r.ID == 4045 {
				chance *= .1
				break
			}
		}
	}
	if n.raid != nil || n.hp <= 0 || n.resolving || float64(roll) >= chance*bonus {
		return
	}
	n.focus = guardFocus{}
	n.interruptAction()
}

// Caller holds n.mu. Interrupt pending hits and casts without clearing hate.
func (n *npc) interruptAction() {
	n.victim = nil
	n.running = false
	n.cancelGuardCast()
	if n.magic != nil {
		n.magic.target = nil
		n.magic.targets = nil
	}
}

// Caller holds n.mu. HEAL_EFFECT does not modify regeneration or drains.
func (n *npc) receivedHeal(now time.Time, amount float64) float64 {
	if c, ok := n.curses["HEAL_EFFECT_DOWN"]; ok && now.Before(c.until) {
		return amount * c.value
	}
	return amount
}
