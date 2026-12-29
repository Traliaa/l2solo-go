package interlude

import (
	"math"
	"time"
)

// CT0 Formulas.calcPhysicalSkillEvasion and calcDamageReflected.
// Only called by physical damage handlers, never by ordinary hits.
type skillReactions struct{ dodge, counter int32 }

func reactionSkill(id int32) bool { return id == 439 || id == 446 || id == 447 }

func (r skillReactions) evades(debuff bool, roll func(int32) int32) bool {
	return !debuff && r.dodge > 0 && roll(100) < r.dodge
}

type counterStrike struct{ damage, hits int32 }

func (r skillReactions) respond(reach int32, critical bool, attack, defence, bonus float64, roll func(int32) int32) counterStrike {
	if reach > 40 || r.counter <= 0 || !finitePositive(attack) || !finitePositive(defence) || !finitePositive(bonus) || roll(100) >= r.counter {
		return counterStrike{}
	}
	hits := int32(1)
	if critical {
		hits = 2
	}
	return counterStrike{int32(min(math.MaxInt32, attack*10*70/defence*bonus)), hits}
}
func reactionMessage(id int32, name string) packet { return packet{0x64}.ints(id, 1, 0).text(name) }

// Capture the spawn identity under n.mu. Reuse the normal damage path only
// after releasing it. Respawn clears the old monsterMagic pointer.
type monsterCounter struct {
	source  *npc
	life    *monsterMagic
	defence float64
	strike  counterStrike
}

func (n *npc) counterSource(now time.Time) monsterCounter {
	def := math.Trunc(n.data.Stats.Defence.Physical) * float64(n.data.Level+89) / 100 * n.stunDefenceLocked(now)
	if v, ok := n.curses["PD_UP"]; ok && now.Before(v.until) {
		def *= v.value
	}
	if v, ok := n.curses["DEBUFF_NIGHTSHADE"]; n.castleGuard && ok && now.Before(v.until) {
		def *= v.value
	}
	return monsterCounter{source: n, life: n.magic, defence: def}
}
func (s *play) landCounter(c monsterCounter, now time.Time) error {
	if c.source == nil || c.life == nil || c.strike.damage <= 0 {
		return nil
	}
	for range c.strike.hits {
		if err := s.landCombined(c.source, now, c.strike.damage, false, nil, 0, dragonHit{}, c.life); err != nil {
			return err
		}
	}
	return nil
}

// Never block a session on its opponent. Retry before reading another hit.
// Pin the original seat so a rematch cannot receive a delayed response.
type deferredReaction struct {
	to  *matchSeat
	hit matchHit
}

func (seat *matchSeat) flushReaction() bool {
	r := seat.deferred
	if r == nil {
		return true
	}
	if seat.opponent.match.Load() == r.to {
		select {
		case r.to.hits <- r.hit:
		default:
			return false
		}
	}
	seat.deferred = nil
	return true
}

// Resolve the reaction on the recipient's session at impact. A response
// uses the source seat of this bout and carries no skill of its own.
type physicalAttempt struct {
	skill    *attackSkill
	seat     *matchSeat
	defence  float64
	fire     int32
	critical bool
}

func (s *play) physicalAttempt(t template, w *attackSkill, flags byte) *physicalAttempt {
	if w == nil || !w.physical() || w.power <= 0 {
		return nil
	}
	return &physicalAttempt{skill: w, seat: s.seat, defence: t.defence, fire: t.traits.fire, critical: flags&0x20 != 0 || w.id == 16}
}

func (s *play) reactToMatch(h *matchHit, roll func(int32) int32) error {
	p := h.attempt
	if p == nil || p.seat == nil || s.seat.opponent.match.Load() != p.seat {
		return nil
	}
	t, _, _ := s.attributes()
	r := t.traits.reactions
	w := p.skill
	// Punch of Doom carries isDebuff even though it has no continuous effect.
	dodge := r.evades(stunStrike(w.id) || w.id == 81, roll)
	var counter counterStrike
	if dodge {
		h.damage = 0
	} else if h.damage > 0 {
		bonus := t.professionResistance(w.trait)
		if p.fire > 0 || w.id == 280 {
			bonus *= attributeFactor(float64(p.fire + w.elementPower - t.traits.fireRes))
		}
		counter = r.respond(w.reach, p.critical, t.attack, p.defence, bonus, roll)
	}
	if !dodge && counter.hits == 0 {
		return nil
	}
	self, other := int32(1998), int32(1997)
	if dodge {
		self, other = 2000, 1999
	}
	reply := matchHit{animation: reactionMessage(other, s.selected.Name), damage: counter.damage, twice: counter.hits == 2}
	select {
	case p.seat.hits <- reply:
	default:
		s.seat.deferred = &deferredReaction{p.seat, reply}
	}
	return s.send(reactionMessage(self, s.seat.opponent.name))
}
