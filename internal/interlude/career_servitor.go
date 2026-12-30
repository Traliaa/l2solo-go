package interlude

import (
	"fmt"
	"math"
	"strings"
	"time"
)

func servitorBuff(id int32) bool { return id >= 1346 && id <= 1349 }

func (d skillDefinition) bindServitor(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 servitor blessing %d", d.ID)
	count, priority := "10", "1"
	if d.ID == 1349 {
		count, priority = "20", "2"
	}
	if w.rank != 1 || d.spirit == nil || d.Mode != "A2" || d.MagicKind != "1" || d.TargetKind != "SERVITOR" || d.Group != "MULTI_BUFF" || d.Lifetime != "300" || d.Priority != priority || d.Reagent != "3031" || d.ReagentCount != count || len(d.Effects) != 1 || d.ID == 1349 && d.Effects[0].Power != "20" {
		return bad
	}
	var ops []string
	for i, list := range [][]spiritOp{d.spirit.Add, d.spirit.Sub, d.spirit.Mul} {
		for _, op := range list {
			value := strings.TrimSpace(op.Raw)
			if op.Player.Behind == "true" {
				value = "behind:" + op.Value
			}
			ops = append(ops, "+-*"[i:i+1]+op.Stat+"="+value)
		}
	}
	want := map[int32]string{
		1346: "+accCombat=4 -debuffVuln=10 *pDef=1.2 *pAtk=1.1 *pAtkSpd=1.2 *maxHp=1.2 *regHp=1.2 *runSpd=0.9",
		1347: "+mCritRate=2 -debuffVuln=10 *regMp=1.2 *mDef=1.2 *mAtk=1.2 *mAtkSpd=1.2 *runSpd=0.8",
		1348: "+accCombat=4 +rEvas=4 +absorbDam=5 -debuffVuln=10 *pAtkSpd=1.2 *critDmgPos=behind:1.2 *critRatePos=behind:1.2",
		1349: "+accCombat=4 -debuffVuln=20 *critRate=1.2 *pAtk=1.1 *critDmg=1.2 *pAtkSpd=1.2 *runSpd=0.8 *pDef=1.2 *mDef=1.2 *mAtk=1.2 *mAtkSpd=1.2",
	}
	if strings.Join(ops, " ") != want[d.ID] {
		return fmt.Errorf("%w: %v", bad, ops)
	}
	delete(p, &w.power)
	p[&w.initial], p[&w.escape], p[&w.consumeID], p[&w.consumeCount] = d.RawInitial, d.RawEffectRange, d.Reagent, count
	return nil
}

func (s *play) servitorEffect(now time.Time) int32 {
	b := s.companion.blessing
	if s.pet.servitor() && now.Before(b.until) {
		return b.id
	}
	return 0
}

