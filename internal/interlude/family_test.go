package interlude

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFamilyPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_FAMILY")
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

	login(24)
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
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT family_fail CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, item))
		err := send(prefix + name + ".htm")
		exec("ALTER TABLE interlude_items DROP CONSTRAINT family_fail")
		if err == nil {
			t.Fatal("missing DB failure")
		}
		login(0)
	}
	for _, id := range []int32{42, 43, 44} {
		r := familyRoutes[id]
		login(r.level - 1)
		visit(id, r.manager, "00a")
		must(send(prefix + wolfFile(r.manager, 1)))
		check(id, 0)
		login(r.level)
		if id == 43 && p.wing != nil {
			visitServiceNPC(t, s, 30829)
			click("Script")
			click(wingScript + "talk")
			if s.page != p.wing.pages["30829-03.htm"] {
				t.Fatal("Little Wing lost")
			}
			check(id, 0)
		}
		start := func() { visit(id, r.manager, "00"); step(fmt.Sprintf("%d-01", r.manager)) }
		start()
		visit(id, r.manager, "01a")
		must(send(prefix + wolfFile(r.manager, 3)))
		check(id, 1)
		give := func() {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, r.weapon)
			login(0)
		}
		give()
		weapon := s.itemObject(r.weapon)
		must(s.process(ctx, packet{0x14}.ints(weapon, 0)))
		if s.findItem(r.weapon) != nil || s.itemObject(r.weapon) != weapon {
			t.Fatal("not equipped", id)
		}
		visit(id, r.manager, "02")
		exec(fmt.Sprintf("ALTER TABLE interlude_quests ADD CONSTRAINT family_stage CHECK(character_id<>%d OR quest_id<>%d OR stage<>2) NOT VALID", c.id, id))
		err := send(prefix + wolfFile(r.manager, 3))
		exec("ALTER TABLE interlude_quests DROP CONSTRAINT family_stage")
		if err == nil {
			t.Fatal("missing weapon failure")
		}
		login(0)
		check(id, 1)
		if s.findItem(r.weapon) != nil || s.itemObject(r.weapon) != weapon {
			t.Fatal("failed handover unequipped weapon", id)
		}
		pay := func() {
			visit(id, r.manager, "02")
			step(fmt.Sprintf("%d-03", r.manager))
			must(send(prefix + wolfFile(r.manager, 3)))
			login(0)
			check(id, 2, r.weapon, 0)
			if s.itemObject(r.weapon) != 0 {
				t.Fatal("weapon retained")
			}
			visit(id, r.manager, "03a")
		}
		pay()
		hunt := func(mobID, n int32) {
			t.Helper()
			var mob *npc
			for _, m := range p.mobiles {
				if m.data.ID == mobID && m.hp > 0 {
					mob = m
					break
				}
			}
			if mob == nil {
				t.Fatal("missing mob", mobID)
			}
			pos := mob.location()
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
			s.actor.here.Store(&presence{pos, s.base().level})
			must(s.syncNPCs())
			must(s.land(mob, time.Now(), mob.maxHP))
			for i := int32(1); i < n; i++ {
				must(s.dwarfKill(mob, false))
			}
		}
		hunt(r.mobs[0], 1)
		check(id, 2, r.piece, 1)
		abort(id)
		check(id, 0, r.piece, 0, r.weapon, 0)
		start()
		give()
		pay()
		if id == 44 && p.dwarves.pages[39] != nil {
			visit(39, 30334, "0")
			step("30334-1")
			visit(39, 30332, "0")
			step("30332-1")
		}
		hunt(r.mobs[0], 15)
		login(0)
		check(id, 2, r.piece, 15)
		if id == 44 {
			hunt(r.mobs[2], 6)
			hunt(r.mobs[1], 10)
		} else {
			hunt(r.mobs[1], 16)
		}
		login(0)
		check(id, 3, r.piece, 30)
		if id == 44 && p.dwarves.pages[39] != nil {
			check(39, 2, 7178, 25, 7179, 6)
		}
		visit(id, r.manager, "04")
		fail(fmt.Sprintf("%d-05", r.manager), r.mapID)
		check(id, 3, r.piece, 30, r.mapID, 0)
		visit(id, r.manager, "04")
		step(fmt.Sprintf("%d-05", r.manager))
		login(0)
		check(id, 4, r.piece, 0, r.mapID, 1)
		visit(id, r.manager, "05a")
		visit(id, r.recipient, "05")
		step(fmt.Sprintf("%d-06", r.recipient))
		login(0)
		check(id, 5, r.mapID, 0)
		visit(id, r.recipient, "06a")
		visit(id, r.manager, "06")
		fail(fmt.Sprintf("%d-07", r.manager), r.ticket)
		check(id, 5, r.ticket, 0)
		visit(id, r.manager, "06")
		step(fmt.Sprintf("%d-07", r.manager))
		must(send(prefix + wolfFile(r.manager, 7)))
		s.journal[id] = 5
		if err := s.runDwarf(&dwarfStep{q: id, n: r.manager, action: wolfFile(r.manager, 7)}); !errors.Is(err, errRefused) {
			t.Fatal("stale claim", err)
		}
		login(0)
		check(id, -1, r.ticket, 1, r.control, 0)
		visitServiceNPC(t, s, r.manager)
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		if s.page != p.stories["alreadycompleted"] {
			t.Fatal("completed quest offered again", id)
		}
		must(send(prefix + wolfFile(r.manager, 1)))
		check(id, -1, r.ticket, 1)
		choose := func(entry, count int32) error { return s.process(ctx, packet{0xa7}.ints(101, entry, count)) }
		open := func() {
			visitServiceNPC(t, s, r.manager)
			click(fmt.Sprintf("npc_%d_multisell 101", s.target))
			if s.petVendor != s.target {
				t.Fatal("missing exchange")
			}
		}
		must(choose(r.entry, 1))
		open()
		must(choose(r.entry, 2))
		must(choose(4, 1))
		check(id, -1, r.ticket, 1, r.control, 0)
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT family_control CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, r.control))
		err = choose(r.entry, 1)
		exec("ALTER TABLE interlude_items DROP CONSTRAINT family_control")
		if err == nil {
			t.Fatal("exchange must roll back")
		}
		login(0)
		check(id, -1, r.ticket, 1, r.control, 0)
		open()
		must(choose(r.entry, 1))
		must(choose(r.entry, 1))
		open()
		must(choose(r.entry, 1))
		login(0)
		check(id, -1, r.ticket, 0, r.control, 1)
		var controls int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, r.control).Scan(&controls))
		if controls != 1 {
			t.Fatal("duplicate pet", controls)
		}
		control := s.itemObject(r.control)
		for range 2 {
			must(s.process(ctx, packet{0x14}.ints(control, 0)))
			if s.pet.id == 0 || s.petControl != control || s.pet.template.npc.ID != r.baby || s.pet.template.npc.Level != 25 {
				t.Fatal("wrong pet", id)
			}
			must(s.process(ctx, packet{0x45}.ints(19, 0).bytes(0)))
			if s.pet.id != 0 {
				t.Fatal("dismiss")
			}
			login(0)
		}
	}
}
