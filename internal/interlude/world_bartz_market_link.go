package interlude

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// MarketLink.OID and stack. CT0 receives copyable plain text, never HF
// client markup. Parse the original input before stripping punctuation.
var marketLinkRef = regexp.MustCompile(`^(?:цена )?\(лот ([1-9][0-9]{0,9})\)[?!]?$`)
var marketLinkName = regexp.MustCompile(`^ссылка на ([\p{L}\p{N}]+(?: +[\p{L}\p{N}]+)*)[?!]?$`)

func parseMarketLink(raw string) (object int32, name string) {
	if strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return 0, ""
	}
	raw = strings.ToLower(strings.TrimSpace(raw))
	if m := marketLinkRef.FindStringSubmatch(raw); m != nil {
		id, err := strconv.ParseUint(m[1], 10, 31)
		if err == nil {
			return int32(id), ""
		}
	}
	if m := marketLinkName.FindStringSubmatch(raw); m != nil {
		if strings.Trim(m[1], "0123456789") == "" {
			if id, err := strconv.ParseUint(m[1], 10, 31); err != nil || id == 0 {
				return 0, ""
			}
		}
		return 0, tradeWords(m[1])
	}
	return 0, ""
}

func (s *play) marketLinkText(row goodsLine) string {
	format := func(label string) string {
		return fmt.Sprintf("[Бот] %s (лот %d), %d шт. по %s.", label, row.object, row.qty, tradeMoney(int64(row.price), "адене"))
	}
	label := s.tradeLabel(row.item)
	line := format(label)
	if len(utf16.Encode([]rune(line))) > 105 || len([]rune(tradeWords(s.game.defs[row.item].marketName))) > 24 {
		return format(fmt.Sprintf("ID %d", row.item))
	}
	return line
}

func (s *play) marketLinkAnswer(object int32, name string) string {
	var match goodsLine
	template, parseErr := strconv.ParseUint(name, 10, 31)
	for _, row := range s.store.lines {
		def := s.game.defs[row.item]
		if row.item <= 0 || row.item == 57 || row.object <= 0 || row.qty <= 0 || row.price <= 0 || row.enchant != 0 || !def.stackable || def.noTrade || def.category == 3 {
			continue
		}
		switch {
		case object != 0:
			if row.object != object {
				continue
			}
		case parseErr == nil:
			if int32(template) != row.item {
				continue
			}
		default:
			if name == "" || !s.tradeMatch(row, name) {
				continue
			}
		}
		h := s.marketItem(row.object, row.qty, 0)
		if h == nil || h.CharacterID != s.actor.id || h.ItemID != row.item || h.EnchantLevel != 0 || !h.def.stackable {
			continue
		}
		if match.object != 0 {
			return "[Бот] Подходит несколько стопок. Уточни ID предмета."
		}
		match = row
	}
	if match.object == 0 {
		return ""
	}
	return s.marketLinkText(match)
}

// The caller checked the current store and both sessions under Game.mu.
// A link is a lookup only. Do not select or refresh a previous quote.
func (s *play) marketLinkReplyLocked(player *participant, raw string, now time.Time) bool {
	if s.store.mode != 1 || s.game.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_MARKET_LINK") != "1" {
		return false
	}
	object, name := parseMarketLink(raw)
	if object == 0 && name == "" {
		return false
	}
	if v := player.view.Load(); v == nil || v.dead || player.worldHunter || now.Before(s.bartzReplyAfter) {
		return true
	}
	line := s.marketLinkAnswer(object, name)
	if line != "" && s.game.partySend(player, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text(line)) {
		s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
	}
	return true
}
