package interlude

import (
	"fmt"
	"time"
)

func (d skillDefinition) bindBalance(w *attackSkill, p map[*int32]string) error {
	if d.Mode != "A1" || w.rank != 1 || d.MagicKind != "1" || d.TargetKind != "PARTY" || d.AreaRange != "750" || len(d.Effects) != 1 || d.Effects[0].Name != "RebalanceHP" {
		return fmt.Errorf("unexpected CT0 Balance Life")
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	p[&w.area], p[&w.initial] = d.AreaRange, d.RawInitial
	return nil
}

// Share immutable HP observations, never a pointer to another player's play.
type lifeShare struct {
	hp, cap              float64
	petID, petHP, petCap int32
}
type lifeDelta struct {
	hp         float64
	petID, pet int32
}

func (s *play) currentShare(t template, now time.Time) lifeShare {
	x := lifeShare{hp: s.health, cap: t.hp}
	if s.pet.id != 0 && s.pet.template != nil && !s.pet.dead {
		x.petID = s.pet.id
		if s.career != nil && !s.pet.servitor() {
			x.petHP, x.petCap = s.career.pet.hp, s.career.pet.maxHP
		} else {
			x.petHP, x.petCap = s.companion.hp, s.servitorMaxHP(now)
		}
	}
	return x
}
func (x lifeShare) inRange(origin point, v petView, radius int32) lifeShare {
	if x.petHP <= 0 || x.petCap <= 0 || v.template == nil || v.template.npc == nil || distance3(origin, v.pos) > float64(radius)+v.template.npc.Radius.Value {
		x.petID, x.petHP, x.petCap = 0, 0, 0
	}
	return x
}
func (x lifeShare) delta(ratio float64) lifeDelta {
	return lifeDelta{x.cap*ratio - x.hp, x.petID, max(1, int32(float64(x.petCap)*ratio)) - x.petHP}
}
func (s *play) balanceLife(h impact, now time.Time) error {
	if s.actor.roster() == nil {
		return s.send(s.mana())
	}
	origin := position(s.selected)
	t, _, _ := s.attributes()
	radius := h.spell.area + int32(t.radius[s.selected.Sex])
	self := s.currentShare(t, now).inRange(origin, s.pet, radius)
	hp, capacity := self.hp+float64(self.petHP), self.cap+float64(self.petCap)
	type recipient struct {
		p     knownPeer
		share lifeShare
	}
	var targets []recipient
	for _, p := range h.allies {
		v := s.chantPeer(p, h.spell)
		if v == nil || v.balance.hp <= 0 || v.balance.cap <= 0 {
			continue
		}
		x := v.balance.inRange(origin, v.pet, radius)
		hp += x.hp + float64(x.petHP)
		capacity += x.cap + float64(x.petCap)
		targets = append(targets, recipient{p, x})
	}
	if capacity <= 0 {
		return s.send(s.mana())
	}
	ratio := hp / capacity
	for _, target := range targets {
		q := &target.p.actor.shields
		delta := target.share.delta(ratio)
		q.mu.Lock()
		if s.chantPeer(target.p, h.spell) != nil {
			q.pending = append(q.pending, shieldDelivery{balance: &delta})
		}
		q.mu.Unlock()
	}
	if err := s.applyShare(self.delta(ratio)); err != nil {
		return err
	}
	s.publishPeer()
	return s.send(s.vitals())
}
func (s *play) applyShare(d lifeDelta) error {
	if s.health <= 0 {
		return nil
	}
	if d.hp > 0 {
		t, _, _ := s.attributes()
		s.health = s.recoverHP(t.hp, d.hp)
	} else {
		s.health = max(min(1, s.health), s.health+d.hp)
	}
	if d.petID == 0 || d.petID != s.pet.id || s.pet.dead || d.pet == 0 {
		return nil
	}
	if s.career != nil && !s.pet.servitor() {
		p := &s.career.pet
		if p.hp > 0 && p.maxHP > 0 {
			p.hp = max(1, min(p.maxHP, p.hp+d.pet))
			return s.send(s.currentPetInfo())
		}
	} else if s.companion.hp > 0 {
		s.companion.hp = max(1, min(s.servitorMaxHP(s.commandTime()), s.companion.hp+d.pet))
		return s.send(s.petInfo())
	}
	return nil
}
