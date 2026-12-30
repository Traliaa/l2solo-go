// CT0 PhysicalDamage, FatalBlow and Formulas. Weapon and attribute traits,
// no soulshots and zero base critical rate for 4579 and 4606.
package interlude

import (
	"math"
	"time"
)

func (w *attackSkill) directPhysical() bool {
	k := monsterDotSpecs[w.id].instant
	return k == "FatalBlow" || k == "PhysicalDamage"
}
func (s *play) monsterSkillHit(n *npc, t template, now time.Time, roll func(int32) int32, c *monsterCounter) []packet {
	w := n.magic.spell
	if t.traits.reactions.evades(w.curse != nil, roll) {
		return []packet{reactionMessage(2000, n.data.Name)}
	}
	from, to := n.location(), position(s.selected)
	_, pos := s.game.bonus.condition(from, &npc{point: to, heading: s.selected.Heading}, false)
	stats := n.data.Stats
	mods := s.game.mods
	if w.blow > 0 && float64(roll(100)) >= blowRate(w, mods.dexAt(stats.Dex), pos) {
		return nil
	}
	kind := s.game.npcWeaponKind(n)
	powers := n.data.attackPowers()
	shield := s.bag().blockMelee(to, s.selected.Heading, from, t, roll)
	var out []packet
	damage := 1.0
	if shield.perfect {
		out = append(out, packet{0x64}.ints(1281, 0))
	} else {
		if shield.success {
			out = append(out, packet{0x64}.ints(111, 0))
		}
		damage = s.monsterPhysicalImpact(n, w, now, t.defence+float64(shield.defence), pos, roll) * t.traits.elementFactor(powers, w) * t.weaponFactor(kind)
	}
	if damage <= 0 {
		return out
	}
	out = append(out, s.damageFrom(n, damage, now, roll)...)
	// FatalBlow requests two reductions even without a separate critical roll.
	bonus := t.counterBonus(kind, powers, w)
	c.strike = t.traits.reactions.respond(w.reach, w.blow > 0, t.attack, c.defence, bonus, roll)
	if c.strike.hits > 0 {
		out = append(out, reactionMessage(1998, n.data.Name))
	}
	if w.blow > 0 && s.health > 0 && s.interruptMonsterBlow(now, damage, t, roll) {
		out = append(out, packet{0x49}.ints(s.selected.ObjectID), packet{0x64}.ints(27, 0))
	}
	return out
}

// Player.ini AltGameCancelByHit=cast. Only pending player magic can be
// interrupted. Creature sets the cutoff two 100ms game ticks before the end.
func (s *play) interruptMonsterBlow(now time.Time, damage float64, t template, roll func(int32) int32) bool {
	if len(s.pending) != 1 || !now.Add(200*time.Millisecond).Before(s.ready) {
		return false
	}
	h := s.pending[0]
	if h.heal == nil && (h.spell == nil || h.spell.physical() || h.spell.id == 42 || h.spell.id == 254) {
		return false
	}
	rate := 15 + math.Sqrt(13*damage) - (factor(&s.game.mods.men, t.men)*100 - 100)
	if h := s.boosts[5201]; now.Before(h.until) {
		rate -= h.amount
	}
	if float64(roll(100)) >= max(1, min(99, rate)) {
		return false
	}
	s.pending = nil
	s.ready = time.Time{}
	return true
}

func (s *play) monsterPhysicalImpact(n *npc, w *attackSkill, now time.Time, def, pos float64, roll func(int32) int32) float64 {
	stats := n.data.Stats
	mods := s.game.mods
	var damage float64
	attack := math.Trunc(stats.Attack.Power) * factor(&mods.str, stats.Str) * float64(n.data.Level+89) / 100
	attack = n.attackPower(attack, now)
	def = math.Max(1, def)
	spread := 1.0
	if !n.data.armed {
		width := 5 + int32(math.Sqrt(float64(n.data.Level)))
		spread = rollFactor(width, roll)
		if w.blow == 0 {
			spread *= rollFactor(width, roll)
		}
	}
	if w.blow > 0 {
		// FatalBlow keeps double precision until HP reduction.
		damage = math.Max(1, 77*(attack+float64(w.power))/def*pos*spread)
	} else {
		damage = float64(physicalSkillDamage(attack, float64(w.power), pos, def, spread, false))
	}
	return damage
}

func (g *Game) npcWeaponKind(n *npc) string {
	if k := g.npcWeapons[n.data.Equipment.RightHand]; k != "" {
		return k
	}
	return n.data.Stats.Attack.Kind
}
