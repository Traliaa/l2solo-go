package interlude

import (
	"bytes"
	"sync"
	"testing"
)

func TestPeerIndexMatchesFullScan(t *testing.T) {
	g := &Game{}
	s := &play{game: g, selected: &character{ObjectID: 1, PosX: -1, PosY: 2048, PosZ: -12000}}
	center := cellID(position(s.selected))
	var actors []*participant
	check := func() {
		t.Helper()
		got := s.nearbyPeers()
		for _, a := range actors {
			v := a.view.Load()
			want := v != nil && a.id != s.selected.ObjectID && nearCell(center, cellID(v.point))
			peer, ok := got[a.id]
			if ok != want || ok && (peer.actor != a || peer.view != v) {
				t.Fatalf("id %d: visible=%t want %t", a.id, ok, want)
			}
			delete(got, a.id)
		}
		if len(got) != 0 {
			t.Fatal("unexpected actors", len(got))
		}
	}
	for x := -2; x <= 2; x++ {
		for y := -2; y <= 2; y++ {
			for z := -2; z <= 2; z++ {
				a := &participant{id: int32(len(actors) + 1)}
				actors = append(actors, a)
				g.visibility.publish(a, &peerView{point: point{-1 + int32(x)*2048, 2048 + int32(y)*2048, -12000 + int32(z)*2000}})
			}
		}
	}
	check()
	for i, a := range actors {
		g.visibility.publish(a, &peerView{point: position(s.selected), dead: i%2 == 0})
		check()
	}
	for i, a := range actors {
		if i%2 == 0 {
			g.visibility.publish(a, &peerView{point: point{8192, 0, 5000}})
		}
		g.visibility.publish(a, nil)
		check()
	}
	if len(g.visibility.cells) != 0 {
		t.Fatal("empty buckets retained")
	}
}

func TestPeerIndexConcurrentMovement(t *testing.T) {
	g := &Game{}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			a := &participant{id: int32(i + 1)}
			s := &play{game: g, selected: &character{ObjectID: a.id}}
			for j := range 300 {
				g.visibility.publish(a, &peerView{point: point{x: int32(j%4) * 2048}})
				for id, p := range s.nearbyPeers() {
					if id == a.id || p.view == nil || !nearCell(cellID(point{}), cellID(p.view.point)) {
						t.Error("inconsistent snapshot")
						return
					}
				}
				if j%7 == 0 {
					g.visibility.publish(a, nil)
				}
			}
			g.visibility.publish(a, nil)
		})
	}
	wg.Wait()
	if len(g.visibility.cells) != 0 {
		t.Fatal("stale registration")
	}
}

func TestPeerPacketLayout(t *testing.T) {
	fields := []int32{-1, 1<<31 - 1, -1 << 31, 0, 35, 100, -77}
	for op, n := range map[byte]int{0x29: 6, 0x2a: 5, 1: 7, 0x12: 2, 0x61: 5, 14: 6} {
		want := packet{op}.ints(fields[:n]...)
		got := peerPacket(op, fields[:n]...)
		other := peerPacket(op, fields[:n]...)
		other[1]++
		if !bytes.Equal(got, want) {
			t.Fatalf("op %x got %x want %x", op, got, want)
		}
	}
}

func TestPeerIndexCellTransitions(t *testing.T) {
	a, b := peerPair(t)
	syncPlayers(t, b, a)
	peerPackets(t, a, 3)
	for i := range 6 {
		b.selected.PosX++
		b.publishPeer()
		syncPlayers(t, a)
		peerPackets(t, a, 0x61)
		if a.peers[b.selected.ObjectID].view.x != b.selected.PosX {
			t.Fatal("stale position", i)
		}
	}
	b.selected.PosX = 4096
	b.publishPeer()
	syncPlayers(t, a)
	peerPackets(t, a, 0x12)
	syncPlayers(t, a)
	peerPackets(t, a)
	b.selected.PosX = 2048
	b.publishPeer()
	syncPlayers(t, a)
	peerPackets(t, a, 3)
	b.leave()
	syncPlayers(t, a)
	peerPackets(t, a, 0x12)
	if len(a.peers) != 0 || len(a.sparePeers) != 0 {
		t.Fatal("retained departed player")
	}
}

func BenchmarkPeerTargetPacket(b *testing.B) {
	for _, name := range []string{"append", "fixed"} {
		b.Run(name, func(b *testing.B) {
			out := make([]packet, 100)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if name == "fixed" {
					out[i%100] = peerPacket(0x29, int32(i), 2, 3, 4, -5, 0)
				} else {
					out[i%100] = packet{0x29}.ints(int32(i), 2, 3, 4, -5, 0)
				}
			}
			if len(out[0]) != 25 {
				b.Fatal("bad length")
			}
		})
	}
}
