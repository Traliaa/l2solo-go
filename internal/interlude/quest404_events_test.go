package interlude

import (
	"context"
	"strings"
	"testing"
	"time"

	q404 "l2solo/internal/interlude/quest404"
)

// Test-only routing around a single play session. There is deliberately no
// registration in process, storyAction, the live journal or the combat loop.
const (
	accept404  = "Script Q00404_PathOfTheHumanWizard 30391-08.htm"
	feather404 = "Script Q00404_PathOfTheHumanWizard 30410-03.htm"
)

type route404 struct {
	session *play
	owner   characterKey
	source  *npc
	draw    func() int
	handle  func(q404.Event) (bool, error)
}

func (r *route404) owns(s *play) bool {
	return s != nil && r.session == s && s.inside && s.selected != nil && s.actor != nil &&
		s.user == r.owner.owner && s.selected.ObjectID == r.owner.id &&
		s.actor.id == r.owner.id && s.actor.owner == r.owner.owner
}

// Bind the displayed action to the actual NPC object, not just its template.
func (r *route404) show(n *npc) error {
	s := r.session
	r.source = nil
	if err := s.talk(n, 0); err != nil {
		return err
	}
	if s.page != "" && s.serviceNPC() == n {
		r.source = n
	}
	return nil
}

func (r *route404) packet(s *play, b packet) (bool, error) {
	if len(b) == 0 || !r.owns(s) {
		return false, nil
	}
	if b[0] != 0x21 {
		return false, s.process(s.ctx, b)
	}
	cmd, tail := readText(b[1:], 128)
	n := s.serviceNPC()
	if n == nil {
		return false, nil
	}
	switch n.data.ID {
	case 30391, 30410, 30409, 30411, 30412, 30413:
	default:
		return false, s.process(s.ctx, b)
	}
	if n != r.source || len(tail) != 0 || !strings.Contains(s.page, `"bypass `+cmd+`"`) {
		return false, nil
	}
	event := q404.Event{Kind: q404.Talk, NPC: n.data.ID}
	switch n.data.ID {
	case 30391:
		if cmd == accept404 {
			event.Kind = q404.Confirm
		} else if cmd != "Script" {
			return false, nil
		}
	case 30410:
		if cmd != feather404 {
			return false, nil
		}
		event.Kind = q404.Confirm
	default:
		if cmd != "Script" {
			return false, nil
		}
	}
	r.source = nil
	return r.handle(event)
}

// Run a real hit on a single-threaded test world. Only the live-to-dead edge
// from this session can roll a drop, including when stage 8 stays unchanged.
func (r *route404) hit(s *play, n *npc, damage int32) (bool, error) {
	if !r.owns(s) || n == nil || !n.monster() || s.visible[n.id] != n || s.health <= 0 || n.hp <= 0 {
		return false, nil
	}
	if err := s.land(n, time.Now(), damage); err != nil {
		return false, err
	}
	if n.hp != 0 {
		return false, nil
	}
	switch n.data.ID {
	case 20359, 27030, 20021:
		return r.handle(q404.Event{Kind: q404.Kill, NPC: n.data.ID, Roll: r.draw()})
	}
	return false, nil
}

func newRoute404(t *testing.T, ctx context.Context, c characterKey) *route404 {
	t.Helper()
	g := &Game{gamePack: gamePack{classes: fixtureRoster(), stories: stories{"30048-01": "first", "30223-01": "second"}}}
	s := &play{ctx: ctx, inside: true, user: c.owner, selected: &character{ObjectID: c.id, ClassID: 10}, game: g, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
	s.enter()
	s.health = 100
	t.Cleanup(s.leave)
	return &route404{session: s, owner: c, draw: func() int { return 0 }}
}

func testNPC404(s *play, id int32, cmd string) *npc {
	n := &npc{id: id + 100000, data: &npcData{ID: id, pages: map[int]string{0: `"bypass ` + cmd + `"`}}}
	s.visible[n.id] = n
	s.target = n.id
	return n
}

func TestQuest404DefaultAndOrdinaryStories(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		r := newRoute404(t, t.Context(), characterKey{"fixture", 1})
		r.handle = func(q404.Event) (bool, error) { t.Fatal("unexpected quest 404 dispatch"); return false, nil }
		s := r.session
		for _, tc := range []struct {
			id        int32
			cmd, page string
		}{
			{30048, "Script", "first"}, {30223, "Script", "second"}, {30391, accept404, ""},
		} {
			if enabled && tc.id == 30391 {
				continue
			}
			n := testNPC404(s, tc.id, tc.cmd)
			b := packet{0x21}.text(tc.cmd)
			if enabled {
				if err := r.show(n); err != nil {
					t.Fatal(err)
				}
				if _, err := r.packet(s, b); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := s.talk(n, 0); err != nil {
					t.Fatal(err)
				}
				if err := s.process(s.ctx, b); err != nil {
					t.Fatal(err)
				}
			}
			if tc.id == 30391 && s.page != n.data.pages[0] {
				t.Fatal("default handler opened 404")
			}
			if tc.page != "" && s.page != tc.page {
				t.Fatal(tc.id, s.page)
			}
			if s.journal != (journal{}) {
				t.Fatal(s.journal)
			}
		}
	}
}

func TestQuest404ForeignAndReplay(t *testing.T) {
	r := newRoute404(t, t.Context(), characterKey{"fixture", 1})
	s := r.session
	other := newRoute404(t, t.Context(), characterKey{"other", 2}).session
	calls, draws := 0, 0
	r.draw = func() int { draws++; return 9 }
	r.handle = func(e q404.Event) (bool, error) { calls++; return e.Kind == q404.Confirm, nil }
	n := testNPC404(s, 30391, accept404)
	if err := r.show(n); err != nil {
		t.Fatal(err)
	}
	b := packet{0x21}.text(accept404)
	check := func(s *play, b packet, want bool) {
		t.Helper()
		if ok, err := r.packet(s, b); err != nil || ok != want {
			t.Fatal(ok, err)
		}
	}
	check(other, b, false)
	check(s, packet{0x21}.text(feather404), false)
	check(s, append(b, 1), false)
	s.selected.PosX = 251
	check(s, b, false)
	s.selected.PosX = 0
	testNPC404(s, 30391, accept404)
	check(s, b, false)
	s.visible[n.id] = n
	check(s, b, true)
	check(s, b, false)
	mob := &npc{id: 42, hp: 1, maxHP: 1, data: &npcData{Type: "Monster", ID: 27030}}
	s.visible[mob.id] = mob
	other.visible[mob.id] = mob
	if ok, err := r.hit(other, mob, 1); ok || err != nil || mob.hp != 1 {
		t.Fatal("foreign session", err)
	}
	for _, actor := range []*play{s, s} {
		if ok, err := r.hit(actor, mob, 1); ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if calls != 2 || draws != 1 {
		t.Fatal("unexpected dispatch or reroll", calls, draws)
	}
}
