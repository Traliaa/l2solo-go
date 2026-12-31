package interlude

import (
	"testing"
	"time"
)

func replyWorld(t *testing.T, enabled bool) (*worldTrio, *play, *play, *play, time.Time) {
	t.Helper()
	w, a, p, now := squareWorld(t)
	t.Setenv("L2SOLO_BARTZ_STALLS", "1")
	t.Setenv("L2SOLO_BARTZ_REPLY", "")
	if enabled {
		t.Setenv("L2SOLO_BARTZ_REPLY", "1")
	}
	c := *a.selected
	c.ObjectID, c.OwnerName, c.Name, c.PosX = 3, "w1_starter_6", "Shop", 81700
	b := &play{game: w.g, inside: true, worldBot: true, user: c.OwnerName, selected: &c, ctx: t.Context(), stream: &stream{Conn: &packetSink{}}}
	b.enter()
	t.Cleanup(b.leave)
	b.bags = map[int32]bag{3: {peerPiece(b, 1060, 30, 80)}}
	b.publishPeer()
	syncPlayers(t, a, b, p)
	w.members = append(w.members, b)
	w.parties = append(w.parties, &huntingParty{members: []*play{b}})
	a.bazaar.reopen = now.Add(time.Minute)
	if err := w.market(now); err != nil || b.store == nil || b.store.mode != 1 {
		t.Fatal("missing seller", err)
	}
	if err := w.market(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, a, squarePotionText)
	if (w.giranStalls.square.reply != nil) != enabled {
		t.Fatal("unexpected reply status")
	}
	return w, a, b, p, now.Add(time.Second)
}

func TestBartzSquareReply(t *testing.T) {
	w, a, b, p, now := replyWorld(t, true)
	tick := func(at time.Time) {
		t.Helper()
		if err := w.market(at); err != nil {
			t.Fatal(err)
		}
	}
	group := w.parties[0]
	late := now.Add(squareReplyDelay)
	if !a.waitSquareReply(group, now) || b.waitSquareReply(w.parties[1], now) {
		t.Fatal("wrong waiter")
	}
	tick(late.Add(-time.Nanosecond))
	checkSaleInbox(t, p, b, "")
	tick(late)
	checkSaleInbox(t, p, b, "[Бот] One, у меня малые зелья здоровья, 10 шт. по 9 аден.")
	m := &w.giranStalls
	if m.square.reply != nil || a.waitSquareReply(group, late) || m.sale.sellers[b.actor.id] != late.Add(120*time.Second) ||
		m.square.listeners[p.actor].replyAfter != late.Add(55*time.Second) || m.sale.next != late.Add(32*time.Second) {
		t.Fatal("deadlines")
	}
	tick(late.Add(time.Second))
	checkSaleInbox(t, p, b, "")
	if a.count(1060) != 3 || b.count(1060) != 80 || b.store.lines[0].qty != 10 || w.peerTrade.pending != nil {
		t.Fatal("changed stock")
	}
}

func TestBartzSquareReplyBoundaries(t *testing.T) {
	w, a, b, p, now := replyWorld(t, false)
	if a.waitSquareReply(w.parties[0], now) {
		t.Fatal("implicit hold")
	}
	t.Setenv("L2SOLO_BARTZ_REPLY", "1")
	if err := w.market(now.Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, b, "")
	w, _, b, p, now = replyWorld(t, true)
	if err := w.market(now.Add(26 * time.Second)); err != nil {
		t.Fatal(err)
	}
	checkSaleInbox(t, p, b, "[Бот] One, у меня малые зелья здоровья, 10 шт. по 9 аден.")
}

func TestBartzSquareReplyCancel(t *testing.T) {
	for _, reason := range []string{"expired", "own", "seller combat", "buyer combat", "offline", "seller offline", "stock", "demand", "price", "changed window", "gone", "far", "blocked", "neighbours", "sale", "opt out", "late audience", "full", "off", "qa", "party", "meeting", "room"} {
		t.Run(reason, func(t *testing.T) {
			w, a, b, p, now := replyWorld(t, true)
			m := &w.giranStalls
			at := now.Add(squareReplyDelay)
			switch reason {
			case "expired":
				at = now.Add(26*time.Second + 1)
			case "own":
				b.user = a.user
				b.selected.OwnerName = a.user
				b.actor.owner = a.user
			case "seller combat":
				b.actor.offenseUntil.Store(at.Add(time.Minute).UnixNano())
			case "buyer combat":
				a.woundedUntil = at.Add(time.Second)
				if a.waitSquareReply(w.parties[0], now) || m.square.reply != nil {
					t.Fatal("blocked emergency")
				}
			case "offline":
				delete(w.g.chat, a.actor)
			case "seller offline":
				delete(w.g.chat, b.actor)
			case "stock":
				b.findItem(1060).Quantity = 9
			case "demand":
				a.findItem(1060).Quantity = 5
			case "price", "changed window":
				row := b.store.lines[0]
				if reason == "price" {
					row.price--
				}
				if err := b.privateRemainder([]goodsLine{row}); err != nil {
					t.Fatal(err)
				}
			case "gone":
				delete(w.g.chat, p.actor)
			case "far":
				p.selected.PosX = b.selected.PosX + 1251
				p.publishPeer()
			case "blocked":
				w.g.geo.tiles = nil
			case "neighbours":
				m.neighbours.pending = &neighbourPost{after: at.Add(time.Second)}
			case "sale":
				m.sale.next = at.Add(time.Minute)
			case "opt out":
				if !a.squarePreference(botQuestion{bot: a.actor, player: p.actor, at: now, text: "не показывай объявления площади"}, p.actor.id, p.actor.name) {
					t.Fatal("not muted")
				}
				for len(p.inbox) > 0 {
					<-p.inbox
				}
			case "late audience":
				delete(m.square.reply.heard, p.actor)
			case "full":
				for len(p.inbox) < cap(p.inbox) {
					p.inbox <- packet{37}
				}
			case "off":
				t.Setenv("L2SOLO_BARTZ_REPLY", "")
			case "qa":
				w.qa = true
			case "party":
				w.parties[0].members = append(w.parties[0].members, b)
			case "meeting":
				m.meet.active = map[*play]*bazaarMeet{b: {host: b}}
			case "room":
				b.actor.inRoom.Store(true)
			}
			w.advanceSquareReply(at)
			checkSaleInbox(t, p, b, "")
			if m.square.reply != nil || a.waitSquareReply(w.parties[0], at) || !m.sale.sellers[b.actor.id].IsZero() {
				t.Fatal("uncleared reply")
			}
		})
	}
}
