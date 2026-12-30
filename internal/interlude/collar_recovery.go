package interlude

import (
	"context"
	"database/sql"
	"maps"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

func (s *play) liveCollar(id int32) bool {
	return s.health > 0 && s.recoverableCollar(id)
}
func (s *play) recoverableCollar(id int32) bool {
	v := s.pet
	if id == 0 || v.id != id || v.dead || v.servitor() || v.template == nil || v.template.npc == nil || s.petControl <= 0 || v.template.controlID == manacles || !s.ownsSessionCharacter() || s.duelControlItem() == nil {
		return false
	}
	if s.career != nil {
		p := &s.career.pet
		return p.actor != nil && p.actor.id == id && p.actor.master == s.actor && p.hp > 0
	}
	row := s.companion.stored
	return s.companion.hp > 0 && (row.ControlID == 0 && s.game.gludio == nil || row.ControlID == s.petControl && row.ItemID == v.template.controlID && row.CharacterID == s.actor.id && row.OwnerName == s.user && row.Active && row.Hp > 0)
}
func (s *play) liveRecoveryPet(id int32, now time.Time) bool {
	return s.liveServitor(id, now) || s.liveCollar(id)
}
func (s *play) validPetCast(id int32, w *attackSkill, now time.Time) bool {
	return s.liveServitor(id, now) || directServitorRecovery(w.id) && s.liveCollar(id)
}
func (s *play) recoveryInfo() packet {
	if s.career != nil && !s.pet.servitor() {
		return s.currentPetInfo()
	}
	return s.petInfo()
}

func (v summonHealing) restore(hp, mp, maxHP, maxMP, level int32) (int32, int32) {
	if hp <= 0 {
		return hp, mp
	}
	hp += min(max(0, maxHP-hp), int32(v.amount))
	mp += min(max(0, maxMP-mp), int32(manaByLevel(v.mana, level, v.magicLevel)))
	return hp, mp
}

func (s *play) receivePetHeal(v summonHealing, now time.Time) (bool, error) {
	if s.pet.servitor() {
		return s.healSummon(v, now), nil
	}
	if !s.recoverableCollar(v.id) {
		return false, nil
	}
	if s.blocksServitorRecovery(now) {
		v.amount, v.mana = 0, 0
	}
	if s.career != nil {
		return true, s.healCareerPet(v, now)
	}
	c := &s.companion
	w := s.pet.template
	hp, mp := v.restore(c.hp, c.mp, w.stats["org_hp"], w.stats["org_mp"], w.npc.Level)
	beforeHP, beforeMP := c.hp, c.mp
	c.hp, c.mp = hp, mp
	if err := s.persistPet(now, true); err != nil {
		c.hp, c.mp = beforeHP, beforeMP
		return false, err
	}
	slot := &c.recovery
	if v.effect.id == 1229 {
		slot = &c.chantRecovery
	}
	if acceptPetHeal(*slot, v.effect, now) {
		*slot = v.effect
	}
	return true, nil
}

func (s *play) healCareerPet(v summonHealing, now time.Time) error {
	p := &s.career.pet
	next := maps.Clone(p.ailments)
	if next == nil {
		next = map[string]herbEffect{}
	}
	h := v.effect
	apply := acceptPetHeal(next[h.group], h, now)
	if apply {
		next[h.group] = h
	}
	for _, group := range []string{"POISON", "BLEEDING"} {
		if h, ok := next[group]; ok && v.cure > 0 && h.priority <= v.cure {
			delete(next, group)
		}
	}
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		if !r.Active || r.Hp <= 0 {
			return errRefused
		}
		w := s.pet.template
		level, stats := (petExperience{current: r.Xp}).stats(w)
		r.Hp, r.Mp = v.restore(r.Hp, r.Mp, s.game.petHP(w, level), stats["org_mp"], level)
		for group, old := range p.ailments {
			if next[group].id != old.id {
				if _, err := tx.ExecContext(ctx, "DELETE FROM interlude_profession_pet_skills WHERE control_id=$1 AND skill_id=$2", r.ControlID, old.id); err != nil {
					return err
				}
			}
		}
		if apply {
			return db.New(tx).StorePetArea(ctx, db.StorePetAreaParams{ControlID: r.ControlID, SkillID: h.id, SkillRank: h.level, UntilMs: h.until.UnixMilli()})
		}
		return nil
	})
	if err == nil {
		p.ailments = next
	}
	return err
}

func collarTicks(h *herbEffect, now time.Time) int32 {
	if h.period <= 0 || h.next.IsZero() {
		return 0
	}
	var gain int32
	for !h.next.After(now) && h.next.Before(h.until) {
		gain += int32(h.amount * float64(float32(h.period.Milliseconds())/1000))
		h.next = h.next.Add(h.period)
	}
	return gain
}
func (s *play) tickCollarHeal(now time.Time) error {
	c := &s.companion
	h, chant := c.recovery, c.chantRecovery
	if h.id == 0 && chant.id == 0 || !s.recoverableCollar(s.pet.id) {
		return nil
	}
	gain := collarTicks(&h, now) + collarTicks(&chant, now)
	if !now.Before(chant.until) {
		chant = herbEffect{}
	}
	if !now.Before(h.until) {
		h = herbEffect{}
	}
	before := c.hp
	c.hp += min(max(0, s.pet.template.stats["org_hp"]-c.hp), gain)
	if c.hp != before {
		if err := s.persistPet(now, true); err != nil {
			c.hp = before
			return err
		}
	}
	c.recovery, c.chantRecovery = h, chant
	if c.hp != before {
		return s.send(s.petInfo())
	}
	return nil
}

func (s *play) directCollarHeal(h impact, amount float64) error {
	w := h.spell
	if h.launch {
		if !s.servitorInRange(h) {
			return s.send(packet{0x49}.ints(s.selected.ObjectID))
		}
		h.launch = false
		h.at = h.at.Add(shieldFlight)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, h.servitorID))
	}
	v := summonHealing{id: h.servitorID, amount: amount, cure: w.cure}
	if w.id == 1013 {
		v.mana, v.magicLevel = w.heal, w.magicLevel
	}
	if w.id == 1217 {
		v.effect = w.greaterEffect(h.at)
	}
	ok, err := s.receivePetHeal(v, h.at)
	if err != nil {
		return err
	}
	if !ok {
		return s.send(packet{0x49}.ints(s.actor.id))
	}
	s.mp -= w.cost
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	return s.send(s.mana(), s.recoveryInfo())
}
