package interlude

import (
	"fmt"
	"testing"
	"time"
)

func neighbourFlags(t *testing.T) {
	t.Helper()
	for _, flag := range []string{"NEIGHBOURS", "CHAT", "TRADETALK"} {
		t.Setenv("L2SOLO_BARTZ_"+flag, "1")
	}
}

func openNeighbourShops(t *testing.T, w *worldTrio, s, b *play) time.Time {
	t.Helper()
	w.members = []*play{s, b}
	w.parties = []*huntingParty{{members: []*play{s}}, {members: []*play{b}}}
	now := time.Now()
	if err := w.market(now); err != nil || s.store == nil || s.store.mode != 1 {
		t.Fatal("sell", err)
	}
	if err := w.market(now.Add(4 * time.Second)); err != nil || b.store == nil || b.store.mode != 3 {
		t.Fatal("buy", err)
	}
	return now.Add(5 * time.Second)
}

func neighbourWorld(t *testing.T) (*worldTrio, *play, *play, *play, time.Time) {
	t.Helper()
	neighbourFlags(t)
	w, s, p := stallWorld(t, 80)
	s.joinChat()
	p.joinChat()
	c := *s.selected
	c.ObjectID, c.Name, c.OwnerName, c.PosX = 3, "Trader", "w1_starter_6", 81700
	b := &play{game: w.g, inside: true, worldBot: true, user: c.OwnerName, selected: &c, ctx: t.Context(), stream: &stream{Conn: &packetSink{}}}
	b.enter()
	t.Cleanup(b.leave)
	b.bags = map[int32]bag{3: {peerPiece(b, 1060, 30, 3), peerPiece(b, 57, 31, 50000)}}
	b.publishPeer()
	syncPlayers(t, s, b, p)
	return w, s, b, p, openNeighbourShops(t, w, s, b)
}

func TestBartzNeighboursTalk(t *testing.T) {
	w, s, b, p, now := neighbourWorld(t)
	tick := func(at time.Time) {
		if err := w.market(at); err != nil {
			t.Fatal(err)
		}
	}
	tick(now)
	d := &w.giranStalls.neighbours
	if d.pending == nil || len(d.pending.heard) != 1 || d.pending.heard[0] != p.actor {
		t.Fatal("missing audience")
	}
	first := fmt.Sprintf("[Бот] Продам зелье здоровья (лот %d), 10 шт. по 9 аден.", s.itemObject(1060))
	checkSaleInbox(t, p, s, first)
	checkSaleInbox(t, b, s, first)
	at := now.Add(9500 * time.Millisecond)
	tick(at.Add(-time.Nanosecond))
	checkSaleInbox(t, p, b, "")
	tick(at)
	answer := "[Бот] One, куплю зелье здоровья, 10 шт. по 8 аден."
	checkSaleInbox(t, p, b, answer)
	checkSaleInbox(t, s, b, answer)
	tick(at.Add(time.Second))
	tick(now.Add(91 * time.Second))
	if d.pending != nil || w.peerTrade.pending != nil || w.giranStalls.meet.checking != nil {
		t.Fatal("loop")
	}
	checkSaleInbox(t, p, s, "")
}

func TestBartzNeighboursRecheck(t *testing.T) {
	for _, reason := range []string{"bought", "sold", "repriced", "blocked", "late", "meeting", "disconnect", "inbox", "range", "flag", "world", "chat", "qa", "self", "observer", "customer"} {
		t.Run(reason, func(t *testing.T) {
			w, s, b, p, now := neighbourWorld(t)
			d := &w.giranStalls.neighbours
			w.neighbourPulse(now)
			f := d.pending
			if f == nil {
				t.Fatal("post")
			}
			checkSaleInbox(t, p, s, fmt.Sprintf("[Бот] Продам зелье здоровья (лот %d), 10 шт. по 9 аден.", s.itemObject(1060)))
			at := f.after
			switch reason {
			case "bought":
				b.findItem(57).Quantity = 79
			case "sold":
				s.findItem(1060).Quantity = 9
			case "repriced":
				r := s.store.lines[0]
				r.price--
				if err := s.privateRemainder([]goodsLine{r}); err != nil {
					t.Fatal(err)
				}
			case "blocked":
				w.g.geo.tiles = nil
			case "late":
				at = at.Add(18*time.Second + 1)
			case "meeting":
				w.giranStalls.meet.checking = &bazaarMeet{host: b}
			case "disconnect":
				delete(w.g.chat, b.actor)
			case "inbox":
				for len(s.inbox) < cap(s.inbox) {
					s.inbox <- packet{37}
				}
			case "range":
				p.selected.PosX = b.selected.PosX + 1251
				p.publishPeer()
			case "flag":
				t.Setenv("L2SOLO_BARTZ_NEIGHBOURS", "")
			case "world":
				w.g.server.ID = 2
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "qa":
				w.qa = true
			case "self":
				f.second = f.first
			case "observer":
				f.heard = nil
			case "customer":
				delete(w.g.chat, p.actor)
			}
			w.neighbourPulse(at)
			if d.pending != nil {
				t.Fatal("retained")
			}
			checkSaleInbox(t, p, b, "")
		})
	}
}

func TestBartzNeighboursPreference(t *testing.T) {
	w, s, b, p, now := neighbourWorld(t)
	d := &w.giranStalls.neighbours
	w.neighbourPulse(now)
	f := d.pending
	if f == nil {
		t.Fatal("post")
	}
	checkSaleInbox(t, p, s, fmt.Sprintf("[Бот] Продам зелье здоровья (лот %d), 10 шт. по 9 аден.", s.itemObject(1060)))
	testTradeWhisper(t, w, s, p, now, "не показывай диалоги лавок", "скрыты до выхода")
	if !d.muted[p.actor] {
		t.Fatal("not muted")
	}
	if err := w.market(f.after); err != nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, b, "")
	s.bartzReplyAfter = time.Time{}
	testTradeWhisper(t, w, s, p, f.after, "показывай диалоги лавок", "включены")
	if d.muted[p.actor] {
		t.Fatal("still muted")
	}
	d.muted[p.actor] = true
	delete(w.g.chat, p.actor)
	d.expire(w.g, now.Add(time.Minute))
	if len(d.muted) != 0 {
		t.Fatal("retained disconnected listener")
	}
}

func TestBartzNeighboursFirstDelivery(t *testing.T) {
	for _, reason := range []string{"off", "full", "no audience", "private", "out of range", "at limit"} {
		t.Run(reason, func(t *testing.T) {
			w, s, b, p, now := neighbourWorld(t)
			d := &w.giranStalls.neighbours
			switch reason {
			case "off":
				t.Setenv("L2SOLO_BARTZ_NEIGHBOURS", "")
			case "full":
				for len(b.inbox) < cap(b.inbox) {
					b.inbox <- packet{37}
				}
			case "no audience":
				delete(w.g.chat, p.actor)
			case "private":
				w.giranStalls.meet.active = map[*play]*bazaarMeet{s: {host: s}}
			case "out of range", "at limit":
				p.selected.PosX = b.selected.PosX + 1250
				if reason == "out of range" {
					p.selected.PosX++
				}
				p.publishPeer()
			}
			w.neighbourPulse(now)
			if (d.pending != nil) != (reason == "at limit") {
				t.Fatal("initial delivery", reason)
			}
			if d.pending == nil {
				checkSaleInbox(t, p, s, "")
			}
		})
	}
}
