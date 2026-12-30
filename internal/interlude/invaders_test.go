package interlude

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestInvadersPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_INVADERS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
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

	login(18)
	defer func() { s.leave() }()
	var q int32
	var prefix string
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

	visit := func(quest, id int32, name string) {
		t.Helper()
		q = quest
		for _, d := range dwarfQuests {
			if d.id == q {
				prefix = "Script " + d.name + " "
			}
		}
		visitServiceNPC(t, s, id)
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		page(fmt.Sprintf("%d-%s", id, name))
	}
	step := func(name string) { t.Helper(); click(prefix + name + ".htm"); page(name) }
	fail := func(name string, item int32) {
		t.Helper()
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT gludio_fail CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, item))
		err := send(prefix + name + ".htm")
		exec("ALTER TABLE interlude_items DROP CONSTRAINT gludio_fail")
		if err == nil {
			t.Fatal("missing DB failure")
		}
		login(0)
	}
	hunt := func(id, item, limit, chance int32, party bool) {
		t.Helper()
		var mob *npc
		for _, m := range p.mobiles {
			if m.data.ID == id && m.hp > 0 {
				mob = m
				break
			}
		}
		if mob == nil {
			t.Fatal("missing monster", id)
		}
		pos := mob.location()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
		s.actor.here.Store(&presence{pos, s.base().level})
		must(s.syncNPCs())
		before := s.count(item)
		if chance < 1000000 {
			s.pathDraw = func(int) int { return int(chance) }
			must(s.dwarfKill(mob, false))
			if s.count(item) != before {
				t.Fatal("failed roll", id)
			}
		}
		s.pathDraw = func(int) int { return 0 }
		must(s.land(mob, time.Now(), mob.maxHP))
		if s.count(item) != before+1 {
			t.Fatal("kill", id, item, s.count(item))
		}
		peer := &play{ctx: ctx, game: g, life: life{actor: &participant{}}, selected: s.selected}
		peer.pathDraw = func(int) int { return 0 }
		group := &partyRoster{members: []*participant{peer.actor, s.actor}}
		peer.actor.party.Store(group)
		s.actor.party.Store(group)
		must(peer.dwarfKill(mob, false))
		must(s.syncPartyLoot())
		if !party && s.count(item) != before+1 {
			t.Fatal("shared killer-only drop")
		}
		killer := s
		if party {
			killer = peer
		}
		for range limit - s.count(item) {
			must(killer.dwarfKill(mob, false))
		}
		must(s.syncPartyLoot())
		s.actor.party.Store(nil)
		peer.actor.party.Store(nil)
		if s.count(item) != limit {
			t.Fatalf("hunt %d got %d want %d", id, s.count(item), limit)
		}
		login(0)
	}
	visit(38, 30386, "01a")
	must(send(prefix + "30386-02.htm"))
	check(38, 0)
	login(19)
	visit(39, 30334, "2")
	must(send(prefix + "30334-1.htm"))
	check(39, 0)
	start := func() { visit(38, 30386, "01"); step("30386-02") }
	start()
	hunt(21100, 7173, 1, 1000000, false)
	abort(38)
	check(38, 0, 7173, 0)
	start()
	visit(38, 30386, "02a")
	hunt(20357, 7173, 100, 1000000, false)
	check(38, 2)
	visit(38, 30386, "03")
	step("30386-04")
	check(38, 3, 7173, 0, 7174, 1)
	visit(38, 30386, "03a")
	visit(38, 30034, "01")
	click(prefix + "30034-02a.htm")
	page("30034-02")
	login(0)
	check(38, 4, 7174, 0, 7176, 1)
	visit(38, 30034, "02b")
	visit(38, 30344, "01")
	click(prefix + "30344-02a.htm")
	page("30344-02")
	check(38, 5, 7176, 0, 7177, 1)
	visit(38, 30344, "03")
	visit(38, 30034, "03")
	click(prefix + "30034-04a.htm")
	page("30034-04")
	check(38, 6, 7177, 0)
	visit(38, 30034, "05a")
	hunt(21101, 7175, 1, 500000, false)
	hunt(20356, 7175, 50, 500000, false)
	check(38, 7)
	adena, gear := s.count(57), s.count(45)
	visit(38, 30034, "05")
	s.pathDraw = func(int) int { return 0 }
	fail("30034-06a", 45)
	check(38, 7, 7175, 50, 57, adena, 45, gear)
	visit(38, 30034, "05")
	s.pathDraw = func(int) int { return 0 }
	click(prefix + "30034-06a.htm")
	page("30034-06")
	must(send(prefix + "30034-06a.htm"))
	exec("UPDATE interlude_characters SET class_id=0 WHERE object_id=$1", c.id)
	login(20)
	check(38, -1, 7175, 0, 57, adena+5200, 45, gear+1)
	if s.knight != nil {
		visitServiceNPC(t, s, 30417)
		click("Script")
		for _, name := range []string{"05", "06", "07", "08"} {
			click(knightScript + "30417-" + name + ".htm")
		}
		check(402, 1, 1271, 1)
	}
	begin := func() {
		visit(39, 30334, "0")
		step("30334-1")
		visit(39, 30334, "3")
		if s.knight != nil {
			visitServiceNPC(t, s, 30332)
			click("Script")
			click(knightScript + "talk")
			if s.page != p.knightPages["30332-01.htm"] {
				t.Fatal("missing knight page")
			}
			check(39, 1)
		}
		visit(39, 30332, "0")
		step("30332-1")
	}
	begin()
	hunt(20919, 7178, 2, 1000000, true)
	old := sealCandidate{s.actor, s.actor.invaders.Load()}
	must(s.process(ctx, packet{0x64}.ints(39)))
	check(39, 0, 7178, 0)
	begin()
	must(s.collectQuest(old, 39, 7178, 2, 100))
	login(0)
	check(39, 2, 7178, 0)
	visit(39, 30332, "2a")
	hunt(20920, 7178, 100, 1000000, true)
	check(39, 2, 7178, 100, 7179, 0)
	hunt(20921, 7179, 100, 1000000, true)
	check(39, 3)
	visit(39, 30332, "2")
	step("30332-3")
	check(39, 4, 7178, 0, 7179, 0)
	visit(39, 30332, "3a")
	hunt(20925, 7181, 30, 500000, true)
	check(39, 4, 7181, 30, 7180, 0)
	hunt(20921, 7180, 3, 300000, true)
	hunt(20920, 7180, 30, 250000, true)
	check(39, 5)
	visit(39, 30332, "4")
	fail("30332-5", 6529)
	check(39, 5, 7180, 30, 7181, 30, 6521, 0, 6529, 0, 6535, 0)
	visit(39, 30332, "4")
	step("30332-5")
	must(send(prefix + "30332-5.htm"))
	s.journal[39] = 5
	if err := s.runDwarf(&dwarfStep{q: 39, n: 30332, action: "30332-5.htm"}); !errors.Is(err, errRefused) {
		t.Fatal("stale claim", err)
	}
	login(0)
	check(39, -1, 7180, 0, 7181, 0, 6521, 60, 6529, 1, 6535, 500)
}

