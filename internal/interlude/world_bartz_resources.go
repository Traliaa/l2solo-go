package interlude

import (
	"fmt"
	"math/bits"
)

// HuntTalk.answer, limited to questions addressed to a party member.
func bartzResourceTopic(key string) string {
	switch key {
	case "как мана", "как с маной", "сколько маны", "сколько мп", "сколько mp", "мана есть", "оом", "oom":
		return "field_mp"
	case "какие бафы", "какие баффы", "как с бафом", "как с баффом", "забафан", "забаффан":
		return "field_buff"
	case "сколько сосок", "соски есть", "есть соски", "хватит сосок", "на сколько хватит сосок", "сколько зарядов", "сколько шотов":
		return "field_shots"
	}
	return ""
}

func (s *play) bartzResourceLine(topic string) string {
	switch topic {
	case "field_mp":
		maxMP := s.base().mp
		if maxMP <= 0 {
			return "Не могу оценить запас маны."
		}
		line := fmt.Sprintf("МП %d%%.", int(min(100., max(0., float64(s.mp)*100/maxMP))))
		if s.sitting && s.store == nil && s.stall == nil {
			line += " Сижу, восстанавливаюсь."
		}
		return line
	case "field_buff":
		// Count distinct CT0 groups in the same plan used for auto-buffing.
		now := s.commandTime()
		var active uint8
		for _, effect := range s.boosts {
			if now.Before(effect.until) {
				active |= bartzBuffBit(effect.group)
			}
		}
		plan := bartzBuffBit("PD_UP") | bartzBuffBit("PA_UP") | bartzBuffBit("ATTACK_TIME_DOWN") |
			bartzBuffBit("CRITICAL_PROB_UP") | bartzBuffBit("CRITICAL_DMG_UP")
		if bartzMage(classFamily(s.selected.ClassID)) {
			plan = bartzBuffBit("PD_UP") | bartzBuffBit("CASTING_TIME_DOWN") | bartzBuffBit("MA_UP")
		}
		return fmt.Sprintf("На мне %d из %d основных бафов.", bits.OnesCount8(active&plan), bits.OnesCount8(plan))
	case "field_shots":
		p := s.shotPouch()
		if p.cost <= 0 {
			return "Сейчас заряды не нужны."
		}
		// Different item IDs cannot pay for a charge together. The shop
		// stock counter is capped at 3000 and cannot answer this question.
		var charges int64
		for _, item := range s.bag() {
			if item.EquippedSlot < 0 && item.Quantity > 0 && item.def.shot() == p.kind && s.usableCharge(item.ItemID, p.kind) == p.cost {
				charges += int64(item.Quantity / p.cost)
			}
		}
		line := fmt.Sprintf("Зарядов в запасе %d, по %d шт.", charges, p.cost)
		if id := s.shots.loaded[p.kind]; id != 0 && s.usableCharge(id, p.kind) == p.cost {
			line += " Оружие заряжено."
		}
		return line
	}
	return ""
}
