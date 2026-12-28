// CT0 0.1.27 Player.useMagic, BuffInfo and MpConsumePerLevel. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type stanceSpec struct {
	cost, angle                      int32
	period                           time.Duration
	drain, armor, rate, scale, extra float64
}

type activeStance struct {
	spec        *stanceSpec
	id, rank    int32
	start, next time.Time
}

// Resolve only unenchanted ranks. No class can gain a skill by loading it.
func (d *skillDefinition) resolveStance() error {
	invalid := func() error { return fmt.Errorf("invalid CT0 stance %d rank %d", d.ID, d.DisplayLevel) }
	levels, err := strconv.ParseInt(d.Ranks, 10, 32)
	if err != nil || d.DisplayLevel < 1 || int64(d.DisplayLevel) > levels || d.Mode != "T" || d.TargetKind != "SELF" || len(d.Effects) != 1 {
		return invalid()
	}
	e := d.Effects[0]
	v := &stanceSpec{rate: 1, scale: 1}
	cost := d.RawInitial
	if d.ID == 288 {
		cost = d.RawCost
	}
	n, err := d.scalar(strings.TrimSpace(cost))
	if err != nil || n != math.Trunc(n) || n > math.MaxInt32 {
		return invalid()
	}
	v.cost = int32(n)
	if d.ID != 318 {
		if e.Name != "MpConsumePerLevel" || e.Ticks != 5 {
			return invalid()
		}
		v.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		v.drain, err = d.scalar(strings.TrimSpace(e.Power))
		if err != nil {
			return err
		}
	}
	switch d.ID {
	case 288:
		if e.Add.Stat != "pDef" || len(e.Mul) != 1 || e.Mul[0].Stat != "rShld" {
			return invalid()
		}
		v.armor, err = d.scalar(strings.TrimSpace(e.Add.Value))
		if err == nil {
			v.rate, err = d.scalar(strings.TrimSpace(e.Mul[0].Raw))
		}
	case 318:
		if e.Name != "Buff" || len(e.Mul) != 1 || e.Mul[0].Stat != "sDef" || e.Set.Stat != "shieldDefAngle" {
			return invalid()
		}
		angle, e1 := strconv.ParseInt(strings.TrimSpace(e.Set.Raw), 10, 32)
		if e1 != nil || angle != 360 {
			return invalid()
		}
		v.angle = int32(angle)
		v.scale, err = d.scalar(strings.TrimSpace(e.Mul[0].Raw))
	case 322:
		if e.Add.Stat != "sDef" {
			return invalid()
		}
		v.extra, err = d.scalar(strings.TrimSpace(e.Add.Value))
	default:
		return invalid()
	}
	if err != nil {
		return err
	}
	d.stance = v
	return nil
}

func (s *play) toggleStance(now time.Time, d skillDefinition) error {
	if s.actor == nil || s.health <= 0 || d.stance == nil {
		return s.send(packet{37})
	}
	for i, a := range s.stances {
		if a.id == d.ID {
			s.stances = slices.Delete(s.stances, i, i+1)
			return s.send(s.effects(now), s.info(), packet{37})
		}
	}
	if len(s.pending) > 0 || now.Before(s.ready) {
		return s.send(packet{37})
	}
	if s.mp < d.stance.cost {
		return s.send(packet{0x64}.ints(24, 0), packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	s.mp -= d.stance.cost
	a := activeStance{spec: d.stance, id: d.ID, rank: d.DisplayLevel, start: now}
	if d.stance.period > 0 {
		a.next = now.Add(d.stance.period)
	}
	s.stances = append(s.stances, a)
	return s.send(packet{0x64}.ints(936, 1, 4, d.ID, d.DisplayLevel), s.effects(now), s.info())
}

// Process missed ticks in deadline order. Equal deadlines retain cast order.
// Insufficient MP removes only the stance whose tick failed.
func (s *play) tickStances(now time.Time, level int32) int {
	removed := 0
	for {
		i := -1
		for j, a := range s.stances {
			if !a.next.IsZero() && !a.next.After(now) && (i < 0 || a.next.Before(s.stances[i].next)) {
				i = j
			}
		}
		if i < 0 {
			return removed
		}
		a := &s.stances[i]
		period := a.spec.period
		charge := a.spec.drain * float64(float32(period.Milliseconds())/1000) * (float64(level-1) / 7.5)
		mp := float64(s.mp) + s.mpPart
		if charge > mp {
			s.stances = slices.Delete(s.stances, i, i+1)
			removed++
			continue
		}
		s.setMana(mp - charge)
		a.next = a.next.Add(period)
	}
}
