package interlude

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Bound conversational context to the current store. Closing clears the
// entire retailState. Only LAST_OFFER retains a short-lived quote.
type bartzTradeQuestion struct {
	player          *participant
	item            int32
	until           time.Time
	object, enchant int32
	offer           bartzLastOffer
}

func (s *play) bartzTradeTalkEnabled() bool {
	return s.store != nil && s.store.requests != nil && s.game.bartzChatEnabled() &&
		bartzStallsEnabled(s.game) && os.Getenv("L2SOLO_BARTZ_TRADETALK") == "1"
}

func tradeWords(text string) string {
	text = strings.ReplaceAll(strings.ToLower(text), "ё", "е")
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

func (s *play) tradeLabel(id int32) string {
	name := []rune(tradeWords(s.game.defs[id].marketName))
	if len(name) > 0 && len(name) <= 24 {
		return string(name)
	}
	if s.gearTalkEnabled() {
		if label := shortShotLabel(s.game.defs[id]); label != "" {
			return label
		}
	}
	if id == 1060 {
		return "зелье здоровья"
	}
	return fmt.Sprintf("товар %d", id)
}

func (s *play) tradeMatch(l goodsLine, key string) bool {
	if s.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_MARKET_WORDS") == "1" {
		if match, known := marketWordMatch(key, l.item, s.game.defs[l.item]); known {
			return match
		}
	}
	if key == strconv.Itoa(int(l.item)) || key == s.tradeLabel(l.item) {
		return true
	}
	if l.item == 1060 {
		switch key {
		case "хилки", "хилка", "хилок", "банки хп", "банки hp", "зелья", "зелье здоровья", "зелья здоровья", "lesser healing potion":
			return true
		}
	}
	switch key {
	case "соски", "сосок", "заряды", "шоты":
		return s.game.defs[l.item].shot() != 0
	case "сс", "ss", "soulshot":
		return s.game.defs[l.item].shot() == 1
	case "спиритшоты", "спиритшот", "spiritshot":
		return s.game.defs[l.item].shot() == 2
	}
	name := tradeWords(s.game.defs[l.item].marketName)
	return len([]rune(key)) >= 3 && strings.Contains(" "+name+" ", " "+key+" ")
}

// Only informational questions. No order, reservation, price negotiation
// or movement can be initiated by this parser.
func (s *play) tradeAnswer(key string, previous *bartzTradeQuestion) (string, int32) {
	switch key {
	case "отмена", "отбой", "стоп", "хватит", "не надо":
		if previous != nil {
			return "Ок, отбой.", -1
		}
		return "", 0
	case "где", "где именно", "куда подойти", "где ты", "ты где", "где сидишь", "где стоишь", "координаты", "где лавка", "как тебя найти":
		if previous == nil && key != "где лавка" {
			return "", 0
		}
		p := position(s.selected)
		return fmt.Sprintf("Площадь Гирана, X %d Y %d Z %d.", p.x, p.y, p.z), 0
	case "что продаешь", "что покупаешь", "что скупаешь", "что в продаже", "что есть", "ассортимент", "что в лавке":
		key = ""
	case "почем", "цена", "сколько осталось", "сколько штук", "сколько стоит":
		if previous == nil {
			return "", 0
		}
		key = strconv.Itoa(int(previous.item))
	default:
		for _, prefix := range []string{"сколько стоит ", "сколько осталось ", "сколько ", "почем ", "цена ", "есть ", "продаешь ", "покупаешь ", "скупаешь "} {
			if strings.HasPrefix(key, prefix) {
				key = strings.TrimPrefix(key, prefix)
				break
			}
		}
		key = strings.TrimSuffix(key, " есть")
	}
	action := "Продаю"
	if s.store.mode == 3 {
		action = "Покупаю"
	}
	var match goodsLine
	for _, l := range s.store.lines {
		if key != "" && !s.tradeMatch(l, key) {
			continue
		}
		if match.item != 0 {
			return fmt.Sprintf("%s %s, %s. Уточни название или ID.", action, s.tradeLabel(match.item), s.tradeLabel(l.item)), -1
		}
		match = l
	}
	if match.item == 0 || match.price <= 0 || match.qty <= 0 {
		return "", 0
	}
	return fmt.Sprintf("%s %s, осталось %d шт. по %d аден за штуку.", action, s.tradeLabel(match.item), match.qty, match.price), match.item
}

