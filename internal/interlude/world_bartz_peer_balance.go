package interlude

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PeerAds.money and mismatch. CT0 settles through the store window.
// Compare only the amount typed by the customer, never a live wallet.
var peerBalanceQuestion = regexp.MustCompile(`^(?:хватит|проверить сумму) +([0-9]{1,10})(?: +аден[аыу]?)?\??$`)

func peerBalanceAmount(raw string) (int64, bool) {
	m := peerBalanceQuestion.FindStringSubmatch(strings.ToLower(strings.TrimSpace(raw)))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseUint(m[1], 10, 31)
	return int64(n), err == nil
}

func (s *play) peerBalanceAnswer(offer bartzLastOffer, offered int64, now time.Time) string {
	// A valid LastOffer has a positive signed CT0 total. Reuse its current
	// price, quantity and ownership checks, without extending its deadline.
	if explanation, valid := s.confirmOffer(offer, now); !valid {
		return explanation
	}
	due := int64(offer.row.price) * int64(offer.row.qty)
	total := tradeMoney(due, "адена")
	switch {
	case offered < due:
		missing := due - offered
		unit := "аден"
		if missing%10 == 1 && missing%100 != 11 {
			unit = "адены"
		}
		return fmt.Sprintf("Не хватает %d %s. Стоимость — %s.", missing, unit, total)
	case offered > due:
		return fmt.Sprintf("Сумма больше на %s. Стоимость — %s.", tradeMoney(offered-due, "адену"), total)
	default:
		return fmt.Sprintf("Сумма верна — %s. Оплата через лавку.", total)
	}
}
