package interlude

import (
	"bytes"
	"net"
	"sync"
	"testing"
	"time"
)

func peerPair(t *testing.T) (*play, *play) {
	t.Helper()
	mods := &statMods{}
	cls := template{hp: 100, mp: 80, pSpeed: 300, mSpeed: 333, mods: mods, run: 120, walk: 60}
	g := &Game{gamePack: gamePack{classes: roster{0: cls}, mods: mods}}
	join := func(id int32, name string) *play {
		s := &play{inside: true, game: g, selected: &character{ObjectID: id, Name: name, PosX: id * 10}, stream: &stream{Conn: &packetSink{}}}
		s.enter()
		t.Cleanup(s.leave)
		return s
	}
	return join(1, "One"), join(2, "Two")
}
func peerPackets(t *testing.T, s *play, want ...byte) []packet {
	t.Helper()
	buf := &s.Conn.(*packetSink).buf
	var frames []packet
	var ops []byte
	for buf.Len() > 0 {
		prefix := buf.Next(2)
		if len(prefix) != 2 {
			t.Fatal("short header")
		}
		size := int(le.Uint16(prefix)) - 2
		if size < 1 || size > buf.Len() {
			t.Fatal("bad frame size", size)
		}
		msg := bytes.Clone(buf.Next(size))
		frames = append(frames, msg)
		ops = append(ops, msg[0])
	}
	if !bytes.Equal(ops, want) {
		t.Fatalf("opcodes %x want %x", ops, want)
	}
	return frames
}
func syncPlayers(t *testing.T, players ...*play) {
	t.Helper()
	for _, s := range players {
		if err := s.syncPeers(); err != nil {
			t.Fatal(err)
		}
	}
}
func clickPlayer(t *testing.T, s *play, id int32) {
	t.Helper()
	if err := s.action(packet{4}.ints(id, 0, 0, 0).bytes(0), time.Now()); err != nil {
		t.Fatal(err)
	}
}
func TestPeerPackets(t *testing.T) {
	a, b := peerPair(t)
	var sword held
	sword.EquippedSlot = 7
	sword.ItemID = 42
	sword.ObjectID = 99999
	b.bags = map[int32]bag{2: {sword}}
	clickPlayer(t, a, 2)
	peerPackets(t, a, 37)
	syncPlayers(t, a, b, a)
	peerPackets(t, b, 3)
	info := peerPackets(t, a, 3)[0]
	if le.Uint32(info[17:]) != 2 || readPoint(info[1:]) != position(b.selected) {
		t.Fatal("wrong peer")
	}
	name, rest := readName(info[21:])
	if name != "Two" || len(rest) != 304 || le.Uint32(rest[20:]) != 42 || le.Uint32(rest[48:]) != 42 {
		t.Fatal("public appearance", name, len(rest))
	}
	syncPlayers(t, a, b)
	peerPackets(t, a)
	clickPlayer(t, a, 2)
	frames := peerPackets(t, a, 0x61, 0xa6, 14)
	if a.target != 2 || !bytes.Equal(frames[1], packet{0xa6}.ints(2).short(0).ints(0)) || !bytes.Equal(frames[2], packet{14}.ints(2, 2, 10, 100, 9, 100)) {
		t.Fatal("target or hp")
	}
	syncPlayers(t, a, b)
	peerPackets(t, b, 0x29)
	clickPlayer(t, a, 2)
	peerPackets(t, a, 0x61)
	if err := a.action(packet{10}.ints(2, 0, 0, 0).bytes(0), time.Now()); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, a, 37)
	if a.auto != nil || len(a.pending) != 0 || b.health != 100 {
		t.Fatal("unexpected attack")
	}
	b.health = 75
	syncPlayers(t, b, a)
	if le.Uint32(peerPackets(t, a, 14)[0][21:]) != 75 {
		t.Fatal("stale HP")
	}
	b.move.path = []point{{x: 20}, {x: 21}}
	syncPlayers(t, b, a)
	peerPackets(t, a, 1)
	b.move.path = nil
	b.selected.PosX = 21
	syncPlayers(t, b, a)
	peerPackets(t, a, 0x61)
	clickPlayer(t, a, 1)
	peerPackets(t, a, 0xa6, 0x29)
	if a.target != 1 {
		t.Fatal("self")
	}
	a.visible = map[int32]*npc{3: {id: 3, data: &npcData{Type: "Merchant"}}}
	clickPlayer(t, a, 3)
	peerPackets(t, a, 0xa6, 0x29)
	if a.target != 3 {
		t.Fatal("NPC")
	}
	b.leave()
	syncPlayers(t, a)
	if a.target != 3 {
		t.Fatal("peer exit cleared NPC")
	}
}
func TestPeerRemoval(t *testing.T) {
	for _, reason := range []string{"logout", "death", "range", "revive", "relogin", "height", "viewer moves"} {
		t.Run(reason, func(t *testing.T) {
			a, b := peerPair(t)
			syncPlayers(t, b, a)
			clickPlayer(t, a, 2)
			peerPackets(t, a, 3, 0x61, 0xa6, 14)
			switch reason {
			case "logout":
				b.leave()
			case "death":
				b.health = 0
			case "range":
				b.selected.PosX = 4096
			case "revive":
				b.health = 0
				syncPlayers(t, b)
				b.health = 65
			case "relogin":
				b.leave()
				b.enter()
			case "height":
				b.selected.PosZ = 3001
			case "viewer moves":
				a.selected.PosX = -2049
			}
			syncPlayers(t, b, a)
			if a.target != 0 {
				t.Fatal("retained target")
			}
			switch reason {
			case "death":
				peerPackets(t, a, 0x2a, 3)
			case "height":
				peerPackets(t, a, 0x2a, 0x61)
			case "relogin", "revive":
				peerPackets(t, a, 0x2a, 0x12, 3)
				clickPlayer(t, a, 2)
				if a.target != 2 {
					t.Fatal("new session")
				}
				return
			default:
				peerPackets(t, a, 0x2a, 0x12)
			}
			clickPlayer(t, a, 2)
			peerPackets(t, a, 37)
			if a.target != 0 {
				t.Fatal("invalid selection")
			}
		})
	}
}
func TestConcurrentPeerSync(t *testing.T) {
	a, b := peerPair(t)
	var wg sync.WaitGroup
	for _, s := range []*play{a, b} {
		wg.Go(func() {
			for i := range 80 {
				s.selected.PosX = int32(i * 100)
				if err := s.syncPeers(); err != nil {
					t.Error(err)
					return
				}
				if i%10 == 0 {
					s.leave()
					s.enter()
				}
			}
			s.leave()
		})
	}
	wg.Wait()
}

