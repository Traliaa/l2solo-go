package interlude

import (
	"errors"
	"testing"
)

func TestManorRequestBeforeEnterWorld(t *testing.T) {
	c := &character{ObjectID: 42, Name: "Tester"}
	s := &play{selected: c}
	for range 2 {
		if err := s.process(t.Context(), packet{0xd0, 0x08, 0x00}); err != nil {
			t.Fatalf("746 requests the manor list during loading: %v", err)
		}
		if s.inside || s.selected != c {
			t.Fatal("manor request changed admission state")
		}
	}
	for _, invalid := range []packet{{0xd0}, {0xd0, 8}, {0xd0, 8, 1}, {0xd0, 9, 0}, {0xd0, 8, 0, 0}, {13, 0, 0, 0, 0}, {0x0f}} {
		if err := s.process(t.Context(), invalid); !errors.Is(err, errPacket) || s.inside || s.selected != c {
			t.Fatalf("invalid transition %x: %v", invalid, err)
		}
	}
}
