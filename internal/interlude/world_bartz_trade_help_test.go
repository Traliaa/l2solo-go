package interlude

import (
	"math"
	"testing"
	"time"
)

func TestBartzTradeTotals(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	ask := func(question, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, question, want)
		if p.viewedStore != nil {
			t.Fatal("opened store by whisper")
		}
	}
	ask("почём хилки?", "осталось 10 шт.")
	dialogue := s.tradeQuestions[0]
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("за всё"))
	if len(p.inbox) > 0 {
		t.Fatal("bypassed reply cooldown")
	}
	ask("ЗА  ВСЁ?!", "Продаю 10 шт. по 9 аден, итого 90 аден.")
	ask("сколько за 3?", "3 шт. по 9 аден, итого 27 аден.")
	row := s.store.lines[0]
	row.price, row.qty = 21, 3
	if err := s.privateRemainder([]goodsLine{{item: 91, qty: 5, price: 8}, row}); err != nil {
		t.Fatal(err)
	}
	ask("сколько за 3?", "3 шт. по 21 адене, итого 63 адены.")
	if s.tradeQuestions[0] != dialogue {
		t.Fatal("total changed context")
	}
	w, s, p = tradeTalkWorld(t, 3)
	ask("что покупаешь?", "Покупаю")
	ask("за все", "Покупаю 10 шт. по 8 аден, итого 80 аден.")
	row = s.store.lines[0]
	row.qty = 3
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	ask("сколько за 4?", "осталось только 3 шт.")
	ask("сколько за всё?", "итого 24 адены.")
}

func TestBartzTradeTotalsIsolation(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	w, s, p := tradeTalkWorld(t, 80)
	ignore := func(channel int32, text string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, channel).text(p.actor.name).text(text))
		if len(p.inbox) != 0 || !s.bartzReplyAfter.IsZero() {
			t.Fatal("unexpected reply", text)
		}
	}
	ignore(2, "за всё")
	testTradeWhisper(t, w, s, p, time.Now(), "хилки есть?", "осталось 10 шт.")
	session := s.tradeQuestions[0]
	ignore(0, s.actor.name+", за всё?")
	t.Setenv("L2SOLO_BARTZ_TOTALS", "")
	ignore(2, "сколько за 3")
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	w.g.server.ID = 2
	ignore(2, "за всё")
	w.g.server.ID = 1
	s.tradeQuestions[0].player = &participant{id: p.actor.id, name: p.actor.name}
	ignore(2, "за всё")
	s.tradeQuestions[0] = session
	s.tradeQuestions[0].until = time.Now()
	ignore(2, "за всё")
	s.tradeQuestions[0] = session
	if err := s.closePrivate(); err != nil {
		t.Fatal(err)
	}
	ignore(2, "сколько за 3")
}

func TestBartzTradeTotalsBounds(t *testing.T) {
	q := &bartzTradeQuestion{item: 1060}
	row := goodsLine{item: 1060, price: 1, qty: math.MaxInt32}
	v := &privateStore{mode: 1, lines: []goodsLine{row}}
	if got, ok := v.tradeTotal("сколько за 2147483647", q); !ok || got != "Продаю 2147483647 шт. по 1 адене, итого 2147483647 аден." {
		t.Fatal(got)
	}
	for _, bad := range []string{"0", "-1", "−2", "+3", "1,5", "2.5", "3e2", "3 4", "5шт", "2147483648", "18446744073709551616"} {
		if line, ok := v.tradeTotal("сколько за "+bad+"?", q); !ok || line != "" {
			t.Fatal("invalid amount", bad, line)
		}
	}
	for _, lines := range [][]goodsLine{nil, {row, row}, {{item: 91, price: 4, qty: 5}}, {{item: 1060, qty: 1}}, {{item: 1060, price: 10}}, {{item: 1060, qty: math.MaxInt32, price: math.MaxInt32}}} {
		v.lines = lines
		if line, ok := v.tradeTotal("за всё", q); !ok || line != "" {
			t.Fatal("invalid lot", lines, line)
		}
	}
}

func TestBartzTradeMoney(t *testing.T) {
	for n, want := range map[int64]string{1: "1 адена", 2: "2 адены", 4: "4 адены", 5: "5 аден", 11: "11 аден", 12: "12 аден", 14: "14 аден", 21: "21 адена", 102: "102 адены", 111: "111 аден", 114: "114 аден"} {
		if got := tradeMoney(n, "адена"); got != want {
			t.Fatal(got, want)
		}
	}
}
