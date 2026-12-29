package interlude

import (
	"fmt"
	"strings"
	"time"
)

// Only server-defined destinations and effects are accepted, including
// commands sent directly by a client without opening the menu first.
var gmTowns = []struct{ key, region, label string }{
	{"giran", "giran_castle_town", "Гиран"},
	{"aden", "aden_town", "Аден"},
	{"gludio", "gludio_castle_town", "Глудио"},
	{"gludin", "gludin_town", "Глудин"},
	{"dion", "dion_castle_town", "Дион"},
	{"oren", "oren_castle_town", "Орен"},
	{"heine", "heiness_town", "Хейн"},
	{"hunter", "hunter_town", "Деревня охотников"},
	{"goddard", "godard_town", "Годдард"},
	{"rune", "rune_town", "Руна"},
	{"schuttgart", "town_of_schuttgart", "Шутгарт"},
	{"island", "talking_island_town", "Говорящий остров"},
	{"elf", "elf_town", "Деревня эльфов"},
	{"darkelf", "darkelf_town", "Деревня тёмных эльфов"},
	{"orc", "orc_town", "Деревня орков"},
	{"dwarf", "dwarf_town", "Деревня гномов"},
}
var gmBuffs = []struct {
	key, label string
	id         int32
}{
	{"power", "Физическая атака", 2280},
	{"magic", "Магическая атака", 2281},
	{"haste", "Скорость атаки", 2282},
	{"casting", "Скорость магии", 2283},
	{"critical", "Шанс критического удара", 2284},
	{"speed", "Скорость бега", 2285},
}

func gmTool(cmd string) string {
	switch cmd {
	case "admin_heal":
		return "heal"
	case "admin_teleport":
		return "teleport"
	case "admin_buffs":
		return "buffs"
	case "admin_buff", "admin_buff all":
		return "buff"
	}
	for _, t := range gmTowns {
		if cmd == "admin_teleport "+t.key {
			return "travel"
		}
	}
	for _, b := range gmBuffs {
		if cmd == "admin_buff "+b.key {
			return "buff"
		}
	}
	return "unknown"
}

func gmLinks(action string) string {
	var body strings.Builder
	if action == "teleport" {
		for _, t := range gmTowns {
			fmt.Fprintf(&body, `<a action="bypass -h admin_teleport %s">%s</a><br1>`, t.key, t.label)
		}
	} else {
		body.WriteString(`Усиления на 5 минут<br><a action="bypass -h admin_buff">Все усиления</a><br>`)
		for _, b := range gmBuffs {
			fmt.Fprintf(&body, `<a action="bypass -h admin_buff %s">%s</a><br1>`, b.key, b.label)
		}
	}
	return body.String()
}

func (s *play) gmNotice(text string) error {
	return s.send(packet{0x4a}.ints(0, 0).text("GM").text(text), packet{37})
}
func (s *play) runGMTool(action, cmd string) error {
	s.game.mu.Lock()
	trading := s.actor.deal != nil
	s.game.mu.Unlock()
	if trading || !s.marketReadyPlayer() || s.battlefield != nil {
		return s.gmNotice("Остановитесь и завершите текущее действие.")
	}
	switch action {
	case "heal":
		t := s.base()
		s.health = t.hp
		s.setMana(t.mp)
		return s.send(s.vitals(), s.info())
	case "travel":
		if s.pet.id != 0 {
			return s.gmNotice("Перед телепортом отзовите питомца.")
		}
		for _, t := range gmTowns {
			if cmd != "admin_teleport "+t.key {
				continue
			}
			for _, at := range s.game.restart.towns[t.region] {
				// CT0 town respawn markers can sit up to 160 units above the
				// walkable floor (orc_town). Never use a remote or blocked layer.
				if floor, ok := s.game.geo.nearest(at); ok && floor.mask != 0 && absDelta(at.z, floor.z) <= 160 {
					at.z = floor.z + 5
					return s.travelTo(at, 0)
				}
			}
		}
		return s.gmNotice("В этой локации нет доступной точки телепорта.")
	case "buff":
		var effects []herbEffect
		for _, b := range gmBuffs {
			if cmd != "admin_buff" && cmd != "admin_buff all" && cmd != "admin_buff "+b.key {
				continue
			}
			h := s.game.effectCatalog()[[2]int32{b.id, 1}]
			if h.id != b.id || h.duration <= 0 {
				return s.gmNotice("Эффект отсутствует в данных сервера.")
			}
			effects = append(effects, h)
		}
		if len(effects) > 0 {
			return s.applyHerb(&pile{}, effects, time.Now())
		}
	}
	return s.send(packet{37})
}
