package interlude

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"testing/iotest"
	"time"

	"filippo.io/bigmod"
	"l2solo/internal/storage"
)

func TestFrames(t *testing.T) {
	c, err := legacyCipher(initKey[:])
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	msg := []byte{11, 1, 2, 3, 4}
	for range 2 {
		if err := send(&buf, c, msg, false); err != nil {
			t.Fatal(err)
		}
	}
	stream := iotest.OneByteReader(&buf)
	for range 2 {
		b, err := readPacket(stream, c)
		if err != nil || !bytes.HasPrefix(b, msg) {
			t.Fatal(b, err)
		}
	}
	for _, raw := range [][]byte{{0, 0}, {9, 0}, {10, 0}, {11, 0}, {2, 3}, make([]byte, 10)} {
		if len(raw) == 10 {
			raw[0] = 10
		}
		if _, err := readPacket(bytes.NewReader(raw), c); err == nil {
			t.Fatal("accepted invalid frame")
		}
	}
}

func TestDirectoryFormat(t *testing.T) {
	rows := []storage.InterludeServersRow{{ID: 1, Address: "192.0.2.3", Port: 7777}, {ID: 255, Address: "127.0.0.1", Port: 65535}}
	b, err := serverList(rows)
	if err != nil || len(b) != 48 || !bytes.Equal(b[:12], []byte{4, 2, 1, 1, 192, 0, 2, 3, 97, 30, 0, 0}) || b[18] != 0 || b[24] != 255 || b[39] != 0 {
		t.Fatal(b, err)
	}
	if b, err := serverList(nil); err != nil || len(b) != 6 || b[1] != 0 {
		t.Fatal(b, err)
	}
	rows[0].ID = 256
	if _, err := serverList(rows); err == nil {
		t.Fatal("ID truncated")
	}
}

func TestHandshakeAndShutdown(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, ln, nil) }()
	for pass := range 2 {
		conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var frame [194]byte
		if _, err := io.ReadFull(conn, frame[:]); err != nil {
			t.Fatal(err)
		}
		b := frame[2:]
		c, _ := legacyCipher(initKey[:])
		transform(b, c.Decrypt)
		key := le.Uint32(b[184:])
		for i := 180; i >= 4; i -= 4 {
			word := le.Uint32(b[i:]) ^ key
			le.PutUint32(b[i:], word)
			key -= word
		}
		if le.Uint16(frame[:]) != 194 || b[0] != 0 || le.Uint32(b[5:]) != 0xc621 {
			t.Fatal("bad init")
		}
		c, _ = legacyCipher(b[153:169])
		msg := make([]byte, 21)
		msg[0] = 7
		copy(msg[1:5], b[1:5])
		if pass == 0 {
			msg[1] ^= 1
		}
		if err := send(conn, c, msg, false); err != nil {
			t.Fatal(err)
		}
		reply, err := readPacket(conn, c)
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 && !bytes.HasPrefix(reply, []byte{1, 21}) {
			t.Fatal("nonce mismatch accepted")
		}
		if pass == 1 && (reply[0] != 11 || !bytes.Equal(reply[1:5], b[1:5])) {
			t.Fatal("bad GGAuth")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not drain")
	}
}

func FuzzReadPacket(f *testing.F) {
	f.Add([]byte{10, 0, 1, 2, 3, 4, 5, 6, 7, 8})
	c, _ := legacyCipher(initKey[:])
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = readPacket(bytes.NewReader(b), c) })
}

func TestRequestAuthLoginLayouts(t *testing.T) {
	k, err := generateKey()
	if err != nil {
		t.Fatal(err)
	}
	seal := func(raw [128]byte) []byte {
		n, err := bigmod.NewNat().SetBytes(raw[:], k.modulus)
		if err != nil {
			t.Fatal(err)
		}
		return bigmod.NewNat().Exp(n, []byte{1, 0, 1}, k.modulus).Bytes(k.modulus)
	}
	var single, first, second [128]byte
	copy(single[94:], "FixtureUser")
	copy(single[108:], "testing-only")
	copy(first[78:], " Fixture ")
	copy(second[78:], " User ")
	copy(second[92:], "testing-only")
	one := append([]byte{0}, seal(single)...)
	two := append(append([]byte{0}, seal(first)...), seal(second)...)
	for _, b := range [][]byte{one, two, append(bytes.Clone(two), 1, 2, 3, 4)} {
		user, pw, err := k.credentials(b)
		if err != nil || user != "FixtureUser" || string(pw) != "testing-only" {
			t.Fatal("incorrect field layout")
		}
	}
	for _, b := range [][]byte{nil, one[:128], append([]byte{1}, one[1:]...), append(bytes.Clone(two[:129]), bytes.Repeat([]byte{255}, 128)...)} {
		_, _, err := k.credentials(b)
		if err == nil {
			t.Fatal("invalid request accepted")
		}
	}
}