func (s *play) servitorMaxHP(now time.Time) int32 {
	hp := int32(float64(s.pet.template.stats["org_hp"]) * s.servitorBonus(1045, now, 1))
	switch s.servitorEffect(now) {
	case 1346, 1349:
		return hp + hp/5
	}
	return hp
}
func (s *play) expireServitor(now time.Time) bool {
	changed := false
	for id, h := range s.companion.boons {
		if petHealOverTime(id) && s.summonHealTick(now, h) {
			changed = true
		}
		if !now.Before(h.until) {
			delete(s.companion.boons, id)
			if id == 1045 && s.pet.servitor() {
				s.companion.hp = min(s.companion.hp, s.servitorMaxHP(now))
			}
			changed = true
		}
	}
	b := &s.companion.blessing
	if b.id == 0 || now.Before(b.until) {
		return changed
	}
	*b = herbEffect{}
	if s.pet.servitor() {
		s.companion.hp = min(s.companion.hp, s.servitorMaxHP(now))
	}
	return true
}
func (s *play) applyServitor(id int32, now time.Time) {
	c := &s.companion
	if !servitorBuff(id) || !s.pet.servitor() || s.pet.dead || c.hp <= 0 || s.servitorEffect(now) == 1349 && id != 1349 {
		return
	}
	hp := s.pet.template.stats["org_hp"]
	c.hp = min(c.hp, hp)
	c.blessing = herbEffect{id: id, until: now.Add(300 * time.Second)}
	if id == 1349 {
		c.hp += hp / 5
	}
}
func (s *play) servitorImpact(h impact, now time.Time) error {
	w := h.spell
	if h.servitorID == 0 || s.pet.id != h.servitorID || !s.pet.servitor() || s.pet.dead || s.companion.hp <= 0 || !s.servitorInRange(h) {
		return s.send(packet{0x49}.ints(s.selected.ObjectID))
	}
	if h.launch {
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, s.pet.id))
	}
	s.mp -= w.cost
	if secondBoon(w.id).ranks > 0 {
		if s.companion.boons == nil {
			s.companion.boons = make(map[int32]herbEffect)
		}
		old := s.companion.boons[w.id]
		if !now.Before(old.until) || old.priority <= w.modifier.priority {
			s.companion.boons[w.id] = w.buff(now)
		}
	} else if directServitorRecovery(w.id) {
		if w.id == 1013 {
			s.recoverServitor(w, now, 0, 1)
		} else {
			t, _, _ := s.attributes()
			v := summonHealing{id: h.servitorID, amount: w.restoration(t.magic, h.shot)}
			if w.id == 1217 {
				v.effect = w.greaterEffect(now)
			}
			s.healSummon(v, now)
		}
	} else if servitorRecovery(w.id) {
		t, _, _ := s.attributes()
		s.recoverServitor(w, now, t.magic, h.shot)
	} else {
		s.applyServitor(w.id, now)
	}
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	return s.send(s.mana(), s.petInfo())
}
func (s *play) scaleServitor(x *companionStats, now time.Time) {
	id := s.servitorEffect(now)
	if id == 1348 {
		x.speed = x.speed * 12 / 10
	}
	if id == 1346 || id == 1349 {
		x.attack *= 1.1
		x.defence *= 1.2
		x.speed = x.speed * 12 / 10
	}
	if id == 1347 || id == 1349 {
		x.magic *= 1.2
		x.mDef *= 1.2
		x.run = x.run * 8 / 10
	}
	if id == 1346 {
		x.run = x.run * 9 / 10
	}
	if id == 1349 {
		x.critical = x.critical * 12 / 10
	}
	x.magic *= s.servitorBonus(1059, now, 1)
	x.mDef *= s.servitorBonus(1036, now, 1)
	x.speed = int32(math.Round(float64(x.speed) * s.servitorBonus(1086, now, 1)))
	x.critical = int32(math.Round(float64(x.critical) * s.servitorBonus(1077, now, 1)))
}
func (s *play) servitorAccuracy(now time.Time) int32 {
	bonus := int32(s.servitorBonus(1240, now, 0))
	switch s.servitorEffect(now) {
	case 1346, 1348, 1349:
		return bonus + 4
	}
	return bonus
}
func (s *play) servitorEvasion(now time.Time) int32 {
	bonus := int32(s.servitorBonus(1087, now, 0))
	if s.servitorEffect(now) == 1348 {
		return bonus + 4
	}
	return bonus
}
func (s *play) servitorCasting(now time.Time) float64 {
	bonus := s.servitorBonus(1085, now, 1)
	switch s.servitorEffect(now) {
	case 1347, 1349:
		return bonus * 1.2
	}
	return bonus
}
func (s *play) servitorMagicCritical(now time.Time) int {
	if s.servitorEffect(now) == 1347 {
		return 12
	}
	return 10
}

func (s *play) liveServitor(id int32, now time.Time) bool {
	return s.health > 0 && s.recoverableServitor(id, now)
}

func (s *play) recoverableServitor(id int32, now time.Time) bool {
	return id != 0 && id == s.pet.id && s.ownsSessionCharacter() && s.pet.servitor() && !s.pet.dead && s.companion.hp > 0 && now.Before(s.companion.expires)
}

// Creature.onMagicLaunchedTimer checks ONE buffs once, before the flight.
// SERVITOR spells retain their separate checks at both stages.
func (s *play) servitorInRange(h impact) bool {
	from := position(s.selected)
	limit := float64(h.spell.escape)
	if servitorOne(h.spell.id) {
		if !h.launch {
			return true
		}
		limit = math.Nextafter(limit+math.Trunc(s.game.classes[s.selected.ClassID].radius[0]), 0)
	}
	return distance3(from, s.pet.pos) <= limit && (!h.checkSight || s.game.geo != nil && s.game.geo.canSeeTarget(from, s.pet.pos))
}

func (s *play) startServitorBoon(now time.Time, t template, walk *shieldApproach, following bool) error {
	s.shieldWalk = nil
	from, to := position(s.selected), s.pet.pos
	w := walk.spell
	if s.target != walk.servitorID || !s.validPetCast(walk.servitorID, w, now) ||
		s.sitting || s.controlled(now, false) || !s.canCastModifier(now, t, w) ||
		s.game.geo == nil || !s.game.geo.canSeeTarget(from, to) {
		if following {
			return s.send(s.stopMoving(), packet{37})
		}
		return s.send(packet{37})
	}
	// CreatureAI.maybeMoveToPawn uses integer template radii, with
	// additional tolerance only after following has begun.
	reach := float64(w.reach) + math.Trunc(t.radius[0]) + math.Trunc(float64(float32(s.pet.template.npc.Radius.Value)))
	moving := len(s.move.path) > 0 || len(s.move.remaining) > 0
	distance := distance2(from, to)
	threshold := reach
	if following {
		threshold += 100
	}
	if distance >= threshold {
		if following && moving && s.destination == to {
			s.shieldWalk = walk
			return nil
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		if move := s.approach(to, math.Nextafter(reach, 0), true, now); move != nil {
			s.shieldWalk = walk
			s.destination = to
			return s.send(move)
		}
		return s.send(s.stopMoving(), packet{37})
	}
	if moving {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	return s.castModifier(now, nil, t, w)
}

func (s *play) servitorBonus(id int32, now time.Time, base float64) float64 {
	if h, ok := s.companion.boons[id]; ok && s.pet.servitor() && !s.pet.dead && now.Before(h.until) {
		return h.amount
	}
	return base
}
