package interlude

import (
	"math/rand/v2"
	"slices"
	"time"
)

// Frozen at impact under npc.mu. Incoming damage uses only the snapshot.
// A counter may hit the original spawn after rechecking its identity.
type areaImpact struct {
	counter    monsterCounter
	at, until  time.Time
	source     int32
	from       point
	data       *npcData
	spell      *attackSkill
	weakness   attackModifier
	landed     bool
	attackDown appliedCurse
}

func (h areaImpact) attacker() *npc {
	a := &npc{id: h.source, point: h.from, data: h.data, battle: battle{magic: &monsterMagic{spell: h.spell}, weakness: h.weakness, weakUntil: h.until}}
	if h.attackDown.npcCurse != nil {
		a.curses = map[string]appliedCurse{"ALL_ATTACK_DOWN": h.attackDown}
	}
	return a
}

// Formulas.calcCancelSuccess with CT0's 0..25 cap and cancel vulnerability before the level modifier.
func (h areaImpact) cancels(level, vulnerability int32, draw func(int32) int32) bool {
	chance := int32(25 / (1 - float64(vulnerability)/100))
	if level > 0 {
		chance = int32(float64(chance) * (1 + float64(h.spell.magicLevel-level)/100))
	}
	return draw(100) < max(0, min(25, chance))
}
func (s *play) dispelArea(h areaImpact, roll func(int32) int32) {
	if h.spell.id == 4177 {
		clear(s.boosts)
		s.stances = nil
		s.cry = nil
		s.potion.next = time.Time{}
		s.relax = nil
		return
	}
	var buffs []herbEffect
	for _, b := range s.boosts {
		if b.stealable && h.at.Before(b.until) {
			buffs = append(buffs, b)
		}
	}
	slices.SortFunc(buffs, func(a, b herbEffect) int {
		if !a.applied.Equal(b.applied) {
			return b.applied.Compare(a.applied)
		}
		return int(b.id) - int(a.id)
	})
	vulnerability := template{boosts: s.boosts}.spiritStats().cancel
	left := 5
	for _, b := range buffs {
		if h.cancels(b.magicLevel, vulnerability, roll) {
			delete(s.boosts, b.id)
			left--
			if left == 0 {
				break
			}
		}
	}
}
func (s *play) resolvePlayerImpact(h areaImpact, now time.Time) (bool, error) {
	changed := false
	var out []packet
	t, _, _ := s.attributes()
	switch monsterDotSpecs[h.spell.id].instant {
	case "DispelAll", "DispelByCategory":
		s.dispelArea(h, rand.Int32N)
		changed = true
	case "PhysicalDamage":
		out = s.monsterSkillHit(h.attacker(), t, h.at, rand.Int32N, &h.counter)
		if err := s.landCounter(h.counter, now); err != nil {
			return changed, err
		}
	case "MagicalDamage":
		out = s.raidMagicHit(h.attacker(), t, h.at, rand.Int32N)
	}
	if h.landed && s.health > 0 {
		b := h.spell.dotEffect(h.at)
		if now.Before(b.until) && s.applyModifier(now, b) {
			changed = true
			out = append(out, s.controlPackets(b.group)...)
		}
	}
	if len(out) > 0 {
		if err := s.send(out...); err != nil {
			return changed, err
		}
	}
	return changed, nil
}
func (s *play) resolvePetImpact(h areaImpact, now time.Time) error {
	p := &s.career.pet
	st := s.petStats(h.at)
	n := h.attacker()
	var amount int
	switch monsterDotSpecs[h.spell.id].instant {
	case "DispelAll":
		clear(p.ailments)
		clear(p.effects)
		return nil
	case "DispelByCategory":
		if now.Before(p.effects[4711]) && h.cancels(s.pet.template.commands[1004].magicLevel, 0, rand.Int32N) {
			if err := s.petTimer(4711, now, 0, 0); err != nil {
				return err
			}
			delete(p.effects, 4711)
		}
		return nil
	case "PhysicalDamage":
		_, pos := s.game.bonus.condition(h.from, &npc{point: s.pet.pos, heading: p.heading}, false)
		amount = int(s.monsterPhysicalImpact(n, h.spell, h.at, st.defence, pos, rand.Int32N))
	case "MagicalDamage":
		level, _ := p.xp.stats(s.pet.template)
		amount, _ = s.raidSpellDamage(h.data, n.curseFactor("MA_DOWN"), h.spell, level, professionTraits{}, st.mDef, rand.Int32N(1000) < 10, rand.Int32N)
	}
	if err := s.damageDuelPet(n, h.at, int32(amount)); err != nil {
		return err
	}
	if s.petDead() {
		return nil
	}
	if amount > 0 && rand.Int32N(10) == 0 {
		delete(p.ailments, "STUN")
	}
	if h.landed {
		b := h.spell.dotEffect(h.at)
		if now.Before(b.until) && p.ailments[b.group].priority <= b.priority {
			if p.ailments == nil {
				p.ailments = map[string]herbEffect{}
			}
			p.ailments[b.group] = b
			p.cast = nil
			s.career.attack = duelAttack{}
		}
	}
	return nil
}
