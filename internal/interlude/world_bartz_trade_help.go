package interlude

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// TradeMoney.sum and TradeMoney.per differ in the singular.
func tradeMoney(n int64, one string) string {
	unit := "аден"
	if end := n % 100; end < 11 || end > 14 {
		switch n % 10 {
		case 1:
			unit = one
		case 2, 3, 4:
			unit = "адены"
		}
	}
	return fmt.Sprintf("%d %s", n, unit)
}

// TradeHelp.explain, limited to a previously selected private-store item.
// Parse the original question: tradeWords strips minus signs and decimal
// points. A malformed total must not fall through to a product search.
func (v *privateStore) tradeTotal(text string, previous *bartzTradeQuestion) (string, bool) {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(text, " !?.")), " "))
	key = strings.ReplaceAll(key, "ё", "е")
	arg, asked := strings.CutPrefix(key, "сколько за ")
	all := key == "за все" || asked && arg == "все"
	if !all && !asked {
		return "", false
	}
	if previous == nil || previous.item <= 0 {
		return "", true
	}
	var lot goodsLine
	for _, row := range v.lines {
		if row.item == previous.item && (previous.object == 0 || row.object == previous.object && row.enchant == previous.enchant) {
			if lot.item != 0 {
				return "", true
			}
			lot = row
		}
	}
	if lot.qty <= 0 || lot.price <= 0 {
		return "", true
	}
	qty := int64(lot.qty)
	if !all {
		n, err := strconv.ParseUint(arg, 10, 31)
		if err != nil || n == 0 {
			return "", true
		}
		if int64(n) > qty {
			return fmt.Sprintf("В лавке осталось только %d шт.", qty), true
		}
		qty = int64(n)
	}
	// Both operands fit 31 bits. CT0 priceOrder accepts only signed int32 totals.
	total := qty * int64(lot.price)
	if total > math.MaxInt32 {
		return "", true
	}
	action := "Продаю"
	if v.mode == 3 {
		action = "Покупаю"
	}
	return fmt.Sprintf("%s %d шт. по %s, итого %s.", action, qty, tradeMoney(int64(lot.price), "адене"), tradeMoney(total, "адена")), true
}
