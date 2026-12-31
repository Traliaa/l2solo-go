package interlude

import (
	"bytes"
	"testing"
)

func TestAllyCrestWire(t *testing.T) {
	for n := 0; n <= 192; n++ {
		image := bytes.Repeat([]byte{0xdb}, n)
		request := append([]byte{0x87, byte(n), 0, 0, 0}, image...)
		got, large := parseAllyCrest(request)
		if large || got == nil || !bytes.Equal(got, image) {
			t.Fatalf("upload size %d", n)
		}
		reply := allyCrestPacket(0x12345678, got)
		want := append([]byte{0xae, 0x78, 0x56, 0x34, 0x12, byte(n), 0, 0, 0}, image...)
		if n > 0 {
			got[0] = 0
		}
		if !bytes.Equal(reply, want) {
			t.Fatalf("reply size %d: %x", n, reply)
		}
	}
	for _, b := range [][]byte{nil, {0x87, 0, 0, 0}, {0x88, 0, 0, 0, 0}, {0x87, 0xff, 0xff, 0xff, 0xff}, {0x87, 1, 0, 0, 0}, {0x87, 0, 0, 0, 0, 1}, {0x87, 1, 0, 0, 0, 1, 2}} {
		if image, large := parseAllyCrest(b); image != nil || large {
			t.Fatalf("invalid request %x", b)
		}
	}
	for _, b := range [][]byte{{0x87, 193, 0, 0, 0}, {0x87, 0, 1, 0, 0}} {
		if image, large := parseAllyCrest(b); image != nil || !large {
			t.Fatalf("oversized request %x", b)
		}
	}
	if !bytes.Equal(allyCrestPacket(1, nil), []byte{0xae, 1, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("missing texture")
	}
}
