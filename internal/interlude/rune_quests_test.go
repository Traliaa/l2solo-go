package interlude

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"l2solo/internal/storage"
)

func TestRuneAltarOrder(t *testing.T) {
	for stage := int32(1); stage <= 6; stage++ {
		for npc := int32(31512); npc <= 31516; npc++ {
			x := dwarfStep{q: 16, n: npc, stage: stage, action: fmt.Sprintf("%d-1.htm", npc), items: map[int32]int32{7167: 5}, delta: map[int32]int32{}}
			x.resolve()
			gain := int32(0)
			if stage == npc-31511 {
				gain = 1
			}
			if x.stage != stage+gain || x.count(7167) != 5-gain || x.xp != 0 {
				t.Fatal(stage, npc, x)
			}
		}
	}
}

func TestRuneGoldenRamMissingBox(t *testing.T) {
	for stage := int32(0); stage <= 2; stage++ {
		x := dwarfStep{q: 18, n: 31555, stage: stage, action: "31555-02.htm", delta: map[int32]int32{}}
		x.resolve()
		if stage == 2 {
			if x.stage != -1 || x.xp != 50000 || x.delta[57] != 15000 {
				t.Fatal(x)
			}
		} else if x.stage != stage || x.xp != 0 || len(x.delta) != 0 {
			t.Fatal(x)
		}
	}
}

func TestRuneQuestsPostgres(t *testing.T)      { testRuneQuests(t, 15) }
func TestRuneLightAndRamPostgres(t *testing.T) { testRuneQuests(t, 17) }

