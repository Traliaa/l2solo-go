package interlude

import (
	"fmt"
	"testing"
	"time"
)

func threadWorld(t *testing.T) (*streetWalk, *play, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_THREAD", "1")
	w, s, _, h, now := streetWorld(t)
	w.streetPulse(now)
	v := s.bazaar.street
	if v == nil {
		t.Fatal("no walk")
	}
	if err := h.say(packet{}.text("где рынок?").ints(0)); err != nil {
		t.Fatal(err)
	}
	if err := s.socialTick(); err != nil {
		t.Fatal(err)
	}
	v.pump(now)
	if v.thread != nil {
		t.Fatal("premature context")
	}
	now = now.Add(900 * time.Millisecond)
	v.pump(now)
	checkSaleInbox(t, h, s, "[Бот] "+h.actor.name+", рынок на площади Гирана. Сейчас торгует Shop.")
	if v.thread == nil {
		t.Fatal("no context")
	}
	return v, h, now
}

func TestBartzStreetThread(t *testing.T) {
	v, h, now := threadWorld(t)
	say := func(key string, ch int32) {
		v.walker.hearQuestion(packet{0x4a}.ints(h.actor.id, ch).text(h.actor.name).text(key))
	}
	say("где?", 8)
	say("Другой, где?", 0)
	say("беру", 0)
	if v.input != nil {
		t.Fatal("false follow")
	}
	for _, pair := range [][2]string{{"где?", fmt.Sprintf("лавка Shop на площади Гирана, X %d, Y %d.", v.lot.shop.selected.PosX, v.lot.shop.selected.PosY)}, {"почём?", "у Shop зелье здоровья по 9 аден."}, {"сколько осталось?", "у Shop осталось 10 шт. (зелье здоровья)."}, {"спасибо", "пожалуйста, удачи!"}} {
		say(pair[0], 0)
		v.pump(now.Add(time.Second))
		v.pump(now.Add(2399 * time.Millisecond))
		checkSaleInbox(t, h, v.walker, "")
		now = now.Add(2400 * time.Millisecond)
		v.pump(now)
		checkSaleInbox(t, h, v.walker, "[Бот] "+h.actor.name+", "+pair[1])
		say(pair[0], 0)
		if v.input != nil {
			t.Fatal("repeat")
		}
	}
	if v.thread != nil || v.world.peerTrade.pending != nil {
		t.Fatal("expected end")
	}
}

func TestBartzStreetThreadCancel(t *testing.T) {
	for _, why := range []string{"stop", "expired", "reprice", "closed", "stock", "hurt", "gone", "speaker", "off", "far", "session"} {
		t.Run(why, func(t *testing.T) {
			v, h, now := threadWorld(t)
			s := v.walker
			ask := func(text string) { s.hearQuestion(packet{0x4a}.ints(h.actor.id, 0).text(h.actor.name).text(text)) }
			ask("цена")
			v.pump(now.Add(time.Second))
			if v.input == nil {
				t.Fatal("missing question")
			}
			now = now.Add(3 * time.Second)
			switch why {
			case "stop":
				ask("отбой")
			case "expired":
				now = v.thread.until
			case "reprice":
				r := v.lot.row
				r.price--
				if err := v.lot.shop.privateRemainder([]goodsLine{r}); err != nil {
					t.Fatal(err)
				}
			case "closed":
				delete(v.world.giranStalls.active, v.lot.shop)
			case "stock":
				v.lot.shop.findItem(1060).Quantity = 1
			case "hurt":
				s.woundedUntil = now.Add(time.Hour)
			case "gone":
				h.actor.here.Store(nil)
			case "speaker":
				s.actor.mapBot = false
			case "off":
				t.Setenv("L2SOLO_BARTZ_THREAD", "")
			case "far":
				h.selected.PosX += 1500
				h.publishPeer()
			case "session":
				delete(s.peers, h.actor.id)
			}
			v.pump(now)
			checkSaleInbox(t, h, s, "")
			if v.thread != nil || v.input != nil {
				t.Fatal("stale thread")
			}
		})
	}
}

func TestBartzStreetThreadScore(t *testing.T) {
	v, h, now := threadWorld(t)
	w := v.world
	c := *v.walker.selected
	c.ObjectID, c.OwnerName, c.Name = 4, "w1_starter_7", "Closer"
	c.PosX, c.PosY = h.selected.PosX+60, h.selected.PosY
	s := &play{ctx: t.Context(), game: w.g, inside: true, worldBot: true, user: c.OwnerName, selected: &c, stream: &stream{Conn: &packetSink{}}}
	s.enter()
	t.Cleanup(s.leave)
	syncPlayers(t, s, h)
	p := &huntingParty{members: []*play{s}}
	next := &streetWalk{world: w, group: p, walker: s, owner: s.actor, merchant: v.merchant, lot: v.lot, expires: v.expires}
	s.bazaar.street = next
	w.giranStalls.street.track(next, now)
	q := &streetInput{human: h.actor}
	if !v.speaker(q, now) || next.speaker(q, now) {
		t.Fatal("lost original speaker")
	}
	q.channel = 8
	v.spokeUntil = time.Time{}
	if v.speaker(q, now) || !next.speaker(q, now) {
		t.Fatal("distance ignored")
	}
	q.named = true
	if !v.speaker(q, now) {
		t.Fatal("name ignored")
	}
}
