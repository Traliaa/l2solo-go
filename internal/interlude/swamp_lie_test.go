package interlude

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestSwampLiePostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_SWAMP")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range []string{"swamp", "cat", "racoon", "rabbit"} {
		t.Run(choice, func(t *testing.T) { checkSwampLie(t, p, choice) })
	}
}

func checkSwampLie(t *testing.T, p gamePack, choice string) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	var s *play
	login := func(level int32) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}

	q, level := int32(32), int32(45)
	if choice == "swamp" {
		q, level = 31, 66
	}
	login(level - 1)
	defer func() { s.leave() }()
	var prefix string
	for _, d := range dwarfQuests {
		if d.id == q {
			prefix = "Script " + d.name + " "
		}
	}
	send := func(cmd string) error { return s.process(ctx, packet{0x21}.text(cmd)) }
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing %s on %.220s", cmd, s.page)
		}
		must(send(cmd))
	}
	check := func(id, stage int32, items ...int32) {
		t.Helper()
		if s.journal[id] != stage {
			t.Fatalf("quest %d got %d want %d", id, s.journal[id], stage)
		}
		for i := 0; i < len(items); i += 2 {
			if s.count(items[i]) != items[i+1] {
				t.Fatalf("item %d got %d want %d", items[i], s.count(items[i]), items[i+1])
			}
		}
	}
	abort := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x64}.ints(id))); login(0) }
	page := func(name string) {
		t.Helper()
		want := p.dwarves.pages[q][name+".htm"]
		if name == "noquest" {
			want = p.stories[name]
		}
		if want == "" || s.page != want {
			t.Fatalf("expected %s got %.125s", name, s.page)
		}
	}
	visit := func(id int32, name string) {
		t.Helper()
		visitServiceNPC(t, s, id)
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		page(name)
	}
	step := func(name string) { t.Helper(); click(prefix + name + ".htm"); page(name) }
	fail := func(cmd, table, test string) {
		t.Helper()
		exec(fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT swamp_fail CHECK(object_id<>%d OR %s) NOT VALID", table, c.id, test))
		err := send(prefix + cmd)
		exec("ALTER TABLE " + table + " DROP CONSTRAINT swamp_fail")
		if err == nil {
			t.Fatal("missing DB failure")
		}
		login(0)
	}
	if q == 31 {
		visit(31555, "31555-00a")
		must(send(prefix + "31555-01.htm"))
		check(q, 0)
		login(level)
		start := func() {
			visit(31555, "31555-00")
			step("31555-01")
			visit(31555, "31555-02")
			visit(31665, "31665-00")
			step("31665-01")
			must(send(prefix + "31665-01.htm"))
			login(0)
			check(q, 2, 7252, 1)
		}
		start()
		abort(q)
		check(q, 0, 7252, 0)
		start()
		visit(31665, "31665-02")
		visit(31555, "31555-03")
		step("31555-04")
		visit(31555, "31555-05")
		visit(31662, "noquest")
		must(send(prefix + "31662-01.htm"))
		check(q, 3)
		for i := int32(0); i < 4; i++ {
			id := 31661 + i
			name := fmt.Sprint(id)
			visit(id, name+"-00")
			if i == 2 {
				must(send(prefix + "31663-01.htm"))
				check(q, 5)
				step("31663-00a")
			}
			step(name + "-01")
			login(0)
			check(q, 4+i, 7252, 1)
			visit(id, name+"-02")
		}
		xp, sp, money := s.selected.Xp, s.selected.Sp, s.count(57)
		visit(31555, "31555-06")
		fail("31555-07.htm", "interlude_characters", fmt.Sprintf("xp<=%d", xp))
		check(q, 7, 7252, 1, 57, money)
		visit(31555, "31555-06")
		step("31555-07")
		must(send(prefix + "31555-07.htm"))
		login(0)
		check(q, -1, 7252, 0, 57, money+40000)
		if s.selected.Xp != xp+130000 || s.selected.Sp != sp {
			t.Fatal("swamp xp/sp")
		}
		s.journal[q] = 7
		if err := s.runDwarf(&dwarfStep{q: q, n: 31555, action: "31555-07.htm"}); !errors.Is(err, errRefused) {
			t.Fatal(err)
		}
		return
	}
	visit(30120, "30120-0a")
	must(send(prefix + "30120-1.htm"))
	check(q, 0)
	login(level)
	start := func() {
		visit(30120, "30120-0")
		step("30120-1")
		visit(30120, "30120-2")
		visit(30094, "30094-0")
		step("30094-1")
		login(0)
		check(q, 2, 7165, 1)
	}
	start()
	abort(q)
	check(q, 0, 7165, 0)
	var mob *npc
	for _, m := range p.mobiles {
		if m.data.ID == 20135 && m.hp > 0 {
			mob = m
			break
		}
	}
	if mob == nil {
		t.Fatal("no alligator")
	}
	hunt := func() {
		start()
		visit(30094, "30094-2")
		visit(31706, "31706-0")
		step("31706-1")
		login(0)
		check(q, 3, 7165, 0)
		visit(31706, "31706-2")
		pos := mob.location()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
		s.actor.here.Store(&presence{pos, s.base().level})
	}
	hunt()
	if choice == "cat" {
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,6843,1 FROM generate_series(1,80)", c.id)
		must(s.dwarfKill(mob, false))
		exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=6843", c.id)
		login(0)
		check(q, 3, 7166, 0)
		s.actor.here.Store(&presence{mob.location(), s.base().level})
	}
	peer := &play{ctx: ctx, game: g, selected: &character{}, life: life{actor: &participant{}}}
	group := &partyRoster{members: []*participant{peer.actor, s.actor}}
	peer.actor.party.Store(group)
	s.actor.party.Store(group)
	peer.pathDraw = func(int) int { return 0 }
	must(peer.dwarfKill(mob, false))
	must(s.syncPartyLoot())
	peer.actor.party.Store(nil)
	s.actor.party.Store(nil)
	check(q, 3, 7166, 1)
	abort(q)
	check(q, 0, 7166, 0)
	hunt()
	must(s.syncNPCs())
	must(s.land(mob, time.Now(), mob.maxHP))
	for range 18 {
		must(s.dwarfKill(mob, false))
	}
	check(q, 3, 7166, 19)
	must(s.dwarfKill(mob, false))
	must(s.dwarfKill(mob, false))
	login(0)
	check(q, 4, 7166, 20)
	visit(30094, "30094-3")
	step("30094-4")
	check(q, 5, 7166, 0)
	add := func(id, count int32) {
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, id, count)
		login(0)
	}
	inc := func(id int32) {
		exec("UPDATE interlude_items SET quantity=quantity+1 WHERE character_id=$1 AND item_id=$2", c.id, id)
		login(0)
	}
	add(3031, 499)
	visit(30094, "30094-5")
	must(send(prefix + "30094-7.htm"))
	check(q, 5, 3031, 499)
	inc(3031)
	visit(30094, "30094-6")
	step("30094-7")
	login(0)
	check(q, 6, 3031, 0)
	visit(30094, "30094-8")
	visit(31706, "31706-3")
	step("31706-4")
	visit(31706, "31706-5")
	visit(30094, "30094-9")
	step("30094-10")
	add(1866, 499)
	add(1868, 999)
	visit(30094, "30094-11")
	must(send(prefix + choice))
	check(q, 8, 1866, 499, 1868, 999)
	inc(1866)
	visit(30094, "30094-11")
	inc(1868)
	selectReward := func() { visit(30094, "30094-12"); step("30094-13") }
	selectReward()
	exec("UPDATE interlude_items SET quantity=999 WHERE character_id=$1 AND item_id=1868", c.id)
	click(prefix + choice)
	page("30094-11")
	login(0)
	check(q, 8, 1866, 500, 1868, 999)
	inc(1868)
	selectReward()
	reward := map[string]int32{"cat": 6843, "racoon": 7680, "rabbit": 7683}[choice]
	exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT lie_failure CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, reward))
	err := send(prefix + choice)
	exec("ALTER TABLE interlude_items DROP CONSTRAINT lie_failure")
	if err == nil {
		t.Fatal("missing DB failure")
	}
	login(0)
	check(q, 8, 1866, 500, 1868, 1000, reward, 0)
	selectReward()
	click(prefix + choice)
	page("30094-14")
	must(send(prefix + choice))
	login(0)
	check(q, -1, 1866, 0, 1868, 0, reward, 1)
	s.journal[q] = 8
	if err := s.runDwarf(&dwarfStep{q: q, n: 30094, action: choice}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
}

func TestSwampLieHerbSelection(t *testing.T) {
	a, b := &participant{questRadius: 8}, &participant{questRadius: 8}
	n := &npc{data: &npcData{}}
	n.data.Radius.Value = 12.5
	group := &partyRoster{members: []*participant{b, a}}
	for _, v := range group.members {
		v.here.Store(&presence{point{1520, 0, 0}, 45})
		v.party.Store(group)
		v.rememberCollection(32, 3)
	}
	s := &play{life: life{actor: a}}
	for i, want := range []*participant{a, a, a, b} {
		s.pathDraw = func(limit int) int {
			if limit != 4 {
				t.Fatal(limit)
			}
			return i
		}
		if got := s.herbRecipient(n); got.a != want {
			t.Fatal("wrong recipient", i)
		}
	}
	b.here.Store(&presence{point{1521, 0, 0}, 45})
	if s.herbRecipient(n).a != nil {
		t.Fatal("rerolled distant winner")
	}
	a.party.Store(nil)
	a.here.Store(&presence{point{0, 0, 1521}, 45})
	if s.herbRecipient(n).a != nil {
		t.Fatal("solo range")
	}
}
