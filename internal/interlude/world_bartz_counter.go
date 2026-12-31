package interlude

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type stallCounter struct {
	mode  byte // 0 is neutral, otherwise the expected store mode.
	price int32
}

var stallCounterPrice = regexp.MustCompile(`^(предлагаю|возьмешь|отдашь) по ([1-9][0-9]{0,9})(?: аден[аыу]?)?\??$`)

func parseStallCounter(raw string) (stallCounter, bool) {
	text := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "ё", "е")
	switch text {
	case "уступишь", "уступишь?":
		return stallCounter{mode: 1}, true
	case "торг есть", "торг есть?":
		return stallCounter{}, true
	}
	m := stallCounterPrice.FindStringSubmatch(text)
	if m == nil {
		return stallCounter{}, false
	}
	n, err := strconv.ParseUint(m[2], 10, 31)
	if err != nil {
		return stallCounter{}, false
	}
	c := stallCounter{price: int32(n)}
	switch m[1] {
	case "возьмешь":
		c.mode = 3
	case "отдашь":
		c.mode = 1
	}
	return c, true
}

// PublicDeal.counter and fair. The CT0 store price is shared by all
// visitors, so the threshold only affects the reply, never the menu.
func (c stallCounter) reply(mode byte, price int32) string {
	action := "Продаю"
	if mode == 3 {
		action = "Покупаю"
	}
	terms := action + " по " + tradeMoney(int64(price), "адене") + " за штуку."
	proposed, base := int64(c.price), int64(price)
	switch {
	case c.mode != 0 && c.mode != mode:
		return "У меня другой тип лавки. " + terms
	case proposed == 0:
		return "Цена в лавке фиксирована. " + terms
	case mode == 1 && proposed*10 < base*9:
		return "Слишком дёшево. " + terms
	case mode == 3 && proposed*10 > base*11:
		return "Слишком дорого. " + terms
	case mode == 1 && proposed < base || mode == 3 && proposed > base:
		return "Цена близкая, но в лавке она фиксирована. " + terms
	default:
		return terms + " Расчёт через лавку."
	}
}

func (s *play) counterAnswer(o bartzLastOffer, c stallCounter, now time.Time) string {
	d := s.game.defs[o.row.item]
	if !d.stackable || d.category == 3 || d.noTrade || o.row.item == 57 || o.row.enchant != 0 {
		return ""
	}
	if reason, ok := s.confirmOffer(o, now); !ok {
		return reason
	}
	return c.reply(o.mode, o.row.price)
}
