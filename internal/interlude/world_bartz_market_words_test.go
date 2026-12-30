package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzMarketWords(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MARKET_WORDS", "1")
	w, s, _ := tradeTalkWorld(t, 80)
	for id, aliases := range map[int32]string{
		17: "wooden arrow|деревянные стрелы|стрелы НГ", 736: "сое|SoE|свиток возврата", 737: "сор|SOR|свиток воскрешения",
		1864: "стем|стебли", 1865: "лак|варниш", 1866: "замши", 1867: "шкурку|шкуры|animal skin", 1868: "нитей|нитки",
		1869: "железная руда|железо|iron ore", 1870: "уголь|coal", 1871: "древесный уголь|charcoal", 1872: "кости|костей|animal bones", 1873: "серебро", 1874: "орихарукон",
	} {
		for _, key := range strings.Split(aliases, "|") {
			if !s.tradeMatch(goodsLine{item: id}, tradeWords(key)) || s.tradeMatch(goodsLine{item: id + 1}, tradeWords(key)) || s.tradeMatch(goodsLine{item: id}, "под"+tradeWords(key)) {
				t.Fatal(key, id)
			}
		}
	}
	w.g.defs[1870] = itemDef{marketName: "1871"}
	if s.tradeMatch(goodsLine{item: 1870}, "1871") {
		t.Fatal("numeric label overrode ID")
	}
	t.Setenv("L2SOLO_BARTZ_MARKET_WORDS", "")
	if s.tradeMatch(goodsLine{item: 1872}, "кости") {
		t.Fatal("disabled")
	}
	t.Setenv("L2SOLO_BARTZ_MARKET_WORDS", "1")
	w.g.server.ID = 2
	if s.tradeMatch(goodsLine{item: 1872}, "кости") {
		t.Fatal("wrong world")
	}
}

func TestBartzMarketWordsShots(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MARKET_WORDS", "1")
	w, s, p := tradeTalkWorld(t, 80)
	var lots []goodsLine
	for i, grade := range []string{"NONE", "D", "C", "B", "A", "S"} {
		for k, handler := range []string{"SoulShots", "SpiritShot", "BlessedSpiritShot"} {
			id := []int32{[]int32{1835, 1463, 1464, 1465, 1466, 1467}[i], 2509 + int32(i), 3947 + int32(i)}[k]
			w.g.defs[id] = itemDef{handler: handler, grade: grade}
			lots = append(lots, goodsLine{item: id, price: 8, qty: 4})
		}
	}
	if err := s.privateRemainder(lots); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int32{
		"SS NG": 1835, "ссд": 1463, "соски Ц": 1464, "SS-B": 1465, "SS А": 1466, "ssS": 1467,
		"SpS нг": 2509, "спс Д": 2510, "Spiritshot: C-grade": 2511, "спиритшоты б": 2512,
		"BSpS NG": 3947, "бсс нг": 3947, "bssD": 3948, "бспсЦ": 3949, "blessed spiritshot A": 3951,
		"сс с": -1, "ss": -1, "спиритшоты": -1, "шоты": -1, "bsps r": 0, "сс s80": 0, "spiritshot s84": 0, "нососки": 0, "лак": 0, "3947": 3947,
	} {
		if line, got := s.tradeAnswer(tradeWords("цена "+key), nil); got != want || want < 0 && !strings.Contains(line, "Уточни") {
			t.Fatal(key, want, got, line)
		}
	}
	w.g.defs[3947] = itemDef{handler: "BlessedSpiritShot", marketName: "Blessed Spiritshot: No Grade"}
	if s.tradeMatch(goodsLine{item: 3947}, "spiritshot") || s.tradeMatch(goodsLine{item: 3947}, "spiritshot no grade") {
		t.Fatal("ordinary magic matched blessed")
	}
	w.g.defs[2509] = itemDef{handler: "SpiritShot", grade: "S80"}
	if s.tradeMatch(goodsLine{item: 2509}, "sps") {
		t.Fatal("unsupported grade")
	}
	s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text("почём шкурки?"))
	if len(p.inbox) > 0 || !s.bartzReplyAfter.IsZero() {
		t.Fatal("missing lot consumed cooldown")
	}
}

func testMarketWordsStorage(t *testing.T, w *worldTrio, s, p *play, bid bool) {
	t.Helper()
	for _, feature := range []string{"CHAT", "TRADETALK", "MARKET_WORDS", "TOTALS"} {
		t.Setenv("L2SOLO_BARTZ_"+feature, "1")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	mode, action := byte(1), "Продаю"
	if bid {
		mode, action = 3, "Покупаю"
	}
	// Use a real CT0 store with two deliberately similar names. Store
	// selection policy is independent of interpreting the published rows.
	must(w.admitGiranStall(s, mode, []goodsLine{
		{object: s.itemObject(2509), item: 2509, price: 12, qty: 6},
		{object: s.itemObject(3947), item: 3947, price: 30, qty: 6},
	}, now))
	if s.store == nil || s.store.mode != mode || len(s.store.lines) != 2 {
		t.Fatal("missing charge store", s.store)
	}
	ask := func(question, want string, id int32) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, question, want)
		if s.tradeQuestions[0].item != id {
			t.Fatal("wrong item", question)
		}
	}
	ask("почём SpS NG?", action+" spiritshot no grade, осталось 6 шт. по 12", 2509)
	ask("цена бсс нг?", "осталось 6 шт. по 30", 3947)
	ask("за всё?", "итого 180 аден.", 3947)
	must(p.syncPeers())
	p.target = s.actor.id
	must(p.selectPeer(p.peers[p.target]))
	cmd := packet{0x79}.ints(p.target, 1, s.itemObject(3947), 4, 30)
	delta := int32(4)
	if bid {
		cmd = packet{0x96}.ints(p.target, 1, p.itemObject(3947), 3947, 0, 4, 30)
		delta = -4
	}
	now = testStoreOrder(t, w, p, cmd, now)
	ask("за всё?", "итого 60 аден.", 3947)
	must(s.loadBags(t.Context()))
	must(p.loadBags(t.Context()))
	if s.count(2509) != 12 || p.count(2509) != 12 || s.count(3947) != 12-delta || p.count(3947) != 12+delta || s.count(57) != 50000+30*delta || p.count(57) != 50000-30*delta {
		t.Fatal("wrong charge transfer", s.count(3947), p.count(3947), s.count(57), p.count(57))
	}
}
