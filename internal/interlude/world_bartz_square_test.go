package interlude

import (
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

const squarePotionText = "[Бот] Почём малые зелья здоровья в Гиране? Нужно 47 шт."

func squareFlags(t *testing.T) {
	t.Helper()
	for _, f := range []string{"SQUARE", "CHAT", "STOCK"} {
		t.Setenv("L2SOLO_BARTZ_"+f, "1")
	}
	for _, f := range []string{"STALLS", "NEIGHBOURS", "PEER", "GIRAN"} {
		t.Setenv("L2SOLO_BARTZ_"+f, "")
	}
}
func squareWorld(t *testing.T) (*worldTrio, *play, *play, time.Time) {
	t.Helper()
	w, s, p := stallWorld(t, 3)
	squareFlags(t)
	s.joinChat()
	p.joinChat()
	s.pathDraw = func(int) int { return 0 }
	return w, s, p, time.Now()
}

func TestBartzSquarePulse(t *testing.T) {
	w, s, p, now := squareWorld(t)
	tick := func(at time.Time) {
		t.Helper()
		if err := w.market(at); err != nil {
			t.Fatal(err)
		}
	}
	b := &w.giranStalls.square
	p.selected.PosX = s.selected.PosX + 1250
	p.publishPeer()
	tick(now)
	checkSaleInbox(t, p, s, "")
	at := now.Add(time.Second)
	tick(at)
	checkSaleInbox(t, p, s, squarePotionText)
	if b.draft != nil || b.next != at.Add(40*time.Second) || b.listeners[p.actor].next != b.next ||
		w.giranStalls.sale.sellers[s.actor.id] != at.Add(115*time.Second) || w.giranStalls.sale.next != at.Add(32*time.Second) {
		t.Fatal("limits")
	}
	tick(at.Add(116 * time.Second))
	tick(at.Add(117 * time.Second))
	checkSaleInbox(t, p, s, "")
	if err := p.say(packet{}.text("не показывай объявления площади").ints(2).text(s.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := s.socialTick(); err != nil || !b.listeners[p.actor].muted {
		t.Fatal("mute", err)
	}
	if s.squarePreference(botQuestion{bot: s.actor, text: "показывай объявления площади", at: now, player: s.actor}, p.actor.id, p.actor.name) && !b.listeners[p.actor].muted {
		t.Fatal("forged sender")
	}
	if !s.squarePreference(botQuestion{bot: s.actor, text: "показывай объявления площади", at: at}, p.actor.id, p.actor.name) || b.listeners[p.actor].muted {
		t.Fatal("unmute")
	}
	delete(w.g.chat, p.actor)
	b.expire(w.g, at.Add(3*time.Minute))
	if len(b.listeners) != 0 {
		t.Fatal("retained detached session")
	}
}

func TestBartzSquareRecheck(t *testing.T) {
	for _, reason := range []string{"off", "qa", "second", "chat", "owner", "human", "wound", "offense", "health", "dead", "stock", "reserve", "missing", "height", "distance", "zone", "late", "busy", "hidden", "sale", "neighbours", "full", "moving", "match"} {
		t.Run(reason, func(t *testing.T) {
			w, s, p, now := squareWorld(t)
			w.squarePulse(now)
			if w.giranStalls.square.draft == nil {
				t.Fatal("draft")
			}
			at := now.Add(time.Second)
			switch reason {
			case "off":
				t.Setenv("L2SOLO_BARTZ_SQUARE", "")
			case "qa":
				s.qaPilot = true
			case "second":
				w.g.server.ID = 2
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "owner":
				s.actor.owner = "another"
			case "human":
				s.worldBot = false
			case "wound":
				s.woundedUntil = at.Add(time.Second)
			case "offense":
				s.actor.offenseUntil.Store(at.Add(time.Second).UnixNano())
			case "health":
				s.health = .55 * s.base().hp
			case "dead":
				p.health = 0
				p.publishPeer()
			case "stock":
				s.findItem(1060).Quantity++
			case "reserve":
				s.findItem(57).Quantity = 5000
			case "missing":
				delete(w.g.chat, p.actor)
			case "height":
				p.selected.PosZ += 101
				p.publishPeer()
			case "distance":
				p.selected.PosX = s.selected.PosX + 1251
				p.publishPeer()
			case "zone":
				p.selected.PosX += 2200
				p.publishPeer()
			case "late":
				at = at.Add(3*time.Second + 1)
			case "busy":
				s.managing = true
			case "hidden":
				w.g.geo.tiles = nil
			case "sale":
				w.giranStalls.sale.next = at.Add(time.Second)
			case "neighbours":
				t.Setenv("L2SOLO_BARTZ_NEIGHBOURS", "1")
				t.Setenv("L2SOLO_BARTZ_STALLS", "1")
				t.Setenv("L2SOLO_BARTZ_TRADETALK", "1")
				w.giranStalls.neighbours.pending = &neighbourPost{after: at.Add(time.Second)}
			case "full":
				for len(p.inbox) < cap(p.inbox) {
					p.inbox <- packet{37}
				}
			case "moving":
				s.selected.PosX++
				s.publishPeer()
			case "match":
				s.actor.match.Store(&matchSeat{})
				defer s.actor.match.Store(nil)
			}
			w.squarePulse(at)
			checkSaleInbox(t, p, s, "")
			if len(w.giranStalls.sale.sellers) > 0 || w.giranStalls.square.draft != nil {
				t.Fatal("charged failed delivery")
			}
		})
	}
}

func TestBartzSquareCharges(t *testing.T) {
	for _, tc := range []struct {
		class, id      int32
		handler, label string
	}{{0, 1463, "SoulShots", "SS D"}, {12, 3948, "BlessedSpiritShot", "BSpS D"}} {
		s, _ := shotHunter(t, tc.class, "D")
		addHuntShot(s, tc.id, 0, "D", tc.handler)
		topic := s.squareNeed()
		if topic.id != tc.id || topic.count != 3000 {
			t.Fatal(topic)
		}
		packet := s.squareMessage(topic)
		_, rest := readText(packet[9:], 32)
		text, tail := readText(rest, 100)
		if tail == nil || len(utf16.Encode([]rune(text))) > 100 || !strings.HasPrefix(text, "[Бот] ") || !strings.Contains(text, tc.label) {
			t.Fatal(text)
		}
		addHuntShot(s, tc.id, 301, "D", tc.handler)
		if s.squareNeed().id != 0 {
			t.Fatal("stocked")
		}
	}
}

func TestBartzSquareTopics(t *testing.T) {
	now := time.Now()
	var l squareListener
	for id := int32(1); id <= 8; id++ {
		l.heard(id, now, 19999)
	}
	if l.accepts(1, now.Add(59998*time.Millisecond)) || !l.accepts(1, now.Add(59999*time.Millisecond)) ||
		l.accepts(2, now.Add(9*time.Minute)) || !l.accepts(2, now.Add(10*time.Minute)) {
		t.Fatal(l)
	}
}

func TestBartzSquareWithNeighbours(t *testing.T) {
	w, s, p, now := squareWorld(t)
	neighbourFlags(t)
	t.Setenv("L2SOLO_BARTZ_STALLS", "1")
	w.giranStalls.next = now.Add(time.Minute)
	if !w.neighboursEnabled() {
		t.Fatal("neighbours disabled")
	}
	tick := func(at time.Time) {
		t.Helper()
		if err := w.market(at); err != nil {
			t.Fatal(err)
		}
	}
	tick(now)
	tick(now.Add(time.Second))
	checkSaleInbox(t, p, s, squarePotionText)
	if w.giranStalls.neighbours.pending != nil || w.giranStalls.sale.next != now.Add(33*time.Second) {
		t.Fatal("unshared cooldown")
	}
}

func TestBartzSquareClosingTick(t *testing.T) {
	w, s, p, now := squareWorld(t)
	t.Setenv("L2SOLO_BARTZ_STALLS", "1")
	if err := w.market(now); err != nil || s.store == nil {
		t.Fatal("missing stall", err)
	}
	end := w.giranStalls.active[s]
	if err := w.market(end.Add(-time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, s, "")
	if err := w.market(end); err != nil || s.store != nil || s.sitting {
		t.Fatal("closing tick", err)
	}
	checkSaleInbox(t, p, s, squarePotionText)
}
