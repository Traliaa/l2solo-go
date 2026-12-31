package interlude

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestBartzCounterPrice(t *testing.T) {
	for _, raw := range []string{"предлагаю по -8", "предлагаю по 0", "отдашь по 1.5", "возьмёшь по 1,5", "отдашь по 2147483648", "отдашь по 1 или по 2", "за все 7", "проверить сумму 8", "скидка 50%"} {
		if c, ok := parseStallCounter(raw); ok {
			t.Fatal(raw, c)
		}
	}
	for raw, want := range map[string]stallCounter{"Возьмёшь по 9 аден?": {3, 9}, "уступишь?": {1, 0}, "торг есть?": {}, "Отдашь по 8?": {1, 8}, "предлагаю по 2147483647": {0, math.MaxInt32}} {
		if c, ok := parseStallCounter(raw); !ok || c != want {
			t.Fatal(raw, c)
		}
	}
	for _, tc := range []struct {
		mode            byte
		price, proposed int32
		want            string
	}{
		{1, 100, 89, "Слишком дёшево."}, {1, 100, 90, "Цена близкая"}, {1, 100, 100, "Продаю по 100 аден за штуку. Расчёт"}, {1, 100, 110, "Продаю по 100 аден за штуку. Расчёт"},
		{3, 100, 89, "Покупаю по 100 аден за штуку. Расчёт"}, {3, 100, 100, "Покупаю по 100 аден за штуку. Расчёт"}, {3, 100, 110, "Цена близкая"}, {3, 100, 111, "Слишком дорого."},
		{1, math.MaxInt32, math.MaxInt32 - 1, "Цена близкая"}, {3, math.MaxInt32 - 1, math.MaxInt32, "Цена близкая"},
		{1, 1, 1, "Продаю по 1 адене"}, {3, 2, 2, "Покупаю по 2 адены"},
	} {
		if got := (stallCounter{price: tc.proposed}).reply(tc.mode, tc.price); !strings.Contains(got, tc.want) {
			t.Fatal(tc, got)
		}
	}
}

func TestBartzCounterDialog(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_COUNTER", "1")
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	for _, stock := range []int32{80, 3} {
		w, s, p := tradeTalkWorld(t, stock)
		ask := func(q, want string) {
			t.Helper()
			s.bartzReplyAfter = time.Time{}
			testTradeWhisper(t, w, s, p, time.Now(), q, want)
		}
		ask("почём хилки?", "осталось 10 шт.")
		quote := s.tradeQuestions
		row := s.store.lines[0]
		if stock == 80 {
			ask("Отдашь по 8?", "Слишком дёшево. Продаю по 9 аден")
			ask("Возьмёшь по 9?", "другой тип лавки. Продаю")
		} else {
			ask("Возьмёшь по 9 аден?", "Слишком дорого. Покупаю по 8 аден")
			ask("Отдашь по 8?", "другой тип лавки. Покупаю")
		}
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("торг есть?"))
		if len(p.inbox) != 0 || s.tradeQuestions != quote || s.store.lines[0] != row || p.viewedStore != nil {
			t.Fatal("cooldown or changed terms")
		}
		row.price++
		if err := s.privateRemainder([]goodsLine{row}); err != nil {
			t.Fatal(err)
		}
		ask("торг есть?", "Цена изменилась")
	}
}

func TestBartzCounterScope(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	t.Setenv("L2SOLO_BARTZ_COUNTER", "1")
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	ask := func(at time.Time, player *participant) string {
		t.Helper()
		s.bartzTradeReply(botQuestion{at: at, bot: s.actor, player: player, text: "предлагаю по 9"}, p.actor.id, p.actor.name)
		if len(p.inbox) == 0 {
			return ""
		}
		msg := <-p.inbox
		_, rest := readText(msg[9:], 32)
		text, _ := readText(rest, 105)
		return text
	}
	if ask(now, p.actor) != "" {
		t.Fatal("no quote")
	}
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	offer := s.tradeQuestions[0].offer
	at := offer.until.Add(-5 * time.Second)
	for _, flag := range []string{"COUNTER", "LAST_OFFER"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "")
		if got := ask(at, p.actor); got != "" {
			t.Fatal(flag, got)
		}
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	w.g.server.ID = 2
	if ask(at, p.actor) != "" {
		t.Fatal("other world")
	}
	w.g.server.ID = 1
	if ask(at, &participant{id: p.actor.id, name: p.actor.name}) != "" {
		t.Fatal("other session")
	}
	saved := w.g.defs[1060]
	w.g.defs[1060] = itemDef{slot: 6}
	if ask(at, p.actor) != "" {
		t.Fatal("equipment")
	}
	w.g.defs[1060] = saved
	if got := ask(offer.until.Add(-2*time.Second), p.actor); !strings.Contains(got, "Продаю по 9") {
		t.Fatal(got)
	}
	if got := ask(offer.until, p.actor); !strings.Contains(got, "истёк") {
		t.Fatal(got)
	}
	if s.tradeQuestions[0].offer != offer {
		t.Fatal("changed deadline")
	}
}
