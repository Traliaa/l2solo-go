package interlude

import (
	"testing"
	"time"
)

const (
	accept404  = wizardScript + "30391-08.htm"
	feather404 = wizardScript + "30410-03.htm"
)

func wizardSession(t *testing.T) *play {
	t.Helper()
	g := &Game{gamePack: gamePack{classes: fixtureRoster(), stories: stories{"30048-01": "first", "30223-01": "second"}}}
	s := &play{ctx: t.Context(), inside: true, user: "fixture", selected: &character{OwnerName: "fixture", ObjectID: 1, ClassID: 10}, game: g, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
	s.enter()
	s.health = 100
	t.Cleanup(s.leave)
	return s
}

func testNPC404(s *play, id int32, cmd string) *npc {
	n := &npc{id: id + 100000, data: &npcData{ID: id, pages: map[int]string{0: `"bypass ` + cmd + `"`}}}
	s.visible[n.id] = n
	s.target = n.id
	return n
}

func TestQuest404DefaultAndOrdinaryStories(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s := wizardSession(t)
		if enabled {
			s.game.wizardPages = map[string]string{}
		}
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
			if err := s.talk(n, 0); err != nil {
				t.Fatal(err)
			}
			if err := s.process(s.ctx, b); err != nil {
				t.Fatal(err)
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
	s := wizardSession(t)
	s.game.wizardPages = map[string]string{"30391-02.htm": "too young"}
	n := testNPC404(s, 30391, "Script")
	if err := s.talk(n, 0); err != nil {
		t.Fatal(err)
	}
	root := s.page
	b := packet{0x21}.text("Script")
	check := func(cmd packet, want string) {
		t.Helper()
		if err := s.process(s.ctx, cmd); err != nil || s.page != want {
			t.Fatal(err, s.page)
		}
	}
	check(append(b, 1), root)
	s.selected.PosX = 251
	check(b, root)
	s.selected.PosX = 0
	testNPC404(s, 30391, "Script")
	check(b, root)
	s.visible[n.id] = n
	s.user = "other"
	check(b, root)
	s.user = "fixture"
	check(b, "too young")
	check(b, "too young")
	s.journal[404] = 8
	draws := 0
	s.wizardRoll = func() int { draws++; return 9 }
	mob := &npc{id: 42, hp: 1, maxHP: 1, data: &npcData{Type: "Monster", ID: 27030}}
	for _, want := range []int{1, 1} {
		if err := s.land(mob, time.Now(), 1); err != nil || draws != want || s.journal[404] != 8 {
			t.Fatal("kill rolls", err, draws)
		}
	}
}