func TestInvadersBranches(t *testing.T) {
	for i, want := range [][2]int32{{45, 5200}, {627, 1500}, {1123, 3200}, {605, 3200}} {
		x := dwarfStep{q: 38, n: 30034, stage: 7, action: "30034-06a.htm", items: map[int32]int32{7175: 50}, delta: map[int32]int32{}, roll: func(n int) int {
			if n != 4 {
				t.Fatal(n)
			}
			return i
		}}
		x.resolve()
		if x.stage != -1 || x.delta[7175] != -50 || x.delta[57] != want[1] || x.delta[want[0]] != 1 || len(x.delta) != 3 || x.xp != 0 || x.sp != 0 {
			t.Fatal(i, x.delta)
		}
	}
	for _, x := range []dwarfStep{{stage: 3, n: 30034, action: "30034-02a.htm"}, {stage: 4, n: 30344, action: "30344-02a.htm"}, {stage: 5, n: 30034, action: "30034-04a.htm"}, {stage: 7, n: 30034, action: "30034-06a.htm"}} {
		x.q = 38
		prev := x.stage
		x.resolve()
		if x.page != x.action || x.stage != prev || len(x.delta) != 0 {
			t.Fatal(x)
		}
	}
}

func TestInvadersMixedParty(t *testing.T) {
	ctx, _, db, c := quest404Database(t)
	_, _, _, peer := quest404Database(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,39,2),($2,39,4)", c.id, peer.id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7178,100)", c.id)
	a, b := &participant{id: c.id, owner: c.owner}, &participant{id: peer.id, owner: peer.owner}
	a.rememberCollection(39, 2)
	b.rememberCollection(39, 4)
	killer := &participant{}
	group := &partyRoster{members: []*participant{killer, a, b}}
	for _, m := range group.members {
		m.party.Store(group)
		m.here.Store(&presence{})
	}
	p := gamePack{dwarves: &dwarfPack{pages: map[int32]map[string]string{39: {}}}}
	s := &play{ctx: ctx, game: &Game{gamePack: p, db: db, q: storage.New(db)}, life: life{actor: killer}}
	s.pathDraw = func(int) int { return 0 }
	kill := func(id int32) {
		t.Helper()
		if err := s.gludioKill(&npc{data: &npcData{ID: id}}); err != nil {
			t.Fatal(err)
		}
	}
	kill(20920)
	if b.lootDirty.Load() || a.lootDirty.Load() {
		t.Fatal("rerouted full black necklace stack")
	}
	kill(20921)
	if !a.lootDirty.Load() || b.lootDirty.Load() {
		t.Fatal("necklace priority")
	}
	kill(20925)
	if !b.lootDirty.Swap(false) {
		t.Fatal("araneid skipped stage four")
	}
	a.here.Store(&presence{point: point{z: 2000}})
	kill(20921)
	if !b.lootDirty.Load() {
		t.Fatal("distant stage two prevented stage four")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT sum(quantity) FROM interlude_items WHERE character_id=$1 AND item_id in (7180,7181)", peer.id).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}
