// CT0 Formulas.calcMagicDam, MagicalDamage and HpDrain. See NOTICE.
package interlude

import (
	"math"
	"time"
)

// Ordinary players without reflection, CP absorption or elemental modifiers.
// The CT0 NPC failure branch reports resistance and skips critical damage,
// but only the player-attacker branch halves or replaces the actual hit.
func (s *play) raidMagicHit(n *npc, t template, now time.Time, roll func(int32) int32) []packet {
	return s.npcMagicHit(n, n.magic.spell, t, now, roll)
}
func (s *play) npcMagicHit(n *npc, w *attackSkill, t template, now time.Time, roll func(int32) int32) []packet {
	d := n.data
	crit := roll(1000) < 10
	shield := s.bag().blockMelee(position(s.selected), s.selected.Heading, n.location(), t, roll)
	var out []packet
	damage := 1
	if shield.perfect {
		out = append(out, packet{0x64}.ints(1281, 0))
	} else {
		if shield.success {
			out = append(out, packet{0x64}.ints(111, 0))
		}
		var msgs []packet
		damage, msgs = s.raidSpellDamage(d, w, t.level, float64(t.mDef)+float64(shield.defence), crit, roll)
		out = append(out, msgs...)
	}
	if damage <= 0 {
		return out
	}
	if w.drain > 0 {
		total := min(float64(n.maxHP), float64(n.hp)+n.fraction+w.drain*float64(min(damage, int(s.health))))
		n.hp = int32(total)
		n.fraction = total - float64(n.hp)
	}
	if s.interruptMonsterBlow(now, float64(damage), t, roll) {
		out = append(out, packet{0x49}.ints(s.selected.ObjectID), packet{0x64}.ints(27, 0))
	}
	out = append(out, packet{0x64}.ints(36, 2, 0).text(d.Name).ints(1, int32(damage)))
	return append(out, s.damageFrom(n, float64(damage), now, roll)...)
}

func (s *play) raidSpellDamage(d *npcData, w *attackSkill, level int32, def float64, crit bool, roll func(int32) int32) (int, []packet) {
	var out []packet
	magic := math.Trunc(d.Stats.Attack.Magic) * math.Pow(factor(&s.game.mods.intel, d.Stats.Int)*float64(d.Level+89)/100, 2)
	raw := 91 * math.Sqrt(magic) / max(1, def) * float64(w.power)
	rate := 100 - math.Round(float64(float32(math.Pow(1.3, float64(level-w.magicLevel)))))
	if float64(roll(100)) >= rate {
		msg := int32(159)
		if w.drain > 0 {
			msg = 157
		}
		out = append(out, packet{0x64}.ints(msg, 1, 0).text(d.Name))
	} else if crit {
		raw *= 3
	}
	if !d.armed {
		raw *= rollFactor(5+int32(math.Sqrt(float64(d.Level))), roll)
	}
	if w.elementPower > 0 {
		raw *= min(1.25, 1.025+math.Sqrt(math.Pow(float64(w.elementPower), 3)/2)*0.0001)
	}

	return int(raw), out
}
