package interlude

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestBartzMarketLinkParse(t *testing.T) {
	for _, raw := range []string{"ссылка на 0", "ссылка на 2147483648"} {
		if obj, name := parseMarketLink(raw); obj != 0 || name != "" {
			t.Fatal(raw, obj, name)
		}
	}
	for _, raw := range []string{"(лот -1)", "(лот +1)", "(лот 0)", "(лот 1.5)", "(лот 2147483648)", "(лот 12345678901)", "(лот 1) (лот 2)", "(лот 1) товар", "лот 123", "\bType=1 ID=123\b", "(лот 1)\t", "ссылка на -1", "ссылка на 1.2", "ссылка на хилки\n"} {
		if obj, name := parseMarketLink(raw); obj != 0 || name != "" {
			t.Fatal(raw, obj, name)
		}
	}
	if obj, name := parseMarketLink("Цена (ЛОТ 2147483647)?"); obj != math.MaxInt32 || name != "" {
		t.Fatal(obj, name)
	}
}

func TestBartzMarketLinkDialog(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	for _, flag := range []string{"MARKET_LINK", "LAST_OFFER", "TOTALS", "GEAR_TALK"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	ask := func(q, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, time.Now(), q, want)
	}
	ask("почём хилки?", "осталось 10 шт.")
	old := s.tradeQuestions
	ask("Ссылка на хилки?", "зелье здоровья (лот 25), 10 шт. по 9 аден.")
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("(лот 25)"))
	if len(p.inbox) > 0 {
		t.Fatal("cooldown")
	}
	ask("ссылка на 1060", "(лот 25)")
	row := s.store.lines[0]
	row.qty, row.price = 6, 8
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	ask("цена (лот 25)", "(лот 25), 6 шт. по 8 аден.")
	if old != s.tradeQuestions || p.viewedStore != nil || s.walletTalk != nil {
		t.Fatal("changed quote or started order")
	}
	s.findItem(1060).ObjectID = 42
	row.object = 42
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	if s.marketLinkAnswer(25, "") != "" || s.marketLinkAnswer(1060, "") != "" || s.marketLinkAnswer(0, "42") != "" || s.marketLinkAnswer(42, "") == "" {
		t.Fatal("object substitution")
	}
}

func TestBartzMarketLinkSafety(t *testing.T) {
	w, s, _ := tradeTalkWorld(t, 80)
	h := s.findItem(1060)
	good := *h
	for _, bad := range []func(*held){
		func(v *held) { v.CharacterID++ }, func(v *held) { v.EnchantLevel = 1 }, func(v *held) { v.Quantity = 9 },
		func(v *held) { v.ItemID = 57 }, func(v *held) { v.EquippedSlot = 8 }, func(v *held) { v.def.noTrade = true },
		func(v *held) { v.def.category = 3 }, func(v *held) { v.def.stackable = false },
	} {
		bad(h)
		if got := s.marketLinkAnswer(25, ""); got != "" {
			t.Fatal(got)
		}
		*h = good
	}
	d := w.g.defs[1060]
	d.marketName = strings.Repeat("𐐀", 24)
	w.g.defs[1060] = d
	line := s.marketLinkText(goodsLine{item: 1060, object: math.MaxInt32, qty: math.MaxInt32, price: math.MaxInt32})
	if len(utf16.Encode([]rune(line))) > 105 || !strings.Contains(line, "ID 1060 (лот 2147483647)") {
		t.Fatal(line)
	}
	d.marketName = "Potion Red"
	w.g.defs[1060] = d
	d.marketName = "Potion Blue"
	w.g.defs[1061] = d
	s.bags[s.actor.id] = append(s.bag(), peerPiece(s, 1061, 27, 10))
	s.store.lines = append(s.store.lines, goodsLine{object: 27, item: 1061, qty: 10, price: 7}, goodsLine{object: 26, item: 57, qty: 1, price: 2})
	if !strings.Contains(s.marketLinkAnswer(0, "potion"), "Уточни ID") || s.marketLinkAnswer(26, "") != "" {
		t.Fatal("ambiguous or adena")
	}
}

func TestBartzMarketLinkIsolation(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	ignore := func(q string) {
		t.Helper()
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text(q))
		if len(p.inbox) > 0 || !s.bartzReplyAfter.IsZero() {
			t.Fatal("unexpected reply", q)
		}
	}
	t.Setenv("L2SOLO_BARTZ_MARKET_LINK", "")
	ignore("(лот 25)")
	t.Setenv("L2SOLO_BARTZ_MARKET_LINK", "1")
	w.g.server.ID = 2
	ignore("(лот 25)")
	w.g.server.ID = 1
	ignore("(лот 1060)")
	ignore("(лот 25.0)")
	ignore("\bType=1 ID=25\b")
	if err := s.closePrivate(); err != nil {
		t.Fatal(err)
	}
	ignore("(лот 25)")
	_, s, p = tradeTalkWorld(t, 3)
	ignore("ссылка на хилки")
}
