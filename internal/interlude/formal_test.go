package interlude

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFormalWearPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_FORMAL")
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

	login(59)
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
	add := func(id, count int32) {
		t.Helper()
		if s.count(id) > 0 {
			exec("UPDATE interlude_items SET quantity=quantity+$3 WHERE character_id=$1 AND item_id=$2", c.id, id, count)
		} else {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, id, count)
		}
		login(0)
	}
	fail := func(name string, item int32) {
		t.Helper()
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT formal_fail CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, item))
		err := send(prefix + name + ".htm")
		exec("ALTER TABLE interlude_items DROP CONSTRAINT formal_fail")
		if err == nil {
			t.Fatal("missing DB failure")
		}
		login(0)
	}
	hunt := func(id, item, limit int32) {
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
		s.pathDraw = func(int) int { return 1 }
		must(s.dwarfKill(mob, false))
		if s.count(item) != 0 {
			t.Fatal("failed roll")
		}
		s.pathDraw = func(int) int { return 0 }
		must(s.land(mob, time.Now(), mob.maxHP))
		if s.count(item) != 1 {
			t.Fatal("kill", id)
		}
		peer := &play{ctx: ctx, game: g, life: life{actor: &participant{}}, selected: s.selected}
		peer.pathDraw = func(int) int { return 0 }
		group := &partyRoster{members: []*participant{peer.actor, s.actor}}
		peer.actor.party.Store(group)
		s.actor.party.Store(group)
		for range limit {
			must(peer.dwarfKill(mob, false))
		}
		must(s.syncPartyLoot())
		s.actor.party.Store(nil)
		peer.actor.party.Store(nil)
		if s.count(item) != limit {
			t.Fatal("party drop", s.count(item))
		}
		login(0)
	}
	visit(37, 30842, "0a")
	visit(33, 30838, "0b")
	visit(34, 30088, "0b")
	visit(35, 30091, "0b")
	visit(36, 30847, "0b")
	login(60)
	visit(33, 30838, "0a")
	visit(34, 30088, "0a")
	visit(35, 30091, "0a")
	visit(36, 30847, "0a")
	start := func() {
		visit(37, 30842, "0")
		step("30842-1")
		visit(37, 30842, "2")
		visit(37, 31520, "0")
		step("31520-1")
		login(0)
		check(37, 2, 7164, 1)
	}
	start()
	abort(37)
	check(37, 0, 7164, 0)
	start()
	visit(37, 31520, "1a")
	visit(37, 31521, "0")
	step("31521-1")
	check(37, 3, 7164, 0, 7160, 1)
	visit(37, 31521, "1a")
	visit(37, 31627, "0")
	step("31627-1")
	check(37, 4, 7160, 0)
	visit(37, 31627, "2")
	visit(37, 31521, "2")
	step("31521-3")
	login(0)
	check(37, 5, 7159, 1)
	visit(34, 30088, "0a")
	visit(35, 30091, "0a")
	visit(36, 30847, "0a")
	visit(37, 31520, "2")
	step("31520-3")
	login(0)
	check(37, 6, 7159, 0)
	visit(37, 31520, "3a")
	visit(33, 30838, "0a")
	cloth := func() {
		visit(34, 30088, "0")
		step("30088-1")
		visit(34, 30088, "1a")
		visit(34, 30294, "0")
		step("30294-1")
		visit(34, 30294, "1a")
		visit(34, 30088, "2")
		step("30088-3")
		visit(34, 30088, "3a")
		visit(34, 30165, "0")
		step("30165-1")
		visit(34, 30165, "1a")
	}
	cloth()
	hunt(20560, 7528, 10)
	check(34, 5, 7528, 10)
	abort(34)
	check(34, 0, 7528, 0)
	cloth()
	hunt(20561, 7528, 10)
	check(34, 5, 7528, 10)
	visit(34, 30165, "2")
	step("30165-3")
	login(0)
	check(34, 6, 7161, 1, 7528, 0)
	visit(34, 30165, "3a")
	add(1866, 2999)
	add(1868, 5000)
	visit(34, 30088, "4a")
	add(1866, 1)
	visit(34, 30088, "4")
	fail("30088-5", 7076)
	check(34, 6, 7161, 1, 1866, 3000, 1868, 5000, 7076, 0)
	visit(34, 30088, "4")
	step("30088-5")
	must(send(prefix + "30088-5.htm"))
	login(0)
	check(34, -1, 7161, 0, 1866, 0, 1868, 0, 7076, 1)
	jewels := func() {
		visit(35, 30091, "0")
		step("30091-1")
		visit(35, 30091, "1a")
		visit(35, 30879, "0")
		step("30879-1")
		login(0)
		visit(35, 30879, "1a")
		visit(35, 30091, "1a")
		hunt(20135, 7162, 10)
		check(35, 3, 7162, 10)
	}
	jewels()
	abort(35)
	check(35, 0, 7162, 0)
	jewels()
	visit(35, 30091, "2")
	step("30091-3")
	check(35, 4, 7162, 0)
	add(1893, 5)
	add(1873, 500)
	add(4044, 149)
	visit(35, 30091, "4a")
	add(4044, 1)
	visit(35, 30091, "4")
	fail("30091-5", 7077)
	check(35, 4, 1893, 5, 1873, 500, 4044, 150, 7077, 0)
	visit(35, 30091, "4")
	step("30091-5")
	must(send(prefix + "30091-5.htm"))
	login(0)
	check(35, -1, 1893, 0, 1873, 0, 4044, 0, 7077, 1)
	visit(37, 31520, "3a")
	kit := func() {
		visit(36, 30847, "0")
		step("30847-1")
		login(0)
		visit(36, 30847, "1a")
		hunt(20566, 7163, 5)
		check(36, 2, 7163, 5)
	}
	kit()
	abort(36)
	check(36, 0, 7163, 0)
	kit()
	visit(36, 30847, "2")
	step("30847-3")
	check(36, 3, 7163, 0)
	add(1893, 9)
	add(1891, 10)
	visit(36, 30847, "4a")
	add(1893, 1)
	visit(36, 30847, "4")
	fail("30847-5", 7078)
	check(36, 3, 1893, 10, 1891, 10, 7078, 0)
	visit(36, 30847, "4")
	step("30847-5")
	must(send(prefix + "30847-5.htm"))
	login(0)
	check(36, -1, 1893, 0, 1891, 0, 7078, 1)
	visit(37, 31520, "4")
	step("31520-5")
	login(0)
	check(37, 7, 7076, 0, 7077, 0, 7078, 0)
	visit(37, 31520, "5a")
	visit(33, 30838, "0")
	step("30838-1")
	abort(33)
	check(33, 0)
	visit(33, 30838, "0")
	step("30838-1")
	visit(33, 30838, "1")
	visit(33, 31520, "0")
	step("31520-1")
	visit(33, 31520, "1a")
	visit(33, 30838, "2")
	step("30838-3")
	visit(33, 30838, "4a")
	add(1882, 200)
	add(1868, 600)
	add(57, 499999-s.count(57))
	visit(33, 30838, "4")
	step("30838-5")
	must(send(prefix + "30838-5.htm"))
	login(0)
	check(33, 4, 57, 299999, 1868, 0, 1882, 0)
	visit(33, 30838, "5a")
	visit(33, 30164, "0")
	click(prefix + "30164-1.htm")
	page("30164-1a")
	check(33, 4, 57, 299999)
	add(57, 1)
	visit(33, 30164, "0")
	step("30164-1")
	login(0)
	check(33, 5, 57, 0)
	visit(33, 30164, "2")
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,6843,1 FROM generate_series(1,80)", c.id)
	login(0)
	visit(33, 30838, "6")
	click(prefix + "30838-7.htm")
	check(33, 5, 7113, 0)
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=6843", c.id)
	login(0)
	visit(33, 30838, "6")
	fail("30838-7", 7113)
	check(33, 5, 7113, 0)
	visit(33, 30838, "6")
	step("30838-7")
	must(send(prefix + "30838-7.htm"))
	login(0)
	check(33, -1, 7113, 1)
	s.journal[33] = 5
	if err := s.runDwarf(&dwarfStep{q: 33, n: 30838, action: "30838-7.htm"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(33, -1, 7113, 1)

	visit(37, 31520, "6")
	fail("31520-7", 6408)
	check(37, 7, 7113, 1, 6408, 0)
	visit(37, 31520, "6")
	step("31520-7")
	must(send(prefix + "31520-7.htm"))
	login(0)
	check(37, -1, 7113, 0, 6408, 1)
	s.journal[37] = 7
	if err := s.runDwarf(&dwarfStep{q: 37, n: 31520, action: "31520-7.htm"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(37, -1, 6408, 1)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1,1),($1,28,1)", c.id)
	login(0)
	equip := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x14}.ints(id, 0))) }
	gear := func(id int32) held {
		t.Helper()
		for _, v := range s.bag() {
			if v.ItemID == id {
				return v
			}
		}
		t.Fatalf("missing gear %d", id)
		return held{}
	}
	weapon := gear(1).ObjectID
	equip(weapon)
	equip(gear(28).ObjectID)
	if gear(1).EquippedSlot != 7 || gear(28).EquippedSlot != 11 {
		t.Fatal("gear setup")
	}
	s.Conn.(*packetSink).buf.Reset()
	equip(gear(6408).ObjectID)
	formalSkillFrame(t, s, 1)
	login(0)
	formalSkillFrame(t, s, 1)
	if !s.bag().dressed() {
		t.Fatal("formal wear not equipped")
	}
	for _, id := range []int32{1322, 1177, 1216} {
		mp := s.mp
		must(s.process(ctx, packet{0x2f}.ints(id, 0).bytes(0)))
		checkFormalRefusal(t, s)
		if mp <= 0 || len(s.pending) != 0 || s.mp != mp {
			t.Fatal("blocked skill", id)
		}
	}
	must(s.process(ctx, packet{0x11}.ints(10)))
	formalSkillFrame(t, s, 0)
	equip(gear(6408).ObjectID)
	formalSkillFrame(t, s, 1)
	for _, v := range s.bag() {
		if dressConflict(v.EquippedSlot) {
			t.Fatal(v)
		}
		if v.def.slot == 11 {
			equip(v.ObjectID)
			peerPackets(t, s, 37)
			if !s.bag().dressed() {
				t.Fatal("legs replaced formal wear")
			}
		}
	}
	equip(gear(6408).ObjectID)
	formalSkillFrame(t, s, 0)
	equip(gear(6408).ObjectID)
	formalSkillFrame(t, s, 1)
	equip(weapon)
	formalSkillFrame(t, s, 0)
	login(0)
	formalSkillFrame(t, s, 0)
	if s.bag().dressed() || gear(1).EquippedSlot != 7 {
		t.Fatal("weapon did not replace formal wear")
	}
}

func TestFormalPreowned(t *testing.T) {
	x := dwarfStep{q: 37, n: 31520, stage: 5, action: "talk", items: map[int32]int32{7076: 1, 7077: 1, 7078: 1, 7159: 1}, delta: map[int32]int32{}}
	x.resolve()
	if x.page != "31520-4.htm" {
		t.Fatal(x.page)
	}
	x.action = "31520-5.htm"
	x.resolve()
	if x.stage != 7 || x.count(7076) != 0 || x.count(7077) != 0 || x.count(7078) != 0 || x.count(7159) != 1 {
		t.Fatal(x)
	}
	x.action = "31520-7.htm"
	x.resolve()
	if x.stage != 7 || x.count(6408) != 0 {
		t.Fatal("missing shoes")
	}
}
