package interlude

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// These self casts keep their spell identity through both support phases.
func trackedFighterSelf(id int32) bool {
	return id == 34 || id == 94 || id == 121 || id == 139 || id == 176 || id == 287
}

func fighterSelf(id int32) bool {
	return id == 34 || id == 121 || id == 112 || id == 445 || chargeDefence(id) || id == 440 || fighterSpirit(id) || detectWeakness(id) || id == 78 || id == 297 || id == 451 || id == 461
}

func (d skillDefinition) bindFighterSelf(w *attackSkill, p map[*int32]string) error {
	if d.ID == 121 {
		return d.bindBattleRoar(w, p)
	}
	if chargeDefence(d.ID) {
		return d.bindChargeDefence(w, p)
	}
	if fighterSpirit(d.ID) {
		return d.bindSpirit(w, p)
	}
	bad := fmt.Errorf("unexpected fighter self skill %d/%d", d.ID, w.rank)
	limit := int32(2)
	if d.ID == 34 {
		limit = 3
	}
	if d.ID == 112 {
		limit = 4
	}
	if w.rank < 1 || w.rank > limit || d.TargetKind != "SELF" || d.MagicKind != "" || len(d.Effects) != 1 || d.Reagent != "" {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	d.DisplayLevel = w.rank
	e := d.Effects[0]
	if d.ID == 34 {
		if d.Mode != "A1" || d.Ranks != "3" || d.RawInitial != "" || d.Conditions.Using.Kind != "" || len(d.SelfEffects) > 0 || e.Name != "DispelBySlot" || e.Dispel != "#dispelAbnormals" {
			return bad
		}
		for _, tbl := range d.Tables {
			if tbl.Name == e.Dispel && strings.Join(strings.Fields(tbl.Values), " ") == "BLEEDING,3 BLEEDING,7 BLEEDING,9" {
				w.bleedLimit = [...]int32{3, 7, 9}[w.rank-1]
				return nil
			}
		}
		return bad
	}
	if d.ID == 440 {
		if w.rank != 1 || d.Ranks != "1" || d.Mode != "A1" || e.Name != "CpHeal" || e.Power != "1000" {
			return bad
		}
		p[&w.cpHeal] = e.Power
		return nil
	}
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
	want := w.rank
	if d.ID == 359 || d.ID == 360 {
		want = 2
	}
	if err != nil || priority != float64(want) || d.Mode != "A2" {
		return bad
	}
	m := &attackModifier{duration: time.Minute, priority: w.rank, group: d.Group}
	w.modifier = m
	switch d.ID {
	case 112:
		if d.Ranks != "4" || d.Group != "PD_UP_BOW" || d.Lifetime != "1200" || e.Name != "DefenceTrait" || e.ResistBow != "#trait_bow" {
			return bad
		}
		pct, err := d.scalar(e.ResistBow)
		if err != nil || pct != float64(8+8*w.rank) {
			return bad
		}
		m.factor = float64((float32(pct) + 100) / 100)
		m.duration = 20 * time.Minute
	case 75, 80, 87, 88, 104, 359, 360:
		m.priority = want
		for _, i := range weaknessTraits[d.ID] {
			if e.values()[i] != "30" {
				return bad
			}
		}
		if w.rank != 1 || d.Group != "DETECT_WEAKNESS" || d.Lifetime != "600" {
			return bad
		}
		m.duration = 10 * time.Minute
		m.factor = float64(float32(1.3))
	case 445:
		if d.Group != "MIRAGE" || d.Lifetime != "60" || e.Name != "TriggerSkillByDamageReceived" || e.Chance != "80" || e.TriggerID != "5144" || e.TriggerLevel != "1" || e.TriggerTarget != "ONE" || e.AttackerType != "Playable" || e.MinAttacker != "1" || e.MaxAttacker != "100" || e.MinDamage != "1" {
			return bad
		}
		m.factor = 1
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

func fighterSelfMillis(w *attackSkill, t template) int32 {
	return max(500, int32(float64(w.hit)*300/float64(t.pSpeed)))
}

func (s *play) castFighterSelf(now time.Time, t template, w *attackSkill) error {
	if w.id == 442 && t.pass.weapon != "DUAL" || w.id == 443 && t.pass.weapon != "DUALFIST" {
		return s.send(packet{37})
	}
	if daggerFocus(w.id) && !focusWeapon(w.id, t.pass.weapon) || shieldMirror(w.id) && !t.pass.shield {
		return s.send(packet{37})
	}
	if bowSpirit(w.id) && t.pass.weapon != "BOW" || pinchSkill(w.id) && (t.hp <= 0 || s.health*100 > 30*t.hp) || spiritTotem(w.id) && t.pass.weapon != "DUALFIST" {
		return s.send(packet{37})
	}
	if w.hpCost > 0 && s.health <= float64(w.hpCost) {
		return s.send(packet{0x64}.ints(23, 0), packet{37})
	}
	if s.actor == nil || s.health <= 0 || s.mp < w.cost+w.initial || len(s.pending) > 0 || now.Before(s.ready) || now.Before(s.skillReuse[w.id]) || t.pSpeed <= 0 || s.energy.current(now) < w.energySpend || w.id == 451 && t.pass.weapon != "DUAL" {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if trackedFighterSelf(w.id) && (len(s.move.path)+len(s.move.remaining)+len(s.move.clickTail) > 0) {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	c := s.selected
	id := c.ObjectID
	ms := fighterSelfMillis(w, t)
	reuse := int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
	seat := s.seat
	chance := t.masteryChance()
	mastered := reuse > 10 && chance > 0 && float64(rand.IntN(100)) < chance
	if mastered {
		reuse = 100
	}
	s.mp -= w.initial
	s.startReuse(w.id, w.rank, now, reuse)
	s.ready = now.Add(time.Duration(ms) * time.Millisecond)
	// Keep these self casts visible to ordinary movement and cast cancellation
	// through both phases, even if the player changes selection.
	var self *attackSkill
	if trackedFighterSelf(w.id) {
		self = w
	}
	s.pending = []impact{{spell: self, at: s.ready.Add(-400 * time.Millisecond), support: func(time.Time) error {
		s.pending = append(s.pending, impact{spell: self, at: s.ready, support: func(at time.Time) error {
			if s.health <= 0 || s.mp < w.cost || chargeDefence(w.id) && s.energy.current(at) < w.energySpend {
				return s.send(packet{0x49}.ints(id))
			}
			// Creature.onMagicHitTimer consumes MP before the final HP check.
			s.mp -= w.cost
			if s.health <= float64(w.hpCost) {
				return s.send(packet{0x64}.ints(23, 0), packet{0x49}.ints(id))
			}
			s.health -= float64(w.hpCost)
			if n := s.energy.current(at); w.energySpend > 0 && n >= w.energySpend {
				s.energy.set(n-w.energySpend, at)
			}
			if w.cpHeal > 0 {
				var restored int32
				if seat == s.seat {
					restored = s.restoreMatchCP(w.cpHeal)
				}
				return s.send(packet{0x64}.ints(1405, 1, 1, restored), s.mana(), s.info())
			}
			if w.id == 34 {
				s.cureSlot("BLEEDING", w.bleedLimit)
				return s.send(s.mana(), s.effects(at))
			}
			if w.id == 461 {
				for key, h := range s.boosts {
					if h.priority <= 3 && (h.group == "ROOT_PHYSICALLY" || h.group == "ROOT_MAGICALLY" || w.rank == 2 && h.group == "SPEED_DOWN") {
						delete(s.boosts, key)
					}
				}
			} else {
				if w.id == 121 {
					s.battleRoarHeal(w)
				}
				buff := w.buff(at)
				// Abnormal duration has its own roll, independent of reuse.
				if chance > 0 && float64(rand.IntN(100)) < chance {
					buff.until = buff.until.Add(w.modifier.duration)
				}
				if s.applyModifier(at, buff) && w.id == 441 {
					if err := s.send(s.stopMoving()); err != nil {
						return err
					}
				}
			}
			status := s.mana()
			if w.hpCost > 0 || w.id == 121 {
				status = s.vitals()
			}
			return s.send(status, s.penaltyStatus(), s.effects(at), s.info())
		}})
		if self != nil {
			return nil
		}
		return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, id))
	}}}
	anim := packet{0x48}.ints(id, id, w.id, w.rank, ms, reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ)
	msgs := []packet{anim}
	if mastered {
		msgs = []packet{packet{0x64}.ints(2015, 0), anim}
	}
	if self != nil {
		msgs = append(msgs, packet{0x76}.ints(id, w.id, w.rank, 1, id))
	}
	return s.send(msgs...)
}
