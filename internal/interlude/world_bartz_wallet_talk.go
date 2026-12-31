package interlude

import (
	"math"
	"os"
	"regexp"
	"time"
)

// WalletTalk.explicit, bare and clarify. Match whole questions so an
// amount, price, warehouse or someone else's balance is never confused
// with the funding of this store's outstanding bids.
const walletCurrency = `(?:аден(?:а|ы|у|е|ой|ка|ки|ок|ку|очк[аи])?|адн|денег|деньги|бабок|бабла|лавэ|лаве|кэша)`

var walletExplicit = regexp.MustCompile(`^(?:а )?(?:сколько|скоко|скока|скок|сколко|хватает ли|хватит ли|есть ли|много ли)(?: у тебя| у тя)?(?: сейчас| осталось)? ` + walletCurrency + `(?: у тебя| у тя)?(?: на скупку| на закупку)?$`)
var walletFollow = regexp.MustCompile(`^(?:а |ну )?(?:(?:сейчас|щас|теперь)(?: сколько)?|(?:сколько|скок)(?: сейчас| щас| теперь)?|(?:про |именно )?` + walletCurrency + `)$`)

type walletListener struct {
	player *participant
	until  time.Time
}

type bartzWalletTalk struct {
	inbox     chan goodsRequest
	listeners [8]walletListener
}

func (s *play) bidCoverage() string {
	const unavailable = "Сейчас не могу подтвердить оплату всех заявок."
	var due int64
	for _, l := range s.store.lines {
		if l.item <= 0 || l.item == 57 || l.price <= 0 || l.qty <= 0 {
			return unavailable
		}
		amount := int64(l.qty) * int64(l.price)
		if amount > math.MaxInt32-due {
			return unavailable
		}
		due += amount
	}
	if due == 0 || due > int64(s.count(57)) {
		return unavailable
	}
	return "На все заявки скупки хватает денег. Сумма заявок — " + tradeMoney(due, "адена") + "."
}

// The caller verified both chat sessions under Game.mu. Store neither
// balances nor player text. The original conversation deadline cannot
// be extended by follow-ups or by repeating the same question.
func (s *play) walletReplyLocked(player *participant, key string, now time.Time) bool {
	if s.store.mode != 3 || s.game.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_WALLET_TALK") != "1" {
		return false
	}
	explicit := walletExplicit.MatchString(key)
	if !explicit && !walletFollow.MatchString(key) {
		return false
	}
	context := s.walletTalk
	if context != nil && context.inbox != s.store.requests {
		s.walletTalk = nil
		context = nil
	}
	known := false
	if context != nil {
		for i, v := range context.listeners {
			if !now.Before(v.until) || s.game.chat[v.player] == nil {
				context.listeners[i] = walletListener{}
			} else if v.player == player {
				known = true
			}
		}
	}
	if !known && !explicit {
		return false
	}
	v := player.view.Load()
	if v == nil || v.dead || player.worldHunter || now.Before(s.bartzReplyAfter) {
		return true
	}
	msg := packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text("[Бот] " + s.bidCoverage())
	if s.game.partySend(player, msg) {
		s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
		if !known {
			if context == nil {
				context = &bartzWalletTalk{inbox: s.store.requests}
				s.walletTalk = context
			}
			copy(context.listeners[1:], context.listeners[:])
			context.listeners[0] = walletListener{player, now.Add(90 * time.Second)}
		}
	}
	return true
}
