package interlude

import (
	"bytes"
	"testing"
	"time"
)

func TestActionButtons(t *testing.T) {
	a, b := peerPair(t)
	send := func(p packet) {
		t.Helper()
		if err := a.process(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	both := func(want packet) {
		t.Helper()
		if err := b.socialTick(); err != nil {
			t.Fatal(err)
		}
		for _, s := range []*play{a, b} {
			if got := peerPackets(t, s, want[0])[0]; !bytes.Equal(got, want) {
				t.Fatalf("got %x want %x", got, want)
			}
		}
	}
	for id := int32(2); id <= 13; id++ {
		a.nextGesture = time.Time{}
		send(packet{0x1b}.ints(id))
		both(packet{0x2d}.ints(1, id))
	}
	send(packet{0x1b}.ints(3))
	peerPackets(t, a, 37)
	send(packet{0x1d}.ints(0))
	peerPackets(t, a, 0x2f, 14)
	send(packet{0x1d}.ints(0))
	peerPackets(t, a, 37)
	if !a.sitting {
		t.Fatal("duplicate sit toggled stance")
	}
	send(packet{0x1d}.ints(1))
	peerPackets(t, a, 0x2f, 14)
	if a.sitting {
		t.Fatal("still sitting")
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, b, 0x2f, 0x2f)
	send(packet{0x4a}.ints(200, -1))
	both(packet{0x62}.ints(1, 200, -1, 0))
	send(packet{0x4b}.ints(16000, 1))
	both(packet{0x63}.ints(1, 16000, 0).bytes(0))
	if a.selected.Heading != 16000 {
		t.Fatal(a.selected.Heading)
	}
	send(packet{0x4a}.ints(16000, 1))
	both(packet{0x62}.ints(1, 16000, 1, 0))
	a.auto = &npc{}
	send(packet{0x4b}.ints(30000, 1))
	both(packet{0x63}.ints(1, 16000, 0).bytes(0))
	a.auto = nil
	if a.rotating || a.selected.Heading != 16000 {
		t.Fatal("rotation overrode combat")
	}
	for _, p := range []packet{{0x1d}, {0x1b}, {0x4a}, {0x4b}, packet{0x1b}.ints(14), packet{0x1d}.ints(2)} {
		send(p)
		peerPackets(t, a, 37)
	}
	if len(b.inbox) != 0 {
		t.Fatal("invalid broadcast")
	}
}

func TestWhisperButton(t *testing.T) {
	a, b := peerPair(t)
	other := &play{game: a.game, selected: &character{ObjectID: 3, Name: "Three"}}
	other.enter()
	defer other.leave()
	if err := a.process(t.Context(), packet{0x38}.text("Привет").ints(2).text("tWo")); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	if got := peerPackets(t, b, 0x4a)[0]; !bytes.Equal(got, packet{0x4a}.ints(1, 2).text("One").text("Привет")) {
		t.Fatal(got)
	}
	peerPackets(t, a, 0x4a)
	if len(other.inbox) > 0 {
		t.Fatal("whisper leaked")
	}
}

func TestCommunityButton(t *testing.T) {
	a, _ := peerPair(t)
	for _, req := range []packet{packet{0x57}.ints(0), packet{0x21}.text("_bbsloc"), packet{0x21}.text("_bbsclan")} {
		if err := a.process(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		p := peerPackets(t, a, 0x6e, 0x6e, 0x6e)
		for i, id := range []string{"101", "102", "103"} {
			if p[i][1] != 1 || !bytes.Contains(p[i], packet{}.text(id + "\b")[:8]) {
				t.Fatal(id)
			}
		}
	}
}

func TestChatButtons(t *testing.T) {
	a, b := peerPair(t)
	b.actor.here.Store(&presence{point{x: 5000}, 1})
	for _, kind := range []int32{1, 8} {
		if err := a.process(t.Context(), packet{0x38}.text("Привет").ints(kind)); err != nil {
			t.Fatal(err)
		}
		if err := b.socialTick(); err != nil {
			t.Fatal(err)
		}
		for _, s := range []*play{a, b} {
			got := peerPackets(t, s, 0x4a)[0]
			if !bytes.Equal(got, packet{0x4a}.ints(1, kind).text("One").text("Привет")) {
				t.Fatal(got)
			}
		}
	}
	if err := a.process(t.Context(), packet{0x38}.text("Личное").ints(2).text("Offline")); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, a, 0x64)
	if len(b.inbox) != 0 {
		t.Fatal("offline whisper leaked")
	}
}

func TestBlockedMovementButton(t *testing.T) {
	a, _ := peerPair(t)
	start := position(a.selected)
	a.move = motion{start: time.Now().Add(time.Minute), path: []point{start, {x: 20}}, remaining: []point{{x: 50}}, dirty: true}
	a.picking = 75
	if err := a.process(t.Context(), packet{0x1b}.ints(2)); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, a, 37)
	if len(a.move.path) == 0 {
		t.Fatal("gesture stopped movement")
	}
	if err := a.process(t.Context(), packet{0x36}.ints(90000, -80000, 1, 77)); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, a, 0x47)
	if position(a.selected) != start || a.selected.Heading != 0 || len(a.move.path) > 0 || len(a.move.remaining) > 0 || a.picking != 0 {
		t.Fatal("bad stop")
	}
}
