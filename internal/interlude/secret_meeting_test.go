package interlude

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"l2solo/internal/storage"
)

func TestSecretMeetingStages(t *testing.T) {
	for id, r := range meetings {
		for _, tc := range []struct {
			npc, stage, level, next int32
			action                  string
		}{
			{cadmon, 0, 73, 0, "31296-03.htm"},
			{cadmon, 0, 74, 1, "31296-03.htm"},
			{r.supplier, 0, 74, 0, fmt.Sprintf("%d-02.htm", r.supplier)},
			{r.recipient, 1, 74, 1, fmt.Sprintf("%d-02.htm", r.recipient)},
			{r.supplier, 2, 74, 2, fmt.Sprintf("%d-02.htm", r.supplier)},
			{r.recipient, 2, 74, 2, fmt.Sprintf("%d-02.htm", r.supplier)},
			{r.recipient, 2, 74, -1, fmt.Sprintf("%d-02.htm", r.recipient)},
		} {
			x := dwarfStep{q: id, n: tc.npc, stage: tc.stage, level: tc.level, action: tc.action, delta: map[int32]int32{}}
			x.resolve()
			if x.stage != tc.next || (x.xp == 79761) != (tc.next == -1) || len(x.delta) != 0 {
				t.Fatal(id, tc, x)
			}
		}
	}
}

func TestSecretMeetingPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_MEETINGS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	if p.dwarves == nil {
		t.Fatal("missing Goddard quests")
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func(level int) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
			must(err)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("failed login")
		}
	}
	login(73)
	defer func() { s.leave() }()
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	names := map[int32]string{11: "Q00011_SecretMeetingWithKetraOrcs", 12: "Q00012_SecretMeetingWithVarkaSilenos"}
	command := func(id int32, action string) string { return "Script " + names[id] + " " + action }
	page := func(id int32, name string) {
		t.Helper()
		if s.page == "" || s.page != p.dwarves.pages[id][name] {
			t.Fatalf("quest %d expected %s got %.125s", id, name, s.page)
		}
	}
	visit := func(id, npc int32) {
		t.Helper()
		visitServiceNPC(t, s, npc)
		click("Script")
		if npc == cadmon || npc == meetings[id].recipient {
			cmd := command(id, "talk")
			if !hasBypass(s.page, cmd) {
				t.Fatalf("missing choice %s: %.150s", cmd, s.page)
			}
			if npc != cadmon && !strings.Contains(s.page, "AllianceWith") {
				t.Fatal("lost alliance menu")
			}
			click(cmd)
		}
	}
	ids := []int32{11, 12}
	for _, id := range ids {
		visit(id, cadmon)
		page(id, "31296-02.htm")
		click(command(id, "31296-03.htm"))
		if s.journal[id] != 0 {
			t.Fatal("underlevel", id)
		}
	}
	login(74)
	xp, sp := s.selected.Xp, s.selected.Sp
	check := func(id, stage, qty int32) {
		t.Helper()
		if s.journal[id] != stage || s.count(meetings[id].box) != qty || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatalf("quest %d stage %d box %d XP %d expected %d SP %d", id, s.journal[id], s.count(meetings[id].box), s.selected.Xp, xp, s.selected.Sp)
		}
	}
	collect := func(id int32) {
		t.Helper()
		r := meetings[id]
		visit(id, cadmon)
		page(id, "31296-01.htm")
		click(command(23-id, "31296-03.htm"))
		check(id, 0, 0)
		click(command(id, "31296-03.htm"))
		page(id, "31296-03.htm")
		login(0)
		check(id, 1, 0)
		visit(id, cadmon)
		page(id, "31296-04.htm")
		visit(id, r.supplier)
		page(id, fmt.Sprintf("%d-01.htm", r.supplier))
		event := command(id, fmt.Sprintf("%d-02.htm", r.supplier))
		click(event)
		click(event)
		login(0)
		check(id, 2, 1)
		visit(id, r.supplier)
		page(id, fmt.Sprintf("%d-03.htm", r.supplier))
	}
	for _, id := range ids {
		collect(id)
	}
	for _, id := range ids {
		must(s.process(ctx, packet{0x64}.ints(id)))
		login(0)
		check(id, 0, 0)
		check(23-id, 2, 1)
		collect(id)
	}
	for _, id := range ids {
		r := meetings[id]
		action := fmt.Sprintf("%d-02.htm", r.recipient)
		finish := command(id, action)
		visit(id, r.recipient)
		page(id, fmt.Sprintf("%d-01.htm", r.recipient))
		owner := s.user
		s.user = "wrong_owner"
		click(finish)
		s.user = owner
		check(id, 2, 1)
		if os.Getenv("TEST_CT0_MEETING_FAILURE") == "1" {
			_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE interlude_characters ADD CONSTRAINT meeting_refuse CHECK (object_id<>%d OR xp<=%d) NOT VALID", c.id, xp))
			must(err)
			failure := s.process(ctx, packet{0x21}.text(finish))
			_, err = db.ExecContext(ctx, "ALTER TABLE interlude_characters DROP CONSTRAINT meeting_refuse")
			must(err)
			if failure == nil || !strings.Contains(failure.Error(), "meeting_refuse") {
				t.Fatal("expected XP refusal", failure)
			}
			login(0)
			check(id, 2, 1)
			visit(id, r.recipient)
		}
		click(finish)
		page(id, action)
		click(finish)
		xp += 79761
		check(id, -1, 0)
		s.journal[id] = 2
		if err := s.runDwarf(&dwarfStep{q: id, n: r.recipient, action: action}); !errors.Is(err, errRefused) {
			t.Fatal("stale claim", err)
		}
		login(0)
		check(id, -1, 0)
		if id == 11 {
			check(12, 2, 1)
		}
		visit(id, cadmon)
		if s.page != p.stories["alreadycompleted"] {
			t.Fatal("not completed", id)
		}
		click(command(id, "31296-03.htm"))
		check(id, -1, 0)
	}
}
