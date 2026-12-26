package interlude

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChatGeneral(t *testing.T) {
	text := "Привет, мир!"
	msg := packet{}.text(text).ints(0)
	got, tail := readText(msg, 105)
	if got != text || len(tail) != 4 {
		t.Fatal(got)
	}
	for _, bad := range []packet{{65}, {0, 216, 0, 0}, packet{}.text("hello\n"), packet{}.text(strings.Repeat("а", 106))} {
		if v, _ := readText(bad, 105); v != "" {
			t.Fatal(v)
		}
	}
	g := new(Game)
	newSession := func(x int32) *play {
		s := &play{game: g, life: life{actor: &participant{}}}
		s.actor.here.Store(&presence{point{x: x}, 1})
		s.joinChat()
		return s
	}
	a, b, c := newSession(0), newSession(1249), newSession(1251)
	g.broadcast(a.actor, point{}, msg)
	if len(a.inbox) != 0 || len(b.inbox) != 1 || len(c.inbox) != 0 || !bytes.Equal(<-b.inbox, msg) {
		t.Fatal("range")
	}
	b.leave()
	if len(g.chat) != 2 {
		t.Fatal("stale recipient")
	}
}

func TestStartingVisibility(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires Living Worlds pack")
	}
	_, err := os.Stat(filepath.Join(root, "data", "html"))
	html := err == nil
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for id, v := range p.classes {
		for _, pt := range v.points {
			helper, mobs := false, 0
			p.npcs.near(cellID(pt), func(n *npc) {
				switch n.data.ID {
				case 18342:
					mobs++
				case 30009, 30019, 30131, 30400, 30530, 30575:
					helper = true
					if html && n.data.pages[0] == "" {
						t.Errorf("missing page %d", n.data.ID)
					}
				}
			})
			if !helper || mobs == 0 {
				t.Errorf("class %d at %v helper %t gremlins %d", id, pt, helper, mobs)
			}
		}
	}
}
