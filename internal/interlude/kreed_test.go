package interlude

import (
	"bytes"
	"context"
	"net"
	"testing"
)

type kreedSink struct {
	net.Conn
	frames [][]byte
}

func (w *kreedSink) Write(b []byte) (int, error) {
	w.frames = append(w.frames, bytes.Clone(b))
	return len(b), nil
}

func TestKreedNoQuest(t *testing.T) {
	n := &npc{id: 42, data: &npcData{ID: 31361, Type: "Folk"}}
	sink := &kreedSink{}
	s := &play{stream: &stream{Conn: sink}, game: &Game{}, target: n.id, visible: map[int32]*npc{n.id: n}}
	s.game.stories = stories{"noquest": "empty"}
	s.inside = true
	s.actor = &participant{id: 7, owner: "qa"}
	s.selected = &character{ObjectID: 7, OwnerName: "qa"}
	s.user = "qa"
	s.health = 1
	s.page = `<a action="bypass Script">`
	for _, src := range []*npc{nil, n} {
		sink.frames = nil
		s.pageSource = src
		if err := s.process(context.Background(), packet{0x21}.text("Script")); err != nil {
			t.Fatal(err)
		}
		frames := sink.frames
		if src == nil {
			if len(frames) != 1 || !bytes.Equal(frames[0], []byte{3, 0, 37}) {
				t.Fatal(frames)
			}
		} else {
			want := packet{15}.ints(n.id).text("empty").ints(0)
			if len(frames) != 2 || len(frames[0]) != len(want)+2 || !bytes.Equal(frames[0][2:], want) || !bytes.Equal(frames[1], []byte{3, 0, 37}) {
				t.Fatal(frames)
			}
		}
		if (src == n) != (s.page == "empty") || s.journal != (journal{}) {
			t.Fatal(s.page)
		}
	}

	for _, cmd := range []string{"Script", "npc_42_Script " + knightName} {
		sink.frames = nil
		if err := s.process(context.Background(), packet{0x21}.text(cmd)); err != nil || len(sink.frames) != 1 || s.page != "empty" {
			t.Fatal(cmd, err, sink.frames)
		}
	}
	s.page = `<a action="bypass -h Script">`
	s.selected.PosX = 251
	if err := s.process(context.Background(), packet{0x21}.text("Script")); err != nil || s.page == "empty" {
		t.Fatal(err, s.page)
	}
}
