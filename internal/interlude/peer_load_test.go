package interlude

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"
	"testing"
	"time"
)

type peerEvent struct {
	packet
	at time.Time
}
type loadPeer struct {
	*stream
	id, skill int32
	events    chan peerEvent
}

func (c loadPeer) expect(t *testing.T, op byte) peerEvent {
	t.Helper()
	select {
	case e, ok := <-c.events:
		if !ok || e.packet[0] != op {
			t.Fatalf("peer %d expected %x, got %x", c.id, op, e.packet)
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatalf("peer %d timeout waiting for %x", c.id, op)
		return peerEvent{}
	}
}

func joinLoadPeer(t *testing.T, g *Game, id int32, wg *sync.WaitGroup) loadPeer {
	t.Helper()
	server, client := net.Pipe()
	deadline := time.Now().Add(35 * time.Second)
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	for _, conn := range []net.Conn{server, client} {
		if err := conn.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
	c := loadPeer{&stream{Conn: client}, id, 1010, make(chan peerEvent, 128)}
	if id%2 == 0 {
		c.skill = 1040
	}
	s := &play{inside: true, game: g, stream: &stream{Conn: server},
		selected: &character{ObjectID: id, Name: fmt.Sprintf("Peer%d", id), PosX: regionX + 8 + id*10, PosY: regionY + 8}}
	ctx := t.Context()
	wg.Go(func() {
		defer func() { _ = server.Close() }()
		s.enter()
		s.learned = []skillDefinition{shieldSkill(c.skill)}
		defer s.leave()
		for {
			msg, err := s.readFrom(routeReader{s, deadline})
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
				return
			}
			if err == nil {
				err = s.process(ctx, msg)
			}
			if err != nil {
				t.Errorf("server %d: %v", id, err)
				return
			}
		}
	})
	wg.Go(func() {
		defer close(c.events)
		for {
			p, err := c.read()
			if errors.Is(err, io.ErrClosedPipe) || errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Errorf("client %d: %v", id, err)
				return
			}
			switch p[0] {
			case 3, 0x48, 0x6d, 0xa6, 0x76, 0x7f, 37, 0x49:
				// The other nine pairs are also visible. Keep all events involving
				// this client, including the cast start at the receiving end.
				if p[0] == 0x48 && len(p) == 53 && int32(le.Uint32(p[1:])) != id && int32(le.Uint32(p[5:])) != id {
					continue
				}
				if p[0] == 0x76 && len(p) == 21 && int32(le.Uint32(p[1:])) != id && int32(le.Uint32(p[17:])) != id {
					continue
				}
				select {
				case c.events <- peerEvent{p, time.Now()}:
				default:
					t.Errorf("peer %d event overflow", id)
					return
				}
			}
		}
	})
	return c
}

// Use real cast timers and the idle world loop. Synthetic characters enter directly
// without a login handshake or database. Ten casters rotate targets between three waves.
func TestPeerShieldLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("real-time cast and reuse timers")
	}
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, mp: 80, pSpeed: 300, mSpeed: 333, pDef: 100, mods: mods, run: 120, walk: 60}
	g := &Game{gamePack: gamePack{classes: roster{0: cls}, mods: mods, geo: geo, npcs: cells{point{}: nil}}}
	const pairs = 10
	var clients [2 * pairs]loadPeer
	var wg sync.WaitGroup
	t.Cleanup(wg.Wait) // Runs after all pipe cleanups, including on early failures.
	for i := range clients {
		clients[i] = joinLoadPeer(t, g, int32(i+1), &wg)
	}
	for _, c := range clients {
		seen := map[uint32]bool{uint32(c.id): true}
		for range len(clients) - 1 {
			id := le.Uint32(c.expect(t, 3).packet[17:])
			if id == 0 || id > uint32(len(clients)) || seen[id] {
				t.Fatalf("peer %d invalid visibility %d", c.id, id)
			}
			seen[id] = true
		}
	}
	var selections, casts []time.Duration
	var next time.Time
	for round := range 3 {
		time.Sleep(time.Until(next))
		var start [pairs]time.Time
		target := func(i int) loadPeer { return clients[pairs+(i+round)%pairs] }
		for i, c := range clients[:pairs] {
			start[i] = time.Now()
			if err := c.send(packet{4}.ints(target(i).id, 0, 0, 0).bytes(0)); err != nil {
				t.Fatal(err)
			}
		}
		for i, c := range clients[:pairs] {
			e := c.expect(t, 0xa6)
			if le.Uint32(e.packet[1:]) != uint32(target(i).id) {
				t.Fatalf("wrong selection for %d", c.id)
			}
			selections = append(selections, e.at.Sub(start[i]))
		}
		for i, c := range clients[:pairs] {
			start[i] = time.Now()
			if err := c.send(packet{0x2f}.ints(c.skill, 0).bytes(0)); err != nil {
				t.Fatal(err)
			}
		}
		// Start the next wave only after every announced cooldown.
		for i, c := range clients[:pairs] {
			cast := c.expect(t, 0x48)
			want := packet{0x76}.ints(c.id, c.skill, 1, 1, target(i).id)
			if got := c.expect(t, 0x76).packet; !bytes.Equal(got, want) {
				t.Fatalf("caster launch %x want %x", got, want)
			}
			ms := int32(le.Uint32(cast.packet[17:]))
			if gauge := c.expect(t, 0x6d); ms <= 0 || !bytes.Equal(gauge.packet, packet{0x6d}.ints(0, ms, ms)) {
				t.Fatal("wrong cast duration", ms)
			}
			reuse := time.Duration(le.Uint32(cast.packet[21:])) * time.Millisecond
			if reuse != 5*time.Second {
				t.Fatalf("unexpected reuse %s", reuse)
			}
			if end := cast.at.Add(reuse); end.After(next) {
				next = end
			}
		}
		for i, c := range clients[:pairs] {
			dst := target(i)
			if got := dst.expect(t, 0x48).packet; !bytes.HasPrefix(got, packet{0x48}.ints(c.id, dst.id, c.skill)) {
				t.Fatalf("recipient got %x", got)
			}
			want := packet{0x76}.ints(c.id, c.skill, 1, 1, dst.id)
			if got := dst.expect(t, 0x76).packet; !bytes.Equal(got, want) {
				t.Fatalf("target launch %x want %x", got, want)
			}
			e := dst.expect(t, 0x7f)
			if len(e.packet) != 13 || !bytes.Equal(e.packet[:9], packet{0x7f}.short(1).ints(c.skill).short(1)) {
				t.Fatalf("peer %d effects %x", dst.id, e.packet)
			}
			casts = append(casts, e.at.Sub(start[i]))
		}
	}
	shutdown := time.Now()
	for _, c := range clients {
		_ = c.Close()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("session loops did not exit")
	}
	if len(g.chat) != 0 {
		t.Fatalf("%d participants left", len(g.chat))
	}
	for _, c := range clients {
		if len(c.events) != 0 {
			t.Fatalf("peer %d unexpected extra events", c.id)
		}
	}
	t.Logf("sessions=%d remaining=%d shutdown=%s", len(clients), len(g.chat), time.Since(shutdown))
	for name, samples := range map[string][]time.Duration{"select": selections, "effect": casts} {
		slices.Sort(samples)
		t.Logf("%s n=%d p50=%s p95=%s max=%s", name, len(samples), samples[(len(samples)-1)/2], samples[(len(samples)*95-1)/100], samples[len(samples)-1])
	}
}
