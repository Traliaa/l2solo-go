package interlude

import (
	"strings"
	"testing"
	"time"
)

func testTradeWhisper(t *testing.T, w *worldTrio, s, p *play, now time.Time, question, want string) {
	t.Helper()
	menu, cash, stock := s.store, s.count(57), s.count(1060)
	if err := p.say(packet{}.text(question).ints(2).text(s.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	if s.store != menu || cash != s.count(57) || stock != s.count(1060) || w.peerTrade.pending != nil {
		t.Fatal("trade mutated via chat")
	}
	for len(p.inbox) > 0 {
		msg := <-p.inbox
		if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(s.actor.id) {
			continue
		}
		name, rest := readText(msg[9:], 32)
		text, tail := readText(rest, 105)
		if le.Uint32(msg[5:]) != 2 || tail == nil || name != s.actor.name || !strings.HasPrefix(text, "[Бот] ") || !strings.Contains(text, want) {
			t.Fatal("unexpected whisper", name, text)
		}
		t.Log("CT0 private stall reply", text)
		return
	}
	t.Fatal("no trade whisper", question, want, s.store, len(s.inbox))
}

func tradeTalkWorld(t *testing.T, stock int32) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, p := stallWorld(t, stock)
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_TRADETALK", "1")
	t.Setenv("L2SOLO_BARTZ_TALK", "1")
	s.joinChat()
	if err := w.market(time.Now()); err != nil || s.store == nil {
		t.Fatal(err)
	}
	return w, s, p
}

func TestBartzTradeTalk(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "   ПоЧЁМ  Хилки?!", "Продаю зелье здоровья, осталось 10 шт. по 9 аден")
	until := s.tradeQuestions[0].until
	if until.Sub(s.bartzReplyAfter) != 150*time.Second-1500*time.Millisecond {
		t.Fatal("dialogue window", until)
	}
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("где"))
	if len(p.inbox) != 0 {
		t.Fatal("cooldown")
	}
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, now, "где ты?", "Площадь Гирана, X 82000 Y 148600 Z -3464")
	row := s.store.lines[0]
	row.price, row.qty = 8, 6
	if err := s.privateRemainder([]goodsLine{row}); err != nil {
		t.Fatal(err)
	}
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, now, "цена?", "осталось 6 шт. по 8 аден")
	if s.tradeQuestions[0].until != until {
		t.Fatal("follow-up extended original dialogue")
	}
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, now, "отмена", "отбой")
	if s.tradeQuestions[0].player != nil {
		t.Fatal("cancellation")
	}
	w, s, p = tradeTalkWorld(t, 3)
	testTradeWhisper(t, w, s, p, now, "что покупаешь?", "Покупаю зелье здоровья, осталось 10 шт. по 8 аден")
	if err := s.closePrivate(); err != nil || s.tradeQuestions[0].player != nil {
		t.Fatal("closed store", err)
	}
}

func TestBartzTradeTalkIsolation(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	now := time.Now()
	hear := func(id, channel int32, name, text string) {
		s.hearQuestion(packet{0x4a}.ints(id, channel).text(name).text(text))
		if len(p.inbox) != 0 || s.tradeQuestions[0].player != nil {
			t.Fatal("private context escaped", id, channel, name, text)
		}
	}
	hear(p.actor.id, 0, p.actor.name, s.actor.name+", цена хилки")
	hear(p.actor.id, 2, "Fake", "цена хилки")
	hear(9999, 2, p.actor.name, "цена хилки")
	hear(p.actor.id, 2, p.actor.name, "купи 10 хилок")
	hear(p.actor.id, 2, p.actor.name, "где")
	p.actor.mapBot = true
	hear(p.actor.id, 2, p.actor.name, "цена хилки")
	p.actor.mapBot = false
	s.qaPilot = true
	hear(p.actor.id, 2, p.actor.name, "цена хилки")
	s.qaPilot = false
	t.Setenv("L2SOLO_BARTZ_TRADETALK", "")
	hear(p.actor.id, 2, p.actor.name, "цена хилки")
	t.Setenv("L2SOLO_BARTZ_TRADETALK", "1")
	w.g.server.ID = 2
	hear(p.actor.id, 2, p.actor.name, "цена хилки")
	w.g.server.ID = 1
	s.tradeQuestions[0] = bartzTradeQuestion{player: p.actor, item: 1060, until: now}
	hear(p.actor.id, 2, p.actor.name, "где")
	old := &participant{id: p.actor.id, name: p.actor.name}
	s.tradeQuestions[0] = bartzTradeQuestion{player: old, item: 1060, until: now.Add(time.Minute)}
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("где"))
	if len(p.inbox) > 0 {
		t.Fatal("reused session")
	}
}

func TestBartzTradeTalkAmbiguous(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	w.g.defs[91] = itemDef{marketName: "Iron Helmet"}
	w.g.defs[92] = itemDef{marketName: "Steel Helmet"}
	if err := s.privateRemainder([]goodsLine{{item: 91, qty: 1, price: 20}, {item: 92, qty: 1, price: 25}}); err != nil {
		t.Fatal(err)
	}
	testTradeWhisper(t, w, s, p, time.Now(), "цена helmet", "Уточни название")
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, time.Now(), "цена STEEL-Helmet", "steel helmet, осталось 1 шт. по 25 аден")
}
