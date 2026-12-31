package interlude

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

func (s *play) gearTalkEnabled() bool {
	return s.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_GEAR_TALK") == "1"
}

func shortShotLabel(d itemDef) string {
	grade := d.grade
	if grade == "" || grade == "NONE" {
		grade = "NG"
	} else if shotGrade[grade] == 0 {
		return ""
	}
	switch d.handler {
	case "SoulShots":
		return "SS " + grade
	case "SpiritShot":
		return "SpS " + grade
	case "BlessedSpiritShot":
		return "BSpS " + grade
	}
	return ""
}

// GearTalk.NUM refers to a template except for "лот", which always
// identifies a particular object. PLUS must survive chat normalization.
var gearNumber = regexp.MustCompile(`^(лот|id|ид|предмет) *([0-9]+)$`)
var gearPlus = regexp.MustCompile(`(?:\+|заточка) *([0-9]+)`)

type gearQuestion struct {
	object, item, plus int32
	name               string
}

func parseGearQuestion(raw string) (gearQuestion, bool) {
	q := gearQuestion{plus: -1}
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(raw, " !?.")), " "))
	key = strings.ReplaceAll(key, "ё", "е")
	for _, prefix := range []string{"сколько стоит ", "сколько осталось ", "почем ", "цена ", "есть ", "продаешь "} {
		if rest, ok := strings.CutPrefix(key, prefix); ok {
			key = rest
			break
		}
	}
	key = strings.TrimSuffix(key, " есть")
	if m := gearPlus.FindStringSubmatchIndex(key); m != nil {
		// Allow "+4 id 123" and "id 123+4", never a partial number.
		if m[1] != len(key) && (m[0] != 0 || key[m[1]] != ' ') {
			return q, false
		}
		n, err := strconv.ParseUint(key[m[2]:m[3]], 10, 31)
		if err != nil || n > 16 {
			return q, false
		} // CT0 migration 048
		q.plus = int32(n)
		key = strings.TrimSpace(key[:m[0]] + key[m[1]:])
	}
	if strings.Contains(key, "+") || strings.Contains(key, "заточка") {
		return q, false
	}
	if m := gearNumber.FindStringSubmatch(key); m != nil {
		n, err := strconv.ParseUint(m[2], 10, 31)
		if err != nil || n == 0 {
			return q, false
		}
		if m[1] == "лот" {
			q.object = int32(n)
		} else {
			q.item = int32(n)
		}
		return q, true
	}
	if q.plus < 0 {
		return q, false
	}
	if n, err := strconv.ParseUint(key, 10, 31); err == nil {
		q.item = int32(n)
		return q, n > 0
	}
	for _, r := range key {
		if r >= '0' && r <= '9' {
			return q, false
		}
	}
	q.name = tradeWords(key)
	return q, key == "" || q.name != ""
}

func (s *play) gearAvailable(l goodsLine) bool {
	d, ok := s.game.defs[l.item]
	if !ok || s.store.mode != 1 || l.object <= 0 || l.price <= 0 || l.qty != 1 || d.stackable || d.slot < 0 || l.enchant < 0 || l.enchant > 16 || l.enchant > 0 && d.enchant == nil {
		return false
	}
	h := s.marketItem(l.object, 1, 0)
	return h != nil && h.CharacterID == s.actor.id && h.ItemID == l.item && h.EnchantLevel == l.enchant
}

func (s *play) selectedGearAvailable(old *bartzTradeQuestion) bool {
	for _, l := range s.store.lines {
		if l.object == old.object && l.item == old.item && l.enchant == old.enchant && s.gearAvailable(l) {
			return true
		}
	}
	return false
}

func (s *play) gearAnswer(raw, key string, old *bartzTradeQuestion) (string, goodsLine, bool) {
	q, ok := parseGearQuestion(raw)
	if !ok && old != nil && old.object > 0 {
		switch key {
		case "почем", "цена", "сколько осталось", "сколько штук", "сколько стоит":
			q, ok = gearQuestion{object: old.object, item: old.item, plus: old.enchant}, true
		}
	}
	if !ok {
		return "", goodsLine{}, strings.Contains(raw, "+") || strings.Contains(key, "заточка")
	}
	var found goodsLine
	for _, l := range s.store.lines {
		if q.object != 0 && l.object != q.object || q.item != 0 && l.item != q.item || q.plus >= 0 && l.enchant != q.plus ||
			q.name != "" && !s.tradeMatch(l, q.name) || !s.gearAvailable(l) {
			continue
		}
		if found.item != 0 {
			return fmt.Sprintf("Есть лот %d +%d и лот %d +%d. Уточни лот или заточку.", found.object, found.enchant, l.object, l.enchant), goodsLine{item: -1}, true
		}
		found = l
	}
	if found.item == 0 {
		return "", found, true
	}
	return fmt.Sprintf("Лот %d, ID %d +%d, осталось %d шт. по %d аден за штуку.", found.object, found.item, found.enchant, found.qty, found.price), found, true
}
