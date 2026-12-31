package interlude

import (
	"testing"
	"time"
)

func TestBartzStreetChat(t *testing.T) {
	for _, ch := range []int32{0, 1, 8} {
		w, s, _, h, now := streetWorld(t)
		w.streetPulse(now)
		v := s.bazaar.street
		if v == nil {
			t.Fatal("no walk")
		}
		process := func(text string) {
			t.Helper()
			if err := h.say(packet{}.text(text).ints(ch)); err != nil {
				t.Fatal(err)
			}
			if err := s.socialTick(); err != nil {
				t.Fatal(err)
			}
		}
		process(s.actor.name + ", где рынок?")
		if v.input == nil || v.input.human != h.actor {
			t.Fatal("missing input", ch, v.audible(h.actor), len(s.inbox), s.peers[h.actor.id].actor == h.actor, h.actor.worldHunter)
		}
		v.pump(now)
		v.pump(now.Add(899 * time.Millisecond))
		checkSaleInbox(t, h, s, "")
		v.pump(now.Add(900 * time.Millisecond))
		select {
		case msg := <-h.inbox:
			if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[5:]) != uint32(ch) {
				t.Fatal("wrong channel", msg)
			}
			name, rest := readText(msg[9:], 32)
			text, _ := readText(rest, 105)
			if name != s.actor.name || text != "[Бот] "+h.actor.name+", рынок на площади Гирана. Сейчас торгует Shop." {
				t.Fatal("wrong answer", name, text)
			}
		default:
			t.Fatal("no reply", ch)
		}
		process("кто рядом?")
		v.pump(now.Add(4 * time.Second))
		v.pump(now.Add(6 * time.Second))
		checkSaleInbox(t, h, s, "")
	}
}

func TestBartzStreetChatGuards(t *testing.T) {
	w, s, _, h, now := streetWorld(t)
	w.streetPulse(now)
	v := s.bazaar.street
	say := func(text string, ch int32) {
		s.hearQuestion(packet{0x4a}.ints(h.actor.id, ch).text(h.actor.name).text(text))
	}
	for _, text := range []string{"Другой, кто тут?", "/где рынок?", "[Бот] кто тут?", "@где рынок", "https://где лавки", ".где рынок"} {
		say(text, 0)
	}
	say("где рынок", 3)
	if v.input != nil {
		t.Fatal("invalid accepted")
	}
	say("кто здесь?", 0)
	if v.input == nil {
		t.Fatal("missing question")
	}
	v.pump(now)
	v.pump(now.Add(18*time.Second + 1))
	checkSaleInbox(t, h, s, "")
	say("кто здесь?", 0)
	v.pump(now.Add(19 * time.Second))
	h.selected.PosX += 1500
	h.publishPeer()
	v.pump(now.Add(20 * time.Second))
	checkSaleInbox(t, h, s, "")
	if v.input != nil {
		t.Fatal("stale")
	}
}
