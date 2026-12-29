package interlude

const arenaReadyText = "К тренировке на Олимпиаде готов."

func (s *play) arenaReady(base template) bool {
	_, ok := s.arenaCheck(base)
	return ok
}
func (s *play) olympiadPlan(base template) string {
	message, _ := s.arenaCheck(base)
	return message
}
func (s *play) arenaCheck(base template) (string, bool) {
	switch {
	case s.journal[247] != -1:
		return "", false
	case s.activeSlot != 0:
		return "Возвращаюсь на основной класс.", false
	case base.level < 76 || s.selected.ClassID < 88:
		return "Готовлю третью профессию.", false
	case s.health < base.hp*.9 || float64(s.mp) < base.mp*.8:
		return "Восстанавливаю HP и MP перед Олимпиадой.", false
	}
	weapon, armor := false, false
	for _, v := range s.bag() {
		if !wearableGrade(v.def.grade, base.level) || v.def.grade != "A" && v.def.grade != "S" {
			continue
		}
		switch v.EquippedSlot {
		case 7:
			weapon = true
		case 10:
			armor = true
		}
	}
	if !weapon || !armor {
		return "Ищу оружие и броню для Олимпиады.", false
	}
	for _, d := range base.skills {
		w := d.Attack
		if !d.disabled && d.BlockedOlympiad != "true" && w != nil && w.id == d.ID && w.rank > 0 && w.rank == d.DisplayLevel && w.hit > 0 && w.initial+w.cost <= s.mp && s.count(w.consumeID) >= w.consumeCount {
			return arenaReadyText, true
		}
	}
	return "Изучаю боевые умения для Олимпиады.", false
}

func (s *play) arenaRecovery() bool {
	if s.activeSlot != 0 || s.journal[247] != -1 || s.selected.ClassID < 88 {
		return false
	}
	b := s.base()
	return s.health < b.hp*.9 || float64(s.mp) < b.mp*.8
}
