package interlude

import (
	"fmt"
	"strings"
	"time"
)

func fighterSelf(id int32) bool { return id == 78 || id == 297 || id == 451 || id == 461 }

func (d skillDefinition) bindFighterSelf(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected fighter self skill %d/%d", d.ID, w.rank)
	if w.rank < 1 || w.rank > 2 || d.TargetKind != "SELF" || d.MagicKind != "" || len(d.Effects) != 1 || d.Reagent != "" {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	d.DisplayLevel = w.rank
	e := d.Effects[0]
	if d.ID == 451 || d.ID == 461 {
		if d.ChargeConsume != "#chargeConsume" {
			return bad
		}
		p[&w.energySpend] = d.ChargeConsume
	}
	if d.ID == 461 {
		if d.Mode != "A1" || d.Conditions.Player.Charges != d.ChargeConsume || e.Dispel != "#dispelAbnormals" {
			return bad
		}
		for _, tbl := range d.Tables {
			if tbl.Name == e.Dispel && strings.Join(strings.Fields(tbl.Values), " ") == "ROOT_PHYSICALLY,3;ROOT_MAGICALLY,3 SPEED_DOWN,3;ROOT_PHYSICALLY,3;ROOT_MAGICALLY,3" {
				return nil
			}
		}
		return bad
	}
	priority, err := d.scalar(d.Priority)
	if err != nil || priority != float64(w.rank) || d.Mode != "A2" {
		return bad
	}
	m := &attackModifier{duration: time.Minute, priority: w.rank, group: d.Group}
	w.modifier = m
	switch d.ID {
	case 78:
		if d.Group != "PA_UP_SPECIAL" || d.Lifetime != "60" || len(e.Mul) != 1 || e.Mul[0].Stat != "pAtk" {
			return bad
		}
		m.factor, err = d.scalar(e.Mul[0].Raw)
	case 297:
		if d.Group != "DUELIST_SPIRIT" || d.Lifetime != "60" || len(e.Mul) != 3 || e.Mul[0].Stat != "pAtkSpd" || e.Mul[0].Using.Kind != "DUAL" || e.Mul[1].Stat != "pvpPhysDmg" || e.Mul[2].Stat != "pvpPhysSkillsDmg" || e.Mul[1].Raw != e.Mul[2].Raw {
			return bad
		}
		m.factor, err = d.scalar(e.Mul[0].Value)
		if err == nil {
			m.pvpPhysical, err = d.scalar(e.Mul[1].Raw)
		}
	case 451:
		if d.Group != "SPEED_UP_SPECIAL" || d.Lifetime != "15" || d.Conditions.And.Using.Kind != "DUAL" || d.Conditions.And.Player.Charges != d.ChargeConsume || e.Add.Stat != "runSpd" {
			return bad
		}
		m.duration = 15 * time.Second
		m.factor, err = d.scalar(e.Add.Value)
	}
	return err
}

func (s *play) castFighterSelf(now time.Time, t template, w *attackSkill) error {
	if s.actor == nil || s.health <= 0 || s.mp < w.cost || len(s.pending) > 0 || now.Before(s.ready) || now.Before(s.skillReuse[w.id]) || t.pSpeed <= 0 || s.energy.current(now) < w.energySpend || w.id == 451 && t.pass.weapon != "DUAL" {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	c := s.selected
	id := c.ObjectID
	ms := max(500, int32(float64(w.hit)*300/float64(t.pSpeed)))
	reuse := int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
	s.startReuse(w.id, w.rank, now, reuse)
	s.ready = now.Add(time.Duration(ms) * time.Millisecond)
	s.pending = []impact{{at: s.ready.Add(-400 * time.Millisecond), support: func(time.Time) error {
		s.pending = append(s.pending, impact{at: s.ready, support: func(at time.Time) error {
			if s.health <= 0 || s.mp < w.cost {
				return s.send(packet{0x49}.ints(id))
			}
			s.mp -= w.cost
			if n := s.energy.current(at); w.energySpend > 0 && n >= w.energySpend {
				s.energy.set(n-w.energySpend, at)
			}
			if w.id == 461 {
				for key, h := range s.boosts {
					if h.priority <= 3 && (h.group == "ROOT_PHYSICALLY" || h.group == "ROOT_MAGICALLY" || w.rank == 2 && h.group == "SPEED_DOWN") {
						delete(s.boosts, key)
					}
				}
			} else {
				s.applyModifier(at, w.buff(at))
			}
			return s.send(s.mana(), s.penaltyStatus(), s.effects(at), s.info())
		}})
		return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, id))
	}}}
	return s.send(packet{0x48}.ints(id, id, w.id, w.rank, ms, reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ))
}
