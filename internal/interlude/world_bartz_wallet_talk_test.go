package interlude

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestBartzWalletCoverage(t *testing.T) {
	_, s, _ := tradeTalkWorld(t, 3)
	cash := s.findItem(57)
	for _, tc := range []struct {
		rows  []goodsLine
		funds int32
		want  string
	}{
		{[]goodsLine{{item: 1060, qty: 3, price: 7}, {item: 1835, qty: 3, price: 1}}, 24, "24 адены."},
		{[]goodsLine{{item: 1060, qty: 3, price: 7}}, 50000, "21 адена."},
		{[]goodsLine{{item: 1060, qty: 3, price: 7}}, 20, ""},
		{[]goodsLine{{item: 1060, qty: math.MaxInt32, price: 2}}, math.MaxInt32, ""},
		{[]goodsLine{{item: 1060, qty: math.MaxInt32, price: 1}, {item: 1835, qty: 1, price: 1}}, math.MaxInt32, ""},
		{[]goodsLine{{item: 1060, qty: -1, price: -5}}, 100, ""},
		{[]goodsLine{{item: 1060, qty: 0, price: 5}}, 100, ""},
		{[]goodsLine{{item: 57, qty: 1, price: 1}}, 100, ""},
		{nil, 100, ""},
	} {
		cash.Quantity = tc.funds
		s.store.lines = tc.rows
		got := s.bidCoverage()
		if tc.want == "" {
			if got != "Сейчас не могу подтвердить оплату всех заявок." {
				t.Fatal(got)
			}
		} else if !strings.HasSuffix(got, tc.want) || strings.Contains(got, "50000") {
			t.Fatal(got)
		}
	}
}

func TestBartzWalletDialog(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 3)
	t.Setenv("L2SOLO_BARTZ_WALLET_TALK", "1")
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	old := s.tradeQuestions
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, now, "Хватает ли у тебя денег?", "Сумма заявок — 80 аден.")
	until := s.walletTalk.listeners[0].until
	start := until.Add(-90 * time.Second)
	ask := func(at time.Time) {
		s.bartzTradeReply(botQuestion{at: at, bot: s.actor, player: p.actor, text: "А сейчас?"}, p.actor.id, p.actor.name)
	}
	ask(start.Add(1499 * time.Millisecond))
	if len(p.inbox) != 0 || s.tradeQuestions != old {
		t.Fatal("cooldown or changed quote")
	}
	row := s.store.lines[0]
	row.qty = 6
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, now, "А сейчас?", "Сумма заявок — 48 аден.")
	if s.walletTalk.listeners[0].until != until || s.tradeQuestions != old {
		t.Fatal("extended wallet or changed quote")
	}
	s.walletTalk.listeners[0].player = &participant{id: p.actor.id, name: p.actor.name}
	ask(start.Add(time.Minute))
	if len(p.inbox) != 0 {
		t.Fatal("session changed")
	}
	s.walletTalk.listeners[0] = walletListener{p.actor, until}
	ask(until.Add(-2 * time.Second))
	if len(p.inbox) != 1 {
		t.Fatal("missing followup")
	}
	<-p.inbox
	ask(until)
	if len(p.inbox) != 0 {
		t.Fatal("expired followup")
	}
	if err := s.closePrivate(); err != nil || s.walletTalk != nil {
		t.Fatal("wallet after close", err)
	}
}

func TestBartzWalletLimits(t *testing.T) {
	_, s, p := tradeTalkWorld(t, 3)
	const question = "Сколько адены на скупку?"
	hear := func(channel int32, q string) {
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, channel).text(p.actor.name).text(q))
	}
	t.Setenv("L2SOLO_BARTZ_WALLET_TALK", "")
	hear(2, question)
	t.Setenv("L2SOLO_BARTZ_WALLET_TALK", "1")
	s.game.server.ID = 2
	hear(2, question)
	s.game.server.ID = 1
	hear(0, s.actor.name+", "+question)
	for _, q := range []string{"а сейчас?", "сколько у меня денег", "сколько адены в казне", "сколько за штуку", "сколько адены за час", "сколько денег на складе", "сколько адены у клана"} {
		hear(2, q)
	}
	if s.walletTalk != nil || len(p.inbox) != 0 {
		t.Fatal("unrelated question")
	}
	for len(p.inbox) < cap(p.inbox) {
		p.inbox <- packet{37}
	}
	hear(2, question)
	if s.walletTalk != nil || !s.bartzReplyAfter.IsZero() {
		t.Fatal("undelivered answer")
	}
	_, s, p = tradeTalkWorld(t, 80)
	hear(2, question)
	if s.walletTalk != nil || len(p.inbox) != 0 {
		t.Fatal("sale store")
	}
}
