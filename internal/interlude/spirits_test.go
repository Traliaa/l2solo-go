package interlude

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestCraftsmanDialog(t *testing.T) {
	x := dwarfStep{q: 103, level: 11, race: 2, class: 38}
	start := func(v dwarfStep) dwarfStep { return villageEvent(t, v, 30307, "30307-05.htm", -1) }
	wrong := x
	wrong.race = 0
	if y := start(wrong); y.stage != 0 || y.page != "30307-00.htm" {
		t.Fatal("race")
	}
	wrong = x
	wrong.level--
	if y := start(wrong); y.stage != 0 || y.page != "30307-02.htm" {
		t.Fatal("level")
	}
	x = start(x)
	x = villageEvent(t, x, 30132, "talk", -1)
	x = villageEvent(t, x, 30144, "talk", -1)
	if x.stage != 3 || !x.has(970) || x.has(968) || x.has(969) {
		t.Fatal("voucher")
	}
	x.stage = 4
	x.items[1107] = 10
	x = villageEvent(t, x, 30144, "talk", -1)
	if x.stage != 5 || x.has(970) || x.has(1107) || !x.has(971) {
		t.Fatal("catcher")
	}
	x = villageEvent(t, x, 30132, "talk", -1)
	if x.stage != 6 || !x.has(972) {
		t.Fatal("oil")
	}
	x.stage = 7
	x.delta = map[int32]int32{973: 1}
	x = villageEvent(t, x, 30132, "talk", -1)
	if x.stage != 8 || !x.has(974) || x.has(973) {
		t.Fatal("head")
	}
	x = villageEvent(t, x, 30307, "talk", -1)
	if x.stage != -1 || x.count(975) != 1 || x.count(2509) != 500 || x.has(974) {
		t.Fatal("reward")
	}
	if y := villageEvent(t, x, 30307, "talk", -1); len(y.delta) != 0 {
		t.Fatal("duplicate")
	}
}

func TestMirrorWands(t *testing.T) {
	x := dwarfStep{q: 104, class: 0, level: 10}
	x = villageEvent(t, x, 30017, "30017-03.htm", -1)
	if x.stage != 1 || x.count(748) != 3 || x.formalSlots(nil, nil) != 3 {
		t.Fatal("three individual weapons")
	}
	for _, id := range []int32{30041, 30043, 30045} {
		if y := villageEvent(t, x, id, "talk", -1); y.stage != 2 || y.page != wolfFile(id, 1) {
			t.Fatal("guard", id)
		}
	}
	if y := villageEvent(t, x, 27003, "kill", -1); len(y.delta) != 0 {
		t.Fatal("no equipped weapon")
	}
	stock := []storage.InterludeItem{{ItemID: 748, EquippedSlot: 7, Quantity: 1}}
	abort := dwarfStep{q: 104, stage: 1, action: "abort", items: map[int32]int32{748: 2}, delta: map[int32]int32{}}
	if abort.mirrorEquipment(stock) != 0 {
		t.Fatal("equipped on abort")
	}
	abort.resolve()
	abort.cleanup()
	if abort.stage != 0 || abort.delta[748] != -3 {
		t.Fatal("abort")
	}
	// The hints are optional. Kill out of order and repeat a spirit.
	items := map[int32]int32{748: 2}
	for i, mob := range []int32{27005, 27005, 27003, 27004} {
		y := dwarfStep{q: 104, stage: 1, n: mob, action: "kill", items: items, delta: map[int32]int32{}}
		slot := y.mirrorEquipment(stock)
		y.resolve()
		if i == 1 && len(y.delta) != 0 {
			t.Fatal("duplicate spirit")
		}
		if (slot == 0) != (i == 3) {
			t.Fatal("wrong weapon removed", i)
		}
		for k, d := range y.delta {
			items[k] += d
		}
		x = y
	}
	if x.stage != 3 || items[748] != 0 || items[1135] != 1 || items[1136] != 1 || items[1137] != 1 {
		t.Fatal("capture", items)
	}
	x.delta = nil
	x = villageEvent(t, x, 30017, "talk", -1)
	if x.stage != -1 || x.count(747) != 1 || x.count(1835) != 1000 || x.has(1135) || x.has(1136) || x.has(1137) {
		t.Fatal("reward")
	}
	if y := villageEvent(t, x, 30017, "talk", -1); len(y.delta) != 0 {
		t.Fatal("duplicate reward")
	}
}

func TestCraftsmanPartySelection(t *testing.T) {
	a, b := &participant{}, &participant{}
	r := &partyRoster{members: []*participant{a, b}}
	for _, p := range r.members {
		p.party.Store(r)
		p.here.Store(&presence{})
		p.rememberCollection(103, 3)
	}
	s := &play{life: life{actor: a}}
	pick := func(draw int) *participant {
		s.pathDraw = func(limit int) int {
			if limit != 4 {
				t.Fatal("weights", limit)
			}
			return draw
		}
		return s.weightedRecipient(&npc{data: &npcData{}}, func(p *participant) *sealRun { return p.craftsman.Load() }).a
	}
	if pick(0) != a || pick(1) != a || pick(2) != a || pick(3) != b {
		t.Fatal("party draw")
	}
	b.here.Store(&presence{point: point{x: 1501}})
	if pick(3) != nil {
		t.Fatal("rerolled distant winner")
	}
}