func testRuneQuests(t *testing.T, first int) {
	t.Helper()
	root := os.Getenv("TEST_CT0_RUNE")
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
		t.Fatal("missing Rune quests")
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	var xp int64
	login := func(level int) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			xp = p.experience.ToLevel[level]
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, xp)
			must(err)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login failed")
		}
	}
	login(59)
	defer func() { s.leave() }()
	sp := s.selected.Sp
	const light = "Script Q00017_LightAndDarkness "
	const ram = "Script Q00018_MeetingWithTheGoldenRam "
	const whisper = "Script Q00015_SweetWhispers "
	const darkness = "Script Q00016_TheComingDarkness "
	check := func(a, b, crystals int32) {
		t.Helper()
		if s.journal[15] != a || s.journal[16] != b || s.count(7167) != crystals || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatalf("quests %d/%d, crystals %d XP %d SP %d, want %d/%d %d %d %d", s.journal[15], s.journal[16], s.count(7167), s.selected.Xp, s.selected.Sp, a, b, crystals, xp, sp)
		}
	}
	send := func(cmd string) error { return s.process(ctx, packet{0x21}.text(cmd)) }
	click := func(cmd string) { t.Helper(); must(send(cmd)) }
	page := func(id int32, name string) {
		t.Helper()
		want := p.dwarves.pages[id][name]
		if name == "noquest" || name == "alreadycompleted" {
			want = p.stories[name]
		}
		if want == "" || s.page != want {
			t.Fatalf("expected %d %s, got %.120s", id, name, s.page)
		}
	}
	visit := func(npc, id int32, name string) {
		t.Helper()
		visitServiceNPC(t, s, npc)
		click("Script")
		if npc == 31555 && p.dwarves.pages[31] != nil {
			click(ram + "talk")
		}
		if npc == 31302 && p.dwarves.pages[19] != nil {
			click(whisper + "talk")
		}
		if npc == 31517 && (s.journal[15] > 0 || p.dwarves.pages[17] != nil) {
			if s.journal[15] > 0 && !hasBypass(s.page, whisper+"talk") || !hasBypass(s.page, darkness+"talk") {
				t.Fatal("missing choice")
			}
			click(map[int32]string{15: whisper, 16: darkness, 17: light}[id] + "talk")
		}
		page(id, name)
	}
	abort := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x64}.ints(id))); login(0) }
	fail := func(cmd, table, condition string) {
		t.Helper()
		if os.Getenv("TEST_CT0_RUNE_FAILURE") != "1" {
			return
		}
		_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT rune_refuse CHECK (%s) NOT VALID", table, condition))
		must(err)
		failure := send(cmd)
		_, err = db.ExecContext(ctx, "ALTER TABLE "+table+" DROP CONSTRAINT rune_refuse")
		must(err)
		if failure == nil || !strings.Contains(failure.Error(), "rune_refuse") {
			t.Fatal("expected DB refusal", failure)
		}
		login(0)
	}
	if first == 17 {
		adena := s.count(57)
		checkNew := func(a, b, blood, boxes int32) {
			t.Helper()
			if s.journal[17] != a || s.journal[18] != b || s.count(7168) != blood || s.count(7245) != boxes || s.selected.Xp != xp || s.selected.Sp != sp || s.count(57) != adena {
				t.Fatalf("17/18 stages %d/%d blood %d boxes %d XP %d SP %d adena %d", s.journal[17], s.journal[18], s.count(7168), s.count(7245), s.selected.Xp, s.selected.Sp, s.count(57))
			}
		}
		login(60)
		visit(31517, 17, "31517-03.htm")
		click(light + "31517-04.htm")
		checkNew(0, 0, 0, 0)
		login(61)
		start17 := func() {
			t.Helper()
			visit(31517, 17, "31517-01.htm")
			click(light + "31517-04.htm")
			checkNew(0, 0, 0, 0)
			click(light + "31517-02.htm")
			page(17, "31517-02.htm")
			click(light + "31517-04.htm")
			page(17, "31517-04.htm")
			click(light + "31517-04.htm")
			login(0)
			checkNew(1, 0, 4, 0)
		}
		start17()
		visit(31517, 17, "31517-05.htm")
		visit(31509, 17, "noquest")
		click(light + "31509-02.htm")
		checkNew(1, 0, 4, 0)
		visit(31508, 17, "31508-01.htm")
		_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=7168", c.id)
		must(err)
		click(light + "31508-02.htm")
		page(17, "31508-03.htm")
		login(0)
		checkNew(1, 0, 0, 0)
		visit(31517, 17, "31517-06.htm")
		login(0)
		checkNew(0, 0, 0, 0)
		start17()
		abort(17)
		checkNew(0, 0, 0, 0)
		start17()
		for i := int32(1); i <= 4; i++ {
			npc := 31507 + i
			prefix := fmt.Sprintf("%d-0", npc)
			visit(npc, 17, prefix+"1.htm")
			click(light + prefix + "2.htm")
			page(17, prefix+"2.htm")
			click(light + prefix + "2.htm")
			login(0)
			checkNew(i+1, 0, 4-i, 0)
			visit(npc, 17, prefix+"4.htm")
		}
		visitServiceNPC(t, s, 31517)
		click("Script")
		fail(light+"talk", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
		checkNew(5, 0, 0, 0)
		visit(31517, 17, "31517-07.htm")
		xp += 105527
		click(light + "talk")
		login(0)
		checkNew(-1, 0, 0, 0)
		visit(31517, 17, "alreadycompleted")
		check(0, 0, 0)
		login(65)
		visit(31314, 18, "31314-02.htm")
		click(ram + "31314-03.htm")
		checkNew(-1, 0, 0, 0)
		login(66)
		for i, badge := range []int32{0, 7246, 7247} {
			if badge != 0 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, badge)
				must(err)
				login(0)
			}
			visitServiceNPC(t, s, 31555)
			want := strings.ReplaceAll(p.dwarves.abercrombie[i], "%objectId%", fmt.Sprint(s.pageSource.id))
			if s.page != want {
				t.Fatal("badge menu", badge)
			}
		}
		_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id IN (7246,7247)", c.id)
		must(err)
		login(0)
		start18 := func() {
			t.Helper()
			visit(31314, 18, "31314-01.htm")
			click(ram + "31314-03.htm")
			page(18, "31314-03.htm")
			login(0)
			checkNew(-1, 1, 0, 0)
			visit(31314, 18, "31314-04.htm")
			visit(31555, 18, "noquest")
			click(ram + "31555-02.htm")
			checkNew(-1, 1, 0, 0)
			visit(31315, 18, "31315-01.htm")
			click(ram + "31315-02.htm")
			page(18, "31315-02.htm")
			click(ram + "31315-02.htm")
			login(0)
			checkNew(-1, 2, 0, 1)
			visit(31315, 18, "31315-03.htm")
		}
		start18()
		abort(18)
		checkNew(-1, 0, 0, 0)
		start18()
		visit(31555, 18, "31555-01.htm")
		fail(ram+"31555-02.htm", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
		checkNew(-1, 2, 0, 1)
		if os.Getenv("TEST_CT0_RUNE_FAILURE") == "1" {
			visit(31555, 18, "31555-01.htm")
			_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=7245", c.id)
			must(err)
			fail(ram+"31555-02.htm", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
			checkNew(-1, 2, 0, 0)
			abort(18)
			start18()
		}
		visit(31555, 18, "31555-01.htm")
		click(ram + "31555-02.htm")
		page(18, "31555-02.htm")
		click(ram + "31555-02.htm")
		xp += 50000
		adena += 15000
		login(0)
		checkNew(-1, -1, 0, 0)
		visit(31314, 18, "alreadycompleted")
		for _, stale := range []*dwarfStep{{q: 17, n: 31517, action: "talk"}, {q: 18, n: 31555, action: "31555-02.htm"}} {
			s.journal[stale.q] = map[int32]int32{17: 5, 18: 2}[stale.q]
			if err := s.runDwarf(stale); !errors.Is(err, errRefused) {
				t.Fatal("stale claim", err)
			}
		}
		login(0)
		checkNew(-1, -1, 0, 0)
		check(0, 0, 0)
		return
	}
	visit(31302, 15, "31302-00a.htm")
	click(whisper + "31302-01.htm")
	check(0, 0, 0)
	login(60)
	start15 := func() {
		t.Helper()
		visit(31302, 15, "31302-00.htm")
		click(whisper + "31302-01.htm")
		page(15, "31302-01.htm")
		click(whisper + "31302-01.htm")
		login(0)
		check(1, 0, 0)
		visit(31302, 15, "31302-01a.htm")
		visit(31517, 15, "noquest")
		visit(31518, 15, "31518-00.htm")
		click(whisper + "31518-01.htm")
		page(15, "31518-01.htm")
		login(0)
		check(2, 0, 0)
		visit(31518, 15, "31518-01a.htm")
	}
	start15()
	abort(15)
	check(0, 0, 0)
	login(61)
	visit(31517, 16, "31517-0a.htm")
	click(darkness + "31517-2.htm")
	check(0, 0, 0)
	login(62)
	offer := func() {
		t.Helper()
		visit(31517, 16, "31517-0.htm")
		click(darkness + "31517-2.htm")
		check(s.journal[15], 0, 0)
		click(darkness + "31517-1.htm")
		page(16, "31517-1.htm")
	}
	offer()
	fail(darkness+"31517-2.htm", "interlude_items", fmt.Sprintf("character_id<>%d OR item_id<>7167", c.id))
	check(0, 0, 0)
	start16 := func(a int32) {
		t.Helper()
		offer()
		click(darkness + "31517-2.htm")
		page(16, "31517-2.htm")
		click(darkness + "31517-2.htm")
		login(0)
		check(a, 1, 5)
		visit(31517, 16, "31517-3.htm")
		visit(31513, 16, "noquest")
		click(darkness + "31513-1.htm")
		check(a, 1, 5)
	}
	start16(0)
	visit(31512, 16, "31512-0.htm")
	_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=7167", c.id)
	must(err)
	click(darkness + "31512-1.htm")
	login(0)
	check(0, 2, 0)
	visit(31513, 16, "altar_nocrystal.htm")
	click(darkness + "31513-1.htm")
	check(0, 2, 0)
	visit(31517, 16, "31517-3a.htm")
	login(0)
	check(0, 0, 0)
	start16(0)
	visit(31512, 16, "31512-0.htm")
	click(darkness + "31512-1.htm")
	check(0, 2, 4)
	abort(16)
	check(0, 0, 0)
	start15()
	start16(2)
	if p.dwarves.pages[17] != nil {
		visit(31517, 17, "31517-01.htm")
		click(light + "31517-02.htm")
		click(light + "31517-04.htm")
		login(0)
		check(2, 1, 5)
		if s.count(7168) != 4 || s.journal[17] != 1 {
			t.Fatal("shared Hierarch")
		}
		abort(17)
		check(2, 1, 5)
		if s.count(7168) != 0 || s.journal[17] != 0 {
			t.Fatal("shared cancellation")
		}
	}
	for i := int32(1); i <= 5; i++ {
		npc := 31511 + i
		name := fmt.Sprintf("%d-", npc)
		visit(npc, 16, name+"0.htm")
		if i == 1 {
			fail(darkness+name+"1.htm", "interlude_items", fmt.Sprintf("character_id<>%d OR item_id<>7167 OR quantity<>4", c.id))
			check(2, 1, 5)
			visit(npc, 16, name+"0.htm")
		}
		click(darkness + name + "1.htm")
		page(16, name+"1.htm")
		click(darkness + name + "1.htm")
		login(0)
		check(2, i+1, 5-i)
		visit(npc, 16, name+"2.htm")
	}
	visit(31517, 15, "31517-00.htm")
	owner := s.user
	s.user = "wrong_owner"
	click(whisper + "31517-01.htm")
	s.user = owner
	check(2, 6, 0)
	fail(whisper+"31517-01.htm", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
	check(2, 6, 0)
	visitServiceNPC(t, s, 31517)
	click("Script")
	fail(darkness+"talk", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
	check(2, 6, 0)
	visit(31517, 16, "31517-4.htm")
	xp += 221958
	click(darkness + "talk")
	login(0)
	check(2, -1, 0)
	visit(31517, 16, "alreadycompleted")
	visit(31517, 15, "31517-00.htm")
	click(whisper + "31517-01.htm")
	page(15, "31517-01.htm")
	xp += 60217
	click(whisper + "31517-01.htm")
	login(0)
	check(-1, -1, 0)
	visit(31302, 15, "alreadycompleted")
	visit(31517, 16, "alreadycompleted")
	for _, stale := range []*dwarfStep{{q: 15, n: 31517, action: "31517-01.htm"}, {q: 16, n: 31517, action: "talk"}} {
		s.journal[stale.q] = map[int32]int32{15: 2, 16: 6}[stale.q]
		if err := s.runDwarf(stale); !errors.Is(err, errRefused) {
			t.Fatal("stale claim", err)
		}
	}
	login(0)
	check(-1, -1, 0)
}