func (s *play) bartzTradeReply(q botQuestion, id int32, sender string) bool {
	if q.bot != s.actor || q.group != nil || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() ||
		!s.actor.mapBot || !s.sitting || s.store.mode != 1 && s.store.mode != 3 || !s.shopIdle() || s.actor.match.Load() != nil {
		return false
	}
	look := s.actor.view.Load()
	if look == nil || look.dead || look.store != s.store || look.point != position(s.selected) || !giranCenter(look.point) {
		return false
	}
	key := tradeWords(q.text)
	if key == "" {
		return false
	}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat[s.actor] == nil || !s.actor.worldHunter || s.actor.here.Load() == nil {
		return true
	}
	var player *participant
	for a := range g.chat {
		if a.id == id && a.name == sender && a != s.actor && !a.mapBot && a.here.Load() != nil {
			player = a
			break
		}
	}
	if player == nil || q.player != nil && player != q.player {
		return true
	}
	if d := s.bazaar.neighbours; d != nil && d.preferenceLocked(s, player, key, q.at) {
		return true
	}
	if s.tradeWaitReplyLocked(player, look, key, q.at) || s.walletReplyLocked(player, key, q.at) ||
		s.marketLinkReplyLocked(player, q.text, q.at) {
		return true
	}
	var old *bartzTradeQuestion
	for i := range s.tradeQuestions {
		v := &s.tradeQuestions[i]
		if !q.at.Before(v.until) {
			*v = bartzTradeQuestion{}
		}
		if v.player == player {
			old = v
		}
	}
	var line string
	var selected goodsLine
	var handled bool
	if desk := s.bazaar.meet; desk != nil && desk.replyLocked(s, player, old, q) {
		return true
	}
	offers := g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_LAST_OFFER") == "1"
	if offers && old != nil {
		yes, cancel := lastOfferIntent(key)
		if cancel {
			line, selected.item, handled = "Ок, отбой.", -1, true
		} else if yes {
			var valid bool
			line, valid = s.confirmOffer(old.offer, q.at)
			if !valid {
				old.offer = bartzLastOffer{}
			}
			handled = true
		}
	}
	if !handled && offers && s.store.mode == 1 && os.Getenv("L2SOLO_BARTZ_PEER_BALANCE") == "1" {
		if amount, ok := peerBalanceAmount(q.text); ok {
			if v := player.view.Load(); old == nil || player.worldHunter || v == nil || v.dead {
				return true
			}
			line = s.peerBalanceAnswer(old.offer, amount, q.at)
			if line == "" {
				return true
			}
			handled = true
		}
	}
	if !handled && offers && os.Getenv("L2SOLO_BARTZ_COUNTER") == "1" {
		if counter, ok := parseStallCounter(q.text); ok {
			if v := player.view.Load(); old == nil || player.worldHunter || v == nil || v.dead {
				return true
			}
			line = s.counterAnswer(old.offer, counter, q.at)
			if line == "" {
				return true
			}
			handled = true
		}
	}
	total := false
	if !handled && g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_TOTALS") == "1" {
		line, handled = s.store.tradeTotal(q.text, old)
		total = handled
		if handled && old != nil && old.object > 0 && !s.selectedGearAvailable(old) {
			return true
		}
	}
	if !handled && s.gearTalkEnabled() {
		line, selected, handled = s.gearAnswer(q.text, key, old)
	}
	if !handled {
		line, selected.item = s.tradeAnswer(key, old)
	}
	item := selected.item
	if line == "" {
		return false
	}
	if item < 0 && old != nil {
		*old = bartzTradeQuestion{}
	}
	if q.at.Before(s.bartzReplyAfter) {
		return true
	}
	if g.partySend(player, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
		if item > 0 && (old == nil || old.item != item || old.object != selected.object || old.enchant != selected.enchant) {
			if old != nil {
				*old = bartzTradeQuestion{}
			}
			copy(s.tradeQuestions[1:], s.tradeQuestions[:])
			s.tradeQuestions[0] = bartzTradeQuestion{player: player, item: item, until: q.at.Add(150 * time.Second), object: selected.object, enchant: selected.enchant}
			old = &s.tradeQuestions[0]
		}
		if (offers || s.bazaar.meet != nil) && old != nil && (item > 0 || total) {
			s.rememberOffer(old, key, total, q.at)
		}
	}
	return true
}
