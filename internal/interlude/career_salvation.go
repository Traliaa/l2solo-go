package interlude

import (
	"fmt"
	"time"
)

func resurrectionBlessing(id int32) bool { return id == 438 || id == 1410 }

func (d skillDefinition) bindRevivalBlessing(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 revive blessing %d", d.ID)
	if d.MagicKind != "1" || w.rank != 1 || d.Mode != "A2" || d.Group != "RESURRECTION_SPECIAL" || d.Priority != "2" || len(d.Effects) != 1 || d.Effects[0].Name != "ResurrectionSpecial" || d.Effects[0].Power != "100" {
		return bad
	}
	delete(p, &w.power)
	p[&w.consumeID], p[&w.consumeCount], p[&w.initial] = d.Reagent, d.ReagentCount, d.RawInitial
	duration := time.Hour
	if d.ID == 438 {
		if d.TargetKind != "SELF" || d.RawMagic != "-1" || d.Lifetime != "1800" || d.Reagent != "8873" || d.ReagentCount != "1" {
			return bad
		}
		duration = 30 * time.Minute
		delete(p, &w.reach)
		delete(p, &w.magicLevel)
		w.magicLevel = -1
	} else {
		if d.TargetKind != "ONE" || d.StaticReuse != "true" || d.Lifetime != "3600" || d.Reagent != "8874" || d.ReagentCount != "2" {
			return bad
		}
		p[&w.escape] = d.RawEffectRange
	}
	w.modifier = &attackModifier{duration: duration, group: d.Group, priority: 2, factor: 1}
	return nil
}

// Playable.doDie checks both special resurrection and Noblesse independently.
func (s *play) revivalBlessing(now time.Time) (packet, bool) {
	s.reviveOffer = false
	for _, id := range [...]int32{438, 1410} {
		h := s.boosts[id]
		if !now.Before(h.until) {
			continue
		}
		delete(s.boosts, id)
		if s.seat != nil && s.seat.olympiad {
			return nil, true
		}
		s.reviveOffer = true
		s.blessingRequest = nextRevivalRequest()
		return packet{0xed}.ints(revivePrompt, 1, 0).text(h.reviver).ints(0, int32(s.blessingRequest)), true
	}
	return nil, false
}

func (s *play) answerBlessing(b []byte) error {
	if len(b) != 13 {
		return errPacket
	}
	if !s.reviveOffer || s.health > 0 || le.Uint32(b[1:]) != revivePrompt || s.blessingRequest == 0 || le.Uint32(b[9:]) != s.blessingRequest {
		return nil
	}
	s.reviveOffer = false
	if le.Uint32(b[5:]) != 1 {
		return nil
	}
	t, _, _ := s.attributes()
	s.restoreLife(t.hp*.65, t.level)
	s.publishPeer()
	return s.send(packet{7}.ints(s.selected.ObjectID), s.info(), s.vitals(), s.effects(s.commandTime()))
}
