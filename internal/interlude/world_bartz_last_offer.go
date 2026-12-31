package interlude

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// LastOffer is an informational quote. The store inbox is stable during
// repricing and partial fills, but a new opening gets a new inbox.
type bartzLastOffer struct {
	owner *participant
	inbox chan goodsRequest
	mode  byte
	row   goodsLine
	until time.Time
}

func lastOfferYes(key string) bool {
	switch key {
	case "да", "ок", "окей", "ага", "угу", "давай", "хорошо", "ладно", "го", "беру", "забираю", "куплю", "покупаю", "продам", "продаю", "отдам", "согласен", "согласна", "договорились", "по рукам", "идет", "устраивает", "подходит", "давай заберу", "я беру", "я согласен", "я согласна", "заберу", "беру все", "заберу все", "беру всю пачку", "беру за эту цену", "согласен на эту цену", "продано", "готов", "готова", "го трейд", "давай трейд", "кидай трейд", "трейд":
		return true
	}
	return false
}

func lastOfferIntent(key string) (yes, cancel bool) {
	switch key {
	case "нет", "отмена", "передумал", "пас", "не надо", "уже нашел", "отбой", "стоп", "не актуально", "неактуально", "забей", "не хочу", "уже купил", "уже продал", "не интересно", "дорого не беру", "не нужен", "не нужна", "хватит":
		return false, true
	}
	if lastOfferYes(key) {
		return true, false
	}
	first, rest, _ := strings.Cut(key, " ")
	switch first {
	case "да", "ок", "хорошо", "угу", "ага", "ладно", "окей", "давай":
		return lastOfferYes(rest), false
	}
	return false, false
}

// Called only after delivery of a quote. Never retain the human's text,
// an inventory reference, or a copy of the complete menu.
func (s *play) rememberOffer(q *bartzTradeQuestion, key string, total bool, now time.Time) {
	q.offer = bartzLastOffer{}
	var row goodsLine
	for _, l := range s.store.lines {
		if l.item != q.item || q.object > 0 && (l.object != q.object || l.enchant != q.enchant) {
			continue
		}
		if row.item != 0 {
			return
		}
		row = l
	}
	if total {
		if arg, ok := strings.CutPrefix(key, "сколько за "); ok && arg != "все" {
			n, err := strconv.ParseUint(arg, 10, 31)
			if err != nil || n < 1 || n > uint64(row.qty) {
				return
			}
			row.qty = int32(n)
		}
	}
	if row.item <= 0 || row.qty <= 0 || row.price <= 0 || int64(row.qty)*int64(row.price) > math.MaxInt32 {
		return
	}
	q.offer = bartzLastOffer{s.actor, s.store.requests, s.store.mode, row, now.Add(90 * time.Second)}
}

// LastOffer.reply never opens a trade, reserves inventory or acknowledges
// a payment. The ordinary CT0 window still validates a separate order.
func (s *play) confirmOffer(o bartzLastOffer, now time.Time) (string, bool) {
	if o.owner != s.actor || o.inbox == nil || o.inbox != s.store.requests || o.mode != s.store.mode {
		return "", false
	}
	if !now.Before(o.until) {
		return "Срок предложения истёк. Спроси цену заново.", false
	}
	q := o.row
	changed := "Лот изменился. Уточни условия заново."
	for _, l := range s.store.lines {
		if l.item != q.item || l.object != q.object || l.enchant != q.enchant {
			continue
		}
		if l.qty < 1 || l.price < 1 {
			return changed, false
		}
		if l.price != q.price {
			return fmt.Sprintf("Цена изменилась с %d до %d аден за штуку. Уточни условия заново.", q.price, l.price), false
		}
		if l.qty < q.qty {
			return fmt.Sprintf("Осталось только %d шт. вместо %d. Уточни условия заново.", l.qty, q.qty), false
		}
		sum := int64(q.price) * int64(q.qty)
		action := "Продаю"
		if o.mode == 1 {
			h := s.marketItem(q.object, q.qty, 0)
			if h == nil || h.CharacterID != s.actor.id || h.ItemID != q.item || h.EnchantLevel != q.enchant || int64(s.count(57))+sum > math.MaxInt32 {
				return changed, false
			}
		} else {
			action = "Покупаю"
			if int64(s.count(57)) < sum {
				return changed, false
			}
		}
		return fmt.Sprintf("%s %d шт. по %s, итого %s. Сделка через лавку.", action, q.qty, tradeMoney(int64(q.price), "адене"), tradeMoney(sum, "адена")), true
	}
	return changed, false
}
