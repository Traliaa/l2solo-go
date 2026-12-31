package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzTradeWaitDistance(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_TRADE_WAIT", "1")
	t.Setenv("L2SOLO_BARTZ_LAST_OFFER", "1")
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "почём хилки?", "осталось 10 шт.")
	old := s.tradeQuestions
	ask := func(x, z int32, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		p.selected.PosX, p.selected.PosZ = s.selected.PosX+x, s.selected.PosZ+z
		p.publishPeer()
		testTradeWhisper(t, w, s, p, now, "Как открыть лавку?", want)
		if old != s.tradeQuestions || p.viewedStore != nil || s.walletTalk != nil {
			t.Fatal("changed transaction or quote")
		}
	}
	ask(151, 0, "Подойди ближе. Моя лавка в Гиране, X 82000 Y 148600 Z -3464.")
	ask(150, 0, "Выбери меня и щёлкни ещё раз")
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("Почему не могу купить?"))
	if len(p.inbox) != 0 {
		t.Fatal("cooldown")
	}
	ask(150, 1, "Подойди ближе")
}

func TestBartzTradeWaitReasons(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 3)
	t.Setenv("L2SOLO_BARTZ_TRADE_WAIT", "1")
	now := time.Now()
	testTradeWhisper(t, w, s, p, now, "Почему не могу купить?", "Я скупаю товары.")
	s.bartzReplyAfter = time.Time{}
	w.g.geo = nil
	testTradeWhisper(t, w, s, p, now, "Почему не могу продать?", "Не могу проверить видимость лавки")
	s.bartzReplyAfter = time.Time{}
	w.g.geo = &region{}
	testTradeWhisper(t, w, s, p, now, "Почему не открывается лавка?", "между нами не было препятствий")
	w, s, p = tradeTalkWorld(t, 80)
	testTradeWhisper(t, w, s, p, now, "Почему не могу продать?", "Я продаю товары.")
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	check := func(v peerView, want string) {
		t.Helper()
		v.point = position(p.selected)
		if got := s.tradeWaitHintLocked(p.actor, &v, position(s.selected), "как открыть лавку", true); !strings.Contains(got, want) {
			t.Fatal(got, want)
		}
	}
	check(peerView{peerLook: peerLook{store: &privateStore{}}}, "Закрой свою лавку")
	check(peerView{peerLook: peerLook{shop: &workshop{}}}, "мастерскую")
	check(peerView{peerLook: peerLook{mount: 1}}, "спешься")
	check(peerView{seat: &matchSeat{}}, "окончания матча")
	p.actor.deal = &tradeEnd{}
	check(peerView{}, "заверши текущий обмен")
	p.actor.deal = nil
}

func TestBartzTradeWaitIsolation(t *testing.T) {
	w, s, p := tradeTalkWorld(t, 3)
	const q = "Как открыть лавку?"
	hear := func(channel int32, name, text string) {
		t.Helper()
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, channel).text(name).text(text))
		if !s.bartzReplyAfter.IsZero() || len(p.inbox) != 0 {
			t.Fatal("unexpected advice", text)
		}
	}
	t.Setenv("L2SOLO_BARTZ_TRADE_WAIT", "")
	hear(2, p.actor.name, q)
	t.Setenv("L2SOLO_BARTZ_TRADE_WAIT", "1")
	w.g.server.ID = 2
	hear(2, p.actor.name, q)
	w.g.server.ID = 1
	hear(0, p.actor.name, s.actor.name+", "+q)
	hear(2, "Other", q)
	for _, other := range []string{"как открыть лавку за адену", "почему не могу купить доставку", "предложи обмен", "сколько стоит лавка"} {
		hear(2, p.actor.name, other)
	}
	original := p.actor.view.Swap(nil)
	hear(2, p.actor.name, q)
	p.actor.view.Store(&peerView{dead: true})
	hear(2, p.actor.name, q)
	p.actor.view.Store(original)
	p.actor.mapBot = true
	hear(2, p.actor.name, q)
	p.actor.mapBot = false
	if err := s.closePrivate(); err != nil {
		t.Fatal(err)
	}
	hear(2, p.actor.name, q)
}
