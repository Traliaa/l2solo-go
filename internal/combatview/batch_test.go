package combatview

import (
	"bytes"
	"math"
	"testing"
)

func TestCoordinates(t *testing.T) {
	for v, w := range map[int32]int32{-97: -2, -96: -1, -95: -1, -1: -1, 0: 0, 95: 0, 96: 1, math.MinInt32: -22369622, math.MaxInt32: 22369621} {
		if got := At(v, v, v); got != (Sector{w, w, w}) {
			t.Errorf("%d: %v", v, got)
		}
	}
}

func TestUnion(t *testing.T) {
	var b Batch
	b.Reset()
	b.Add(Sector{}, Sector{}, nil)
	var observers []Sector
	for x := int32(-5); x <= 5; x++ {
		for y := int32(-2); y <= 2; y++ {
			for z := int32(-2); z <= 2; z++ {
				s := Sector{x, y, z}
				observers = append(observers, s)
				b.Watch(s)
				b.Watch(s)
			}
		}
	}
	pairs := [][2]Sector{{{}, {}}, {{-1, 0, 0}, {1, 0, 0}}, {{-4, 1, -1}, {4, -1, 1}}, {{1, 1, 1}, {0, 0, 0}}}
	for i, p := range pairs {
		data := []byte{byte(i), 42}
		b.Add(p[0], p[1], data)
		data[0] = 255
	}
	for _, s := range observers {
		var want []byte
		for i, p := range pairs {
			for _, a := range p {
				if math.Abs(float64(s.x-a.x)) <= 1 && math.Abs(float64(s.y-a.y)) <= 1 && math.Abs(float64(s.z-a.z)) <= 1 {
					want = append(want, byte(i), 42)
					break
				}
			}
		}
		if got := b.Bytes(s); !bytes.Equal(got, want) || cap(got) != len(got) {
			t.Fatalf("%v: %v want %v", s, got, want)
		}
	}
	b.Next()
	b.Add(Sector{}, Sector{}, []byte{9})
	if !bytes.Equal(b.Bytes(Sector{}), []byte{9}) || len(b.Bytes(Sector{4, 0, 0})) != 0 {
		t.Fatal("old frame")
	}
	b.Reset()
	b.Watch(Sector{4, 0, 0})
	b.Add(Sector{}, Sector{4, 0, 0}, []byte{7})
	if len(b.Bytes(Sector{})) != 0 || !bytes.Equal(b.Bytes(Sector{4, 0, 0}), []byte{7}) {
		t.Fatal("stale audience")
	}
}

func TestCompact(t *testing.T) {
	if Compact(-65, -64, 63) != (Sector{-2, -1, 0}) || Compact(64, 127, 128) != (Sector{1, 1, 2}) {
		t.Fatal("wrong compact boundaries")
	}
}
