package interlude

import (
	"fmt"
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
	hp := s.pet.template.stats["org_hp"]
	switch s.servitorEffect(now) {
	case 1346, 1349:
		return hp + hp/5
	}
	return hp
}
func (s *play) expireServitor(now time.Time) bool {
	b := &s.companion.blessing
	if b.id == 0 || now.Before(b.until) {
		return false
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
	if h.servitorID == 0 || s.pet.id != h.servitorID || !s.pet.servitor() || s.pet.dead || s.companion.hp <= 0 || distance3(position(s.selected), s.pet.pos) > float64(w.escape) || h.checkSight && !s.game.geo.canSeeTarget(position(s.selected), s.pet.pos) {
		return s.send(packet{0x49}.ints(s.selected.ObjectID))
	}
	if h.launch {
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, s.pet.id))
	}
	s.mp -= w.cost
	if servitorRecovery(w.id) {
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
}
func (s *play) servitorAccuracy(now time.Time) int32 {
	switch s.servitorEffect(now) {
	case 1346, 1348, 1349:
		return 4
	}
	return 0
}
func (s *play) servitorEvasion(now time.Time) int32 {
	if s.servitorEffect(now) == 1348 {
		return 4
	}
	return 0
}
func (s *play) servitorCasting(now time.Time) float64 {
	switch s.servitorEffect(now) {
	case 1347, 1349:
		return 1.2
	}
	return 1
}
func (s *play) servitorMagicCritical(now time.Time) int {
	if s.servitorEffect(now) == 1347 {
		return 12
	}
	return 10
}
