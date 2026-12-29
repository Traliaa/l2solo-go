// CT0 0.1.27 Player.useMagic, BuffInfo, MpConsumePerLevel, ManaDamOverTime,
// DamOverTime and DefenceTrait. See NOTICE.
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
	mastery                                           float64
	transfer, reflect                                 int32
	cost, angle                                       int32
	critical, shock, paralysis, sleep, pole, accuracy float64
	pDef, mDef, run, speed                            float64
	magic, cast, mp, reuse                            float64
	health                                            bool
	period                                            time.Duration
	drain, armor, rate, scale, extra                  float64
}

type activeStance struct {
	spec        *stanceSpec
	id, rank    int32
	start, next time.Time
}

func professionToggle(id int32) bool {
	switch id {
	case 334, 1262, 340, 222, 288, 312, 335, 336, 337, 338, 339, 422, 424, 1283:
		return true
	}
	return false
}

// Resolve only unenchanted ranks. No class can gain a skill by loading it.
func (d *skillDefinition) resolveStance() error {
	invalid := func() error { return fmt.Errorf("invalid CT0 stance %d rank %d", d.ID, d.DisplayLevel) }
	effects := 1
	if d.ID == 424 {
		effects = 2
	}
	levels, err := strconv.ParseInt(d.Ranks, 10, 32)
	if err != nil || d.DisplayLevel < 1 || int64(d.DisplayLevel) > levels || d.Mode != "T" || d.TargetKind != "SELF" || len(d.Effects) != effects {
		return invalid()
	}
	e := d.Effects[0]
	v := &stanceSpec{rate: 1, scale: 1}
	cost := d.RawInitial
	if d.ID == 222 || d.ID == 422 || d.ID == 424 || d.ID == 288 || d.ID >= 334 && d.ID <= 340 {
		cost = d.RawCost
	}
	n, err := d.scalar(strings.TrimSpace(cost))
	if err != nil || n != math.Trunc(n) || n > math.MaxInt32 {
		return invalid()
	}
	v.cost = int32(n)
	if d.ID != 318 && d.ID != 335 {
		name := "MpConsumePerLevel"
		ticks := 5
		if d.ID == 222 {
			ticks = 2
		}
		if d.ID == 1283 {
			name = "ManaDamOverTime"
		}
		if d.ID == 222 || d.ID >= 336 && d.ID <= 338 {
			name = "DamOverTime"
			v.health = true
		}
		if e.Name != name || e.Ticks != ticks {
			return invalid()
		}
		v.period = time.Duration(e.Ticks) * 666 * time.Millisecond
		v.drain, err = d.scalar(strings.TrimSpace(e.Power))
		if err != nil {
			return err
		}
	}
	switch d.ID {
	case 334:
		if levels != 1 || v.drain != 1 || len(e.Mul) != 1 || e.Mul[0].Stat != "skillCriticalProbability" || e.Mul[0].Raw != "11" || v.cost != 36 {
			return invalid()
		}
		v.mastery, err = d.scalar(e.Mul[0].Raw)
	case 1262:
		if e.Add.Stat != "transDam" || len(e.Mul) != 0 {
			return invalid()
		}
		transfer, problem := d.scalar(strings.TrimSpace(e.Add.Value))
		if problem != nil || transfer <= 0 || transfer > 100 || transfer != math.Trunc(transfer) {
			return invalid()
		}
		v.transfer = int32(transfer)
	case 340:
		// The three repeated add operations are validated at pack load.
		if len(e.Mul) != 2 || e.Mul[0].Stat != "pAtkSpd" || e.Mul[1].Stat != "runSpd" || e.Sub.Stat != "accCombat" {
			return invalid()
		}
		v.reflect = 30
		v.pDef, v.mDef = 1, 1
		v.speed, err = d.scalar(e.Mul[0].Raw)
		if err == nil {
			v.run, err = d.scalar(e.Mul[1].Raw)
		}
		if err == nil {
			v.accuracy, err = d.scalar(e.Sub.Raw)
		}
	case 222:
		if len(e.Mul) != 1 || e.Mul[0].Stat != "pAtkSpd" {
			return invalid()
		}
		v.speed, err = d.scalar(strings.TrimSpace(e.Mul[0].Raw))
	case 422:
		if e.Add.Stat != "accCombat" || e.Add.Using.Kind != "POLE" {
			return invalid()
		}
		v.pole, err = d.scalar(strings.TrimSpace(e.Add.Nested))
	case 424:
		resistance := d.Effects[1]
		if resistance.Name != "DefenceTrait" {
			return invalid()
		}
		shock, e1 := d.scalar(resistance.ResistShock)
		sleep, e2 := d.scalar(resistance.ResistSleep)
		if e1 != nil || e2 != nil || shock >= 100 || sleep >= 100 {
			return invalid()
		}
		v.shock, v.sleep = float64(float32((shock+100)/100)), float64(float32((sleep+100)/100))
	case 1283:
		if e.Add.Stat != "pDef" {
			return invalid()
		}
		v.armor, err = d.scalar(strings.TrimSpace(e.Add.Value))
	case 312:
		if e.Add.Stat != "critDmgAdd" || len(e.Mul) != 0 {
			return invalid()
		}
		v.critical, err = d.scalar(strings.TrimSpace(e.Add.Value))
	case 335:
		if e.Name != "DefenceTrait" || e.ResistShock != "30" || e.ResistParalyze != "30" || e.Ticks != 0 {
			return invalid()
		}
		v.shock = float64(float32(1.3))
		v.paralysis = v.shock
	case 336, 337, 338, 339:
		expected := map[int32][]string{336: {"mAtkSpd", "magicalMpConsumeRate"}, 337: {"magicalMpConsumeRate", "mAtk"}, 338: {"mAtkSpd", "mReuse", "magicalMpConsumeRate"}, 339: {"pDef", "mDef", "pAtkSpd", "runSpd"}}[d.ID]
		if len(e.Mul) != len(expected) || e.Add.Stat != "" || e.Set.Stat != "" {
			return invalid()
		}
		if d.ID == 339 {
			if e.Sub.Stat != "accCombat" {
				return invalid()
			}
			v.accuracy, err = d.scalar(strings.TrimSpace(e.Sub.Raw))
			if err != nil {
				return err
			}
		} else if e.Sub.Stat != "" {
			return invalid()
		}
		for i, m := range e.Mul {
			if m.Stat != expected[i] || m.Using.Kind != "" {
				return invalid()
			}
			dst := map[string]*float64{"pDef": &v.pDef, "mDef": &v.mDef, "pAtkSpd": &v.speed, "runSpd": &v.run, "mAtk": &v.magic, "mAtkSpd": &v.cast, "mReuse": &v.reuse, "magicalMpConsumeRate": &v.mp}[m.Stat]
			*dst, err = d.scalar(strings.TrimSpace(m.Raw))
			if err != nil {
				return err
			}
		}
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
// Insufficient MP or HP removes only the stance whose tick failed.
func (s *play) tickStances(now time.Time, level int32) (lostMP, lostHP int) {
	for {
		i := -1
		for j, a := range s.stances {
			if !a.next.IsZero() && !a.next.After(now) && (i < 0 || a.next.Before(s.stances[i].next)) {
				i = j
			}
		}
		if i < 0 {
			return lostMP, lostHP
		}
		a := &s.stances[i]
		period := a.spec.period
		charge := a.spec.drain * float64(float32(period.Milliseconds())/1000)
		if a.spec.health {
			if charge >= s.health-1 {
				s.stances = slices.Delete(s.stances, i, i+1)
				lostHP++
			} else {
				s.health -= charge
				a.next = a.next.Add(period)
			}
			continue
		}
		if a.id != 1283 {
			charge *= float64(level-1) / 7.5
		}
		mp := float64(s.mp) + s.mpPart
		if charge > mp {
			s.stances = slices.Delete(s.stances, i, i+1)
			lostMP++
			continue
		}
		s.setMana(mp - charge)
		a.next = a.next.Add(period)
	}
}
