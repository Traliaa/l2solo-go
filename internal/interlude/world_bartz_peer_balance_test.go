package interlude

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestBartzPeerBalanceAmount(t *testing.T) {
	for raw, want := range map[string]int64{"Хватит 0 аден?": 0, "проверить сумму 90": 90, "Хватит 2147483647?": math.MaxInt32, "хватит 1 адены": 1} {
		if n, ok := peerBalanceAmount(raw); !ok || n != want {
			t.Fatal(raw, n, ok)
		}
	}
	for _, raw := range []string{"хватит", "хватит ли денег", "хватит -1", "хватит +1", "хватит 1.5", "хватит 1,5", "хватит 90 91", "хватит 9 за штуку", "хватит 2147483648", "проверить сумму 42949672960", "предлагаю 9", "да", "отбой"} {
		if n, ok := peerBalanceAmount(raw); ok {
			t.Fatal(raw, n)
		}
	}
}

func TestBartzPeerBalancePartial(t *testing.T) {
	for _, flag := range []string{"TOTALS", "LAST_OFFER", "PEER_BALANCE"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	ask := func(q, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, q, want)
	}
	ask("почём хилки?", "осталось 10 шт.")
	ask("сколько за 3?", "итого 27 аден")
	quote := s.tradeQuestions
	ask("хватит 26 аден?", "Не хватает 1 адены. Стоимость — 27 аден.")
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("проверить сумму 27"))
	if len(p.inbox) > 0 {
		t.Fatal("cooldown")
	}
	ask("проверить сумму 27", "Сумма верна — 27 аден. Оплата через лавку.")
	if s.tradeQuestions != quote || p.viewedStore != nil || s.walletTalk != nil {
		t.Fatal("changed terms")
	}
	check := func(amount int64, want string) {
		t.Helper()
		if got := s.peerBalanceAnswer(quote[0].offer, amount, now); !strings.Contains(got, want) {
			t.Fatal(got, want)
		}
	}
	check(0, "Не хватает 27 аден.")
	check(16, "Не хватает 11 аден.")
	check(28, "больше на 1 адену.")
	check(29, "больше на 2 адены.")
	check(math.MaxInt32, "больше на 2147483620 аден.")
	row := s.store.lines[0]
	update := func() {
		t.Helper()
		if err := s.privateRemainder([]goodsLine{row}); err != nil {
			t.Fatal(err)
		}
	}
	row.qty = 4
	update()
	check(27, "Сумма верна")
	row.qty = 2
	update()
	check(27, "Осталось только 2 шт.")
	row.price++
	update()
	check(27, "Цена изменилась")
	row.object++
	update()
	check(27, "Лот изменился")
}

func TestBartzPeerBalanceIsolation(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	t.Setenv("L2SOLO_BARTZ_PEER_BALANCE", "1")
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	ask := func(at time.Time, player *participant) string {
		t.Helper()
		s.bartzTradeReply(botQuestion{at: at, bot: s.actor, player: player, text: "хватит 90?"}, p.actor.id, p.actor.name)
		if len(p.inbox) == 0 {
			return ""
		}
		msg := <-p.inbox
		_, rest := readText(msg[9:], 32)
		text, _ := readText(rest, 105)
		return text
	}
	if ask(now, p.actor) != "" {
		t.Fatal("missing quote")
	}
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	old := s.tradeQuestions[0]
	deadline := old.offer.until
	at := deadline.Add(-5 * time.Second)
	for _, flag := range []string{"PEER_BALANCE", "LAST_OFFER"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "")
		if got := ask(at, p.actor); got != "" {
			t.Fatal(flag, got)
		}
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
	w.g.server.ID = 2
	if ask(at, p.actor) != "" {
		t.Fatal("wrong world")
	}
	w.g.server.ID = 1
	if ask(at, &participant{id: p.actor.id, name: p.actor.name}) != "" {
		t.Fatal("wrong session")
	}
	s.tradeQuestions[0].offer.inbox = make(chan goodsRequest)
	if ask(at, p.actor) != "" {
		t.Fatal("other stall")
	}
	s.tradeQuestions[0] = old
	if got := ask(deadline.Add(-2*time.Second), p.actor); !strings.Contains(got, "Сумма верна") {
		t.Fatal(got)
	}
	if got := ask(deadline, p.actor); !strings.Contains(got, "истёк") {
		t.Fatal(got)
	}
	if err := s.closePrivate(); err != nil || s.tradeQuestions[0].player != nil {
		t.Fatal("closing", err)
	}
	w, s, p = tradeTalkWorld(t, 3)
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	if ask(at, p.actor) != "" {
		t.Fatal("bid store")
	}
}
