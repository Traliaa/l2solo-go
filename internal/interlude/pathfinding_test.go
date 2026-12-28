package interlude

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

func wallTerrain(t *testing.T) *region {
	t.Helper()
	b := []byte{1}
	for i := range 64 {
		mask := byte(15)
		if i/8 == 3 && i%8 >= 2 && i%8 <= 5 {
			mask = 0
		}
		if i/8 == 2 && i%8 >= 2 && i%8 <= 5 {
			mask = 14
		}
		if i/8 == 4 && i%8 >= 2 && i%8 <= 5 {
			mask = 13
		}
		if i/8 == 3 && i%8 == 1 {
			mask = 11
		}
		if i/8 == 3 && i%8 == 6 {
			mask = 7
		}
		b = cell(b, -4000, mask)
	}
	r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRouteAroundWall(t *testing.T) {
	r := wallTerrain(t)
	from, to := point{regionX + 24, regionY + 56, -4000}, point{regionX + 107, regionY + 56, -4000}
	if r.canMoveToTarget(from, to, geoPolicy{}) {
		t.Fatal("crossed wall")
	}
	path := r.destinations(from, to)
	if len(path) < 2 || path[len(path)-1] != to {
		t.Fatal(path)
	}
	for _, turn := range path {
		if !r.canMoveToTarget(from, turn, geoPolicy{}) {
			t.Fatal(from, turn, path)
		}
		from = turn
	}
}

func TestRouteReaderPreservesPartialFrame(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	defer func() { _ = server.Close(); _ = client.Close() }()
	deadline := time.Now().Add(3 * time.Second)
	if err = client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err = server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	c := character{ObjectID: 123, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}
	s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}, stream: &stream{Conn: server}}
	s.move.remaining = []point{{spawnX + 12, spawnY, spawnZ}, {spawnX + 12, spawnY + 16, spawnZ}}
	if s.nextSegment(time.Now()) == nil {
		t.Fatal("no first segment")
	}
	done := make(chan error, 1)
	go func() {
		msg, e := s.readFrom(routeReader{&s, deadline})
		if e == nil && !bytes.Equal(msg, []byte{9}) {
			e = errPacket
		}
		done <- e
	}()
	if _, err = client.Write([]byte{3}); err != nil {
		t.Fatal(err)
	}
	var frame [31]byte
	if _, err = io.ReadFull(client, frame[:]); err != nil {
		t.Fatal(err)
	}
	if frame[2] != 1 || int32(le.Uint32(frame[11:])) != spawnY+16 {
		t.Fatal(frame)
	}
	if _, err = client.Write([]byte{0, 9}); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