func TestCraftsmanPartyPostgres(t *testing.T) {
	ctx, _, db, k := quest404Database(t)
	_, _, _, p := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	a, b := &participant{id: k.id, owner: k.owner}, &participant{id: p.id, owner: p.owner}
	group := &partyRoster{members: []*participant{a, b}}
	for _, v := range group.members {
		v.party.Store(group)
		v.here.Store(&presence{})
		v.rememberCollection(103, 3)
		exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,103,3)", v.id)
	}
	s := &play{ctx: ctx, game: &Game{db: db, q: storage.New(db)}, user: k.owner, selected: &character{ObjectID: k.id}, life: life{actor: a}}
	s.game.defs = itemDefs{973: {stackable: true}}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,970,1),($2,1107,9)", k.id, p.id)
	check := func(id, item, qty, stage int32) {
		t.Helper()
		var got, cond int32
		must(db.QueryRowContext(ctx, "SELECT COALESCE((SELECT SUM(quantity) FROM interlude_items WHERE character_id=$1 AND item_id=$2),0),stage FROM interlude_quests WHERE character_id=$1 AND quest_id=103", id, item).Scan(&got, &cond))
		if got != qty || cond != stage {
			t.Fatalf("item %d: %d/%d stage %d/%d", item, got, qty, cond, stage)
		}
	}
	c := sealCandidate{b, b.craftsman.Load()}
	must(s.applyCraftDrop(c, group, 970))
	check(p.id, 1107, 10, 4)
	check(k.id, 970, 1, 3)
	if err := s.applyCraftDrop(c, group, 970); !errors.Is(err, errRefused) {
		t.Fatal("stale", err)
	}
	exec("UPDATE interlude_quests SET stage=6 WHERE quest_id=103 AND character_id IN ($1,$2)", k.id, p.id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,972,1)", k.id)
	a.rememberCollection(103, 6)
	// Force the last conditional update to fail after the oil/head swap.
	if err := s.applyCraftDrop(sealCandidate{b, b.craftsman.Load()}, group, 972); !errors.Is(err, errRefused) {
		t.Fatal("rollback", err)
	}
	check(k.id, 972, 1, 6)
	check(k.id, 973, 0, 6)
	b.rememberCollection(103, 6)
	must(s.applyCraftDrop(sealCandidate{b, b.craftsman.Load()}, group, 972))
	check(k.id, 972, 0, 6)
	check(k.id, 973, 1, 6)
	check(p.id, 973, 0, 7)
}

// Requires a privately imported 0.1.27 package and an isolated quest DB.
func TestMirrorWandSession(t *testing.T) {
	root := os.Getenv("TEST_CT0_SPIRITS")
	if root == "" || os.Getenv("TEST_QUEST404_DB") == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.dwarves == nil || p.dwarves.pages[104] == nil {
		t.Fatal("missing Spirit of Mirrors")
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[10])
	must(err)
	var s *play
	login := func() {
		t.Helper()
		if s != nil {
			s.leave()
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
	}
	login()
	defer func() { s.leave() }()
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatal("missing", cmd)
		}
		must(s.process(ctx, packet{0x21}.text(cmd)))
	}
	visit := func(id int32) { t.Helper(); visitServiceNPC(t, s, id); click("Script") }
	wands := func(want int, equipped bool) int32 {
		t.Helper()
		ids := map[int32]bool{}
		var oid int32
		worn := false
		for _, v := range s.bag() {
			if v.ItemID != 748 {
				continue
			}
			if v.Quantity != 1 || ids[v.ObjectID] {
				t.Fatal("invalid wand", v.ObjectID)
			}
			ids[v.ObjectID] = true
			worn = worn || v.EquippedSlot == 7
			oid = v.ObjectID
		}
		if len(ids) != want || worn != equipped {
			t.Fatal("wands", len(ids), worn)
		}
		return oid
	}
	start := func() {
		visit(30017)
		click("Script Q00104_SpiritOfMirrors 30017-03.htm")
		oid := wands(3, false)
		must(s.process(ctx, packet{0x14}.ints(oid, 0)))
		wands(3, true)
	}
	start()
	must(s.process(ctx, packet{0x64}.ints(104)))
	login()
	wands(0, false)
	start()
	visit(30041)
	for i, id := range []int32{27004, 27003, 27005} {
		n := &npc{data: &npcData{ID: id}}
		must(s.dwarfKill(n, false))
		must(s.dwarfKill(n, false))
		login()
		wands(2-i, i < 2)
		if s.count(1135+id-27003) != 1 {
			t.Fatal("bound wand", id)
		}
	}
	if s.journal[104] != 3 {
		t.Fatal("stage", s.journal[104])
	}
	visit(30017)
	login()
	visit(30017)
	if s.journal[104] != -1 || s.count(747) != 1 || s.count(1135)+s.count(1136)+s.count(1137) != 0 {
		t.Fatal("final reward")
	}
}

func TestGallintRussianPages(t *testing.T) {
	pages := map[string]string{}
	localizeMirrors(pages)
	if len(pages) != 9 || !strings.Contains(pages["30017-01.htm"], "с 10-го уровня") || !hasBypass(pages["30017-02.htm"], "Script Q00104_SpiritOfMirrors 30017-03.htm") {
		t.Fatal("missing requirement or accept action")
	}
	for _, level := range []int32{9, 10} {
		x := dwarfStep{q: 104, class: 10, level: level, n: 30017, action: "talk"}
		x.mirrors()
		if (level == 9 && x.page != "30017-01.htm") || (level == 10 && x.page != "30017-02.htm") {
			t.Fatal(level, x.page)
		}
	}
}
