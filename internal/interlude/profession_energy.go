package interlude

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// Player.increaseCharges and decreaseCharges restart the same ten-minute timer.
// The charge state belongs to this play session, not the character's saved buffs.
type chargeState struct {
	level int32
	until time.Time
}

func (c chargeState) current(now time.Time) int32 {
	if !now.Before(c.until) {
		return 0
	}
	return c.level
}
func (c *chargeState) set(level int32, now time.Time) {
	*c = chargeState{}
	if level > 0 {
		c.level = level
		c.until = now.Add(10 * time.Minute)
	}
}
func (c *chargeState) expire(now time.Time) bool {
	if c.level == 0 || now.Before(c.until) {
		return false
	}
	*c = chargeState{}
	return true
}

func energySkill(id int32) bool {
	switch id {
	case 5, 6, 7, 8, 9, 17, 35, 50, 54, 261, 284:
		return true
	}
	return false
}

func (d skillDefinition) bindEnergy(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected energy skill %d", d.ID)
	if d.Mode != "A1" || d.MagicKind != "" || len(d.Effects) != 1 {
		return bad
	}
	e := d.Effects[0]
	w.element = -1
	kind := "DUAL,SWORD,BLUNT"
	switch d.ID {
	case 5, 261:
		kind = "DUAL"
	case 17, 35, 50, 54, 284:
		kind = "DUALFIST"
	}
	w.weapons = strings.Split(kind, ",")
	if d.ID == 8 || d.ID == 50 {
		if d.TargetKind != "SELF" || e.Name != "FocusEnergy" || d.Conditions.Using.Kind != kind || d.Conditions.Not.Player.Charges != "#maxCharges" || e.Charge != "#maxCharges" || d.ChargeConsume != "" || d.Reagent != "" {
			return bad
		}
		delete(p, &w.reach)
		delete(p, &w.power)
		p[&w.hpCost], p[&w.energyMax] = d.HPConsume, e.Charge
		return nil
	}
	if e.Name != "EnergyDamage" || e.EnergyCrit != "15" || e.Power != "#power" {
		return bad
	}
	p[&w.power], p[&w.physicalCrit], p[&w.escape], p[&w.hate] = e.Power, e.EnergyCrit, d.RawEffectRange, d.EffectPoints
	if d.RawCool != "" {
		p[&w.cool] = d.RawCool
	}
	w.follow = d.NextAttack == "true"
	w.overHit = d.OverHit == "true"
	if d.ID == 54 {
		if d.Conditions.Using.Kind != kind || d.ChargeConsume != "1" {
			return bad
		}
		p[&w.energyMin] = d.ChargeConsume
	} else {
		if d.Conditions.And.Using.Kind != kind {
			return bad
		}
		p[&w.energyMin] = d.Conditions.And.Player.Charges
	}
	switch d.ID {
	case 7, 9, 17, 35:
		target := "AREA"
		if d.ID == 9 || d.ID == 17 {
			target = "FRONT_AREA"
		}
		if d.TargetKind != target || d.AffectLimit != "5-12" || d.ChargeConsume != "" || d.Reagent != "5589" {
			return bad
		}
		w.minTargets, w.extraTargets = 5, 12
		p[&w.area], p[&w.consumeID], p[&w.consumeCount] = d.AreaRange, d.Reagent, d.ReagentCount
	default:
		if d.TargetKind != "ONE" || d.Reagent != "" || d.ChargeConsume == "" || d.ID != 54 && d.Conditions.And.Player.Charges != d.ChargeConsume {
			return bad
		}
		p[&w.energySpend] = d.ChargeConsume
	}
	return nil
}

// Creature.doCast consumes the stones before announcing the cast. Unlike
// charges they are already spent if the target escapes before launch.
func (s *play) spendEnergyStones(w *attackSkill) error {
	if !s.ownsCharacter() || s.stall != nil || s.managing || s.fishingSession != nil {
		return errRefused
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		return s.spend(ctx, q, s.findItem(w.consumeID), w.consumeCount)
	}); err != nil {
		return err
	}
	return s.send(s.bag().list(0))
}

func (s *play) focusImpact(h impact, now time.Time) error {
	w := h.spell
	id := s.selected.ObjectID
	if h.launch {
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, id))
	}
	level := s.energy.current(now)
	if s.health <= float64(w.hpCost) || level >= w.energyMax {
		return s.send(packet{0x49}.ints(id))
	}
	s.health -= float64(w.hpCost)
	s.mp -= w.cost
	return s.send(s.vitals(), s.gainCharge(w.energyMax, now), s.penaltyStatus())
}
func (s *play) gainCharge(limit int32, now time.Time) packet {
	level := s.energy.current(now)
	if level >= limit {
		return packet{0x64}.ints(324, 0)
	}
	s.energy.set(level+1, now)
	msg := packet{0x64}.ints(323, 1, 1, s.energy.level)
	if s.energy.level == limit {
		msg = packet{0x64}.ints(324, 0)
	}
	return msg
}

// CT0 EnergyDamage uses the count before payment and doubles the entire
// attack with a Soulshot. Critical Power adds flat damage after doubling.
func energyDamage(t template, w *attackSkill, def float64, charges int32, shot bool, draw float64) (int32, bool) {
	return scaledEnergy(t, w, def, charges, shot, draw, 1)
}
func scaledEnergy(t template, w *attackSkill, def float64, charges int32, shot bool, draw, mult float64) (int32, bool) {
	if def <= 0 {
		return 0, false
	}
	damage := t.attack + float64(w.power)
	if shot {
		damage *= 2
	}
	damage *= 1 + float64(charges-1)*.2
	damage *= 77
	damage /= def
	damage *= mult
	str := 1.
	if t.mods != nil {
		str = factor(&t.mods.str, t.str)
	}
	crit := str*float64(w.physicalCrit) > draw*100
	if crit {
		damage = damage*2 + t.critAdd
	}
	return int32(damage), crit
}
func (s *play) energyStrike(n *npc, t template, w *attackSkill, now time.Time, charges int32, shot bool, roll func(int) int) error {
	def := n.activeFactor("PD_UP", now) * n.shadeDefence(now) * math.Trunc(n.data.Stats.Defence.Physical) * float64(n.data.Level+89) / 100
	const scale = 1 << 30
	mult := 1.0
	if t.traits.fire > 0 {
		mult = s.spellAttribute(n, w, now)
	}
	damage, crit := scaledEnergy(t, w, def, charges, shot, float64(roll(scale))/scale, mult)
	if damage <= 0 {
		return nil
	}
	if crit {
		if err := s.send(packet{0x64}.ints(44, 0)); err != nil {
			return err
		}
	}
	if err := s.send(packet{0x64}.ints(35, 1, 1, damage)); err != nil {
		return err
	}
	return s.landSkill(n, now, damage, w.overHit)
}
