package interlude

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestBartzGearTalkNumbers(t *testing.T) {
	for text, want := range map[string]gearQuestion{
		"лот123": {object: 123, plus: -1}, "Почём ID 2147483647 +16?": {item: 2147483647, plus: 16},
		"ид6105+0": {item: 6105}, "предмет 6105 заточка 4": {item: 6105, plus: 4},
		"+ 4 лот 5": {object: 5, plus: 4}, "заточка0": {}, "6105 + 2": {item: 6105, plus: 2},
		"Iron Helmet +4": {name: "iron helmet", plus: 4},
	} {
		if got, ok := parseGearQuestion(text); !ok || got != want {
			t.Fatal(text, got, ok)
		}
	}
	for _, text := range []string{"лот 0", "лот 2147483648", "ид -1", "id 0", "id 1 id 2", "ид 3 лот 4", "id 11.5", "предмет 100+17", "+18446744073709551616", "+4.5", "-1 +4", "+4 +3", "заточка -2", "++4", "+4 предмет 3 +4", "перелот 8", "ид 1 +4foo"} {
		if q, ok := parseGearQuestion(text); ok {
			t.Fatal(text, q)
		}
	}
}

func TestBartzGearTalkContext(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR_TALK", "1")
	t.Setenv("L2SOLO_BARTZ_TOTALS", "1")
	w, s, p := tradeTalkWorld(t, 80)
	d := w.g.defs[6105]
	d.enchant, d.marketName = &enchantGear{}, "Iron Helmet"
	w.g.defs[6105] = d
	a, b := peerPiece(s, 6105, 40, 1), peerPiece(s, 6105, 41, 1)
	b.EnchantLevel = 4
	s.bags[s.actor.id] = append(s.bag(), a, b)
	lines := []goodsLine{{object: 40, item: 6105, qty: 1, price: 1600}, {object: 41, item: 6105, qty: 1, price: 1800, enchant: 4}}
	change := func(rows []goodsLine) {
		t.Helper()
		if err := s.privateRemainder(rows); err != nil {
			t.Fatal(err)
		}
	}
	change(lines)
	ask := func(text, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, time.Now(), text, want)
	}
	ignore := func(text string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		s.hearQuestion(packet{0x4a}.ints(p.actor.id, 2).text(p.actor.name).text(text))
		if len(p.inbox) > 0 || !s.bartzReplyAfter.IsZero() {
			t.Fatal("unexpected reply", text)
		}
	}
	ignore("лот 6105")
	ignore("id 41")
	ignore("id 6105 +5")
	ask("цена ид 6105", "Уточни лот или заточку")
	ask("предмет 6105 +0", "Лот 40, ID 6105 +0")
	ask("лот 41 заточка 4", "Лот 41, ID 6105 +4")
	if s.tradeQuestions[0].object != 41 || s.tradeQuestions[0].enchant != 4 {
		t.Fatal("wrong context")
	}
	updated := lines[1]
	updated.price = 1900
	change([]goodsLine{lines[0], updated})
	ask("за всё?", "итого 1900 аден")
	change(lines[:1])
	ignore("цена?")
	ignore("за всё?")
	copy := b
	copy.ObjectID = 42
	s.bags[s.actor.id] = append(s.bag(), copy)
	updated.object = 42
	change([]goodsLine{updated})
	ignore("цена?")
	ignore("за всё?")
	s.bags[s.actor.id][len(s.bag())-1].EquippedSlot = 6
	ignore("лот 42")
	if p.viewedStore != nil {
		t.Fatal("opened window")
	}
}

func TestBartzGearTalkLabel(t *testing.T) {
	w, s, _ := tradeTalkWorld(t, 80)
	w.g.defs[3947] = itemDef{marketName: "Blessed Spiritshot: No Grade", handler: "BlessedSpiritShot", grade: "NONE"}
	t.Setenv("L2SOLO_BARTZ_GEAR_TALK", "")
	if s.tradeLabel(3947) != "товар 3947" {
		t.Fatal("disabled")
	}
	t.Setenv("L2SOLO_BARTZ_GEAR_TALK", "1")
	if s.tradeLabel(3947) != "BSpS NG" {
		t.Fatal(s.tradeLabel(3947))
	}
	w.g.server.ID = 2
	if s.tradeLabel(3947) != "товар 3947" {
		t.Fatal("world")
	}
	if shortShotLabel(itemDef{grade: "S84", handler: "SoulShots"}) != "" || shortShotLabel(itemDef{grade: "D", handler: "SpiritShot"}) != "SpS D" {
		t.Fatal("handler or grade")
	}
}

// Seeded only in the isolated STALLS+GEAR_TALK harness. The actual
// listing and purchase go through the ordinary private-store protocol.
func testGearTalkStorage(t *testing.T, w *worldTrio, s, p *play) {
	t.Helper()
	for _, feature := range []string{"CHAT", "TRADETALK", "GEAR_TALK", "TOTALS"} {
		t.Setenv("L2SOLO_BARTZ_"+feature, "1")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var plain, upgraded int32
	for _, h := range s.bag() {
		if h.ItemID == 6105 {
			switch h.EnchantLevel {
			case 0:
				plain = h.ObjectID
			case 4:
				upgraded = h.ObjectID
			}
		}
	}
	if plain <= 0 || upgraded <= 0 {
		t.Fatal("missing variants")
	}
	now := time.Now()
	must(w.admitGiranStall(s, 1, []goodsLine{{object: plain, item: 6105, qty: 1, price: 1600}, {object: upgraded, item: 6105, qty: 1, price: 1800, enchant: 4}}, now))
	if s.store == nil || len(s.store.lines) != 2 {
		t.Fatal("missing equipment store")
	}
	ask := func(text, want string) {
		t.Helper()
		s.bartzReplyAfter = time.Time{}
		testTradeWhisper(t, w, s, p, now, text, want)
		if p.viewedStore != nil {
			t.Fatal("opened window")
		}
	}
	ask("почём ID 6105", "Уточни лот")
	ask("ид 6105 +4", fmt.Sprintf("Лот %d, ID 6105 +4", upgraded))
	ask(fmt.Sprintf("лот %d заточка 4", upgraded), "по 1800 аден")
	ask("за всё?", "итого 1800 аден")
	must(p.syncPeers())
	p.target = s.actor.id
	must(p.selectPeer(p.peers[p.target]))
	if p.viewedStore != s.store {
		t.Fatal("store not visible")
	}
	testStoreOrder(t, w, p, packet{0x79}.ints(p.target, 1, upgraded, 1, 1800), now)
	must(s.loadBags(t.Context()))
	must(p.loadBags(t.Context()))
	left, bought := s.findItem(6105), p.findItem(6105)
	if left == nil || bought == nil || left.ObjectID != plain || left.EnchantLevel != 0 || bought.EnchantLevel != 4 || s.count(6105) != 1 || p.count(6105) != 1 || s.count(57) != 1800 || p.count(57) != 48200 || s.store == nil || len(s.store.lines) != 1 || s.store.lines[0].object != plain {
		t.Fatal("wrong variant or balance", left, bought)
	}
	if answer, _, _ := s.gearAnswer("цена", "цена", &s.tradeQuestions[0]); strings.Contains(answer, "1600") {
		t.Fatal("switched lots")
	}
	t.Log("CT0 +4 bought for 1800, +0 still listed")
}