// Exercise the actual idle world loop. Neither client has to move or chat to
// discover the other. The test starts with already entered, independent sessions.
func TestPeerWorldLoop(t *testing.T) {
	a, b := peerPair(t)
	a.game.npcs = cells{point{}: nil}
	deadline := time.Now().Add(5 * time.Second)
	attach := func(s *play) *stream {
		server, client := net.Pipe()
		if err := client.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		if err := server.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		s.stream = &stream{Conn: server}
		done := make(chan struct{})
		t.Cleanup(func() { _ = client.Close(); _ = server.Close(); <-done })
		go func() {
			defer close(done)
			defer s.leave()
			for {
				msg, err := s.readFrom(routeReader{s, deadline})
				if err != nil {
					return
				}
				if err = s.process(t.Context(), msg); err != nil {
					t.Error(err)
					return
				}
			}
		}()
		return &stream{Conn: client}
	}
	read := func(c *stream, op byte) packet {
		t.Helper()
		p, err := c.read()
		if err != nil || len(p) == 0 || p[0] != op {
			t.Fatalf("expected %x, got %x (%v)", op, p, err)
		}
		return p
	}
	first, second := attach(a), attach(b)
	if le.Uint32(read(first, 3)[17:]) != 2 || le.Uint32(read(second, 3)[17:]) != 1 {
		t.Fatal("wrong character")
	}
	if err := first.send(packet{4}.ints(2, 0, 0, 0).bytes(0)); err != nil {
		t.Fatal(err)
	}
	read(first, 0x61)
	read(first, 0xa6)
	read(first, 14)
	read(second, 0x29)
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	read(first, 0x2a)
	read(first, 0x12)
}
