package interlude

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestForestPostgres(t *testing.T) {
	t.Run("direct", func(t *testing.T) { checkForest(t, false) })
	t.Run("recovery", func(t *testing.T) { checkForest(t, true) })
}
func checkForest(t *testing.T, recovery bool) {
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
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
	var s *play
	var xp int64
	login := func(level int) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			xp = p.experience.ToLevel[level]
			_, e := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, xp)
			must(e)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	login(62)
	defer func() { s.leave() }()
	sp := s.selected.Sp
	const truth = "Script Q00021_HiddenTruth "
	send := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing %s on %.120s", cmd, s.page)
		}
		send(cmd)
	}
	page := func(q int32, file string) {
		t.Helper()
		if s.page == "" || s.page != p.dwarves.pages[q][file] {
			t.Fatalf("expected %d %s got %.100s", q, file, s.page)
		}
	}
	talk := func(id int32, prefix string, steps ...string) {
		t.Helper()
		visitServiceNPC(t, s, id)
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		for _, a := range steps {
			click(prefix + fmt.Sprintf("%d-%s.htm", id, a))
		}
	}
	ghost := func(n *npc, prefix string, steps ...string) {
		t.Helper()
		if n == nil {
			t.Fatal("missing ghost")
		}
		a := n.location()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
		s.actor.here.Store(&presence{a, s.base().level})
		must(s.syncNPCs())
		s.target = 0
		for range 2 {
			must(s.process(ctx, packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)))
		}
		if s.pageSource != n {
			t.Fatal("ghost menu", n.data.ID)
		}
		click("Script")
		for _, a := range steps {
			click(prefix + fmt.Sprintf("%d-%s.htm", n.data.ID, a))
		}
	}
	check := func(id, stage int32, items ...int32) {
		t.Helper()
		if s.journal[id] != stage || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatalf("quest %d stage %d want %d xp %d/%d sp %d/%d", id, s.journal[id], stage, s.selected.Xp, xp, s.selected.Sp, sp)
		}
		for i := 0; i < len(items); i += 2 {
			if s.count(items[i]) != items[i+1] {
				t.Fatal("item", items[i], s.count(items[i]), items[i+1])
			}
		}
	}
	fail := func(cmd, table, condition string) {
		t.Helper()
		if os.Getenv("TEST_CT0_RUNE_FAILURE") != "1" {
			return
		}
		_, e := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT forest_failure CHECK(%s) NOT VALID", table, condition))
		must(e)
		failure := s.process(ctx, packet{0x21}.text(cmd))
		_, e = db.ExecContext(ctx, "ALTER TABLE "+table+" DROP CONSTRAINT forest_failure")
		must(e)
		if failure == nil || !strings.Contains(failure.Error(), "forest_failure") {
			t.Fatal("expected DB failure", failure)
		}
		login(0)
	}
	abort := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x64}.ints(id))); login(0) }
	talk(31522, truth)
	page(21, "31522-03.htm")
	send(truth + "31522-02.htm")
	check(21, 0)
	login(63)
	const tragedy = "Script Q00022_TragedyInVonHellmannForest "
	talk(31334, tragedy, "02")
	page(22, "31334-03.htm")
	send(tragedy + "31334-04.htm")
	check(22, 0)
	start := func() {
		t.Helper()
		talk(31522, truth, "04", "01", "02")
		talk(31523, truth, "02", "03")
		check(21, 2)
		ghost(s.guide.duke, truth, "02", "03", "04", "05", "06")
		check(21, 3)
	}
	start()
	abort(21)
	check(21, 0)
	start()
	login(0)
	talk(31523, truth)
	ghost(s.guide.duke, truth)
	ghost(s.guide.page, truth)
	page(21, "31525-01.htm")
	talk(31526, truth)
	send(truth + "31526-14.htm")
	check(21, 3, 7140, 0)
	at := s.guide.started
	for i, sec := range []int{4, 9, 21} {
		must(s.guideTick(at.Add(time.Duration(sec) * time.Second)))
		if s.guide.step != i+1 {
			t.Fatal("page", i)
		}
	}
	must(s.guideTick(at.Add(38 * time.Second)))
	ghost(s.guide.page, truth)
	check(21, 3)
	must(s.guideTick(at.Add(39 * time.Second)))
	login(0)
	talk(31523, truth)
	ghost(s.guide.duke, truth)
	ghost(s.guide.page, truth)
	check(21, 4)
	talk(31526, truth, "02", "01", "03", "04", "05", "06", "07", "08", "12", "13", "09", "12")
	check(21, 5)
	login(0)
	talk(31526, truth, "12", "14")
	send(truth + "31526-14.htm")
	check(21, 6, 7140, 1)
	talk(31350, truth)
	talk(31350, truth)
	login(0)
	talk(31349, truth)
	check(21, 6)
	talk(31348, truth)
	check(21, 7)
	finish := func() { t.Helper(); talk(31328, truth, "02", "03", "04") }
	finish()
	fail(truth+"31328-05.htm", "interlude_items", fmt.Sprintf("character_id<>%d OR item_id<>7141", c.id))
	check(21, 7, 7140, 1, 7141, 0)
	finish()
	click(truth + "31328-05.htm")
	send(truth + "31328-05.htm")
	login(0)
	check(21, -1, 7140, 0, 7141, 1)
	talk(31328, truth)
	page(21, "31328-06.htm")
	s.journal[21] = 7
	if err := s.runDwarf(&dwarfStep{q: 21, n: 31328, action: "31328-05.htm"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(21, -1, 7141, 1)
	login(62)
	talk(31334, tragedy, "02")
	page(22, "31334-03.htm")
	login(63)
	accept := func() { t.Helper(); talk(31334, tragedy, "02", "04"); send(tragedy + "31334-04.htm"); check(22, 1) }
	accept()
	talk(31334, tragedy, "07")
	check(22, 3, 7141, 1)
	abort(22)
	check(22, 0, 7141, 0)
	accept()
	talk(31334, tragedy, "07")
	check(22, 2)
	login(0)
	talk(31328, tragedy)
	page(22, "31328-01.htm")
	talk(31328, tragedy)
	page(22, "31328-01b.htm")
	check(22, 3, 7141, 1)
	talk(31334, tragedy, "07", "08")
	check(22, 4)
	talk(31334, tragedy)
	page(22, "31334-09.htm")
	var day, night *npc
	for _, n := range p.mobiles {
		if !skullMob(n.data.ID) {
			continue
		}
		switch n.forestPeriod {
		case "day":
			day = n
		case "night":
			night = n
		}
	}
	if day == nil || night == nil {
		t.Fatal("missing alternating spawns")
	}
	move := func(n *npc) {
		t.Helper()
		a := n.location()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
		s.actor.here.Store(&presence{a, s.base().level})
		must(s.syncNPCs())
	}
	move(day)
	if s.visible[day.id] != nil {
		t.Fatal("daytime spawn at night")
	}
	move(night)
	if s.visible[night.id] == nil {
		t.Fatal("night spawn hidden")
	}
	g.reference = time.Now().Add(-65 * time.Minute)
	move(night)
	if s.visible[night.id] != nil {
		t.Fatal("night spawn during day")
	}
	move(day)
	if s.visible[day.id] == nil {
		t.Fatal("daytime spawn hidden")
	}
	for _, draw := range []int{10, 9} {
		s.pathDraw = func(int) int { return draw }
		target := &npc{id: day.id, data: day.data, point: day.point, hp: day.maxHP, maxHP: day.maxHP}
		must(s.land(target, time.Now(), target.maxHP))
		xp, sp = s.selected.Xp, s.selected.Sp
		if draw == 10 {
			check(22, 4, 7142, 0)
		}
	}
	s.pathDraw = nil
	check(22, 5, 7142, 1)
	login(0)
	xp, sp = s.selected.Xp, s.selected.Sp // Include ordinary combat rewards persisted by the two kills.
	talk(31334, tragedy, "12", "13")
	check(22, 7, 7142, 0)
	talk(31334, tragedy)
	page(22, "31334-15.htm")
	func() {
		ctx2, _, db2, other := quest404Database(t)
		_, e := db2.ExecContext(ctx2, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", other.id, p.experience.ToLevel[63])
		must(e)
		_, e = db2.ExecContext(ctx2, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,21,-1),($1,22,5)", other.id)
		must(e)
		_, e = db2.ExecContext(ctx2, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7141,1),($1,7142,1)", other.id)
		must(e)
		owner := s
		s = &play{game: g, user: other.owner, ctx: ctx2, stream: &stream{Conn: &packetSink{}}}
		defer func() { s.leave(); s = owner }()
		must(s.list(ctx2))
		must(s.process(ctx2, packet{13}.ints(0)))
		must(s.process(ctx2, packet{3}))
		talk(31334, tragedy)
		page(22, "31334-11.htm")
		ghost(g.forest.priest, tragedy)
		page(22, "31528-03.htm")
		send(tragedy + "31528-08.htm")
		if s.journal[22] != 5 || s.count(7142) != 1 || g.forest.owner != c.id {
			t.Fatal("another character took the priest")
		}
	}()
	s.forestTick(time.Now().Add(121 * time.Second))
	if g.forest.priest != nil {
		t.Fatal("priest expiry")
	}
	talk(31334, tragedy, "13")
	ghost(g.forest.priest, tragedy, "02", "04", "05", "06", "07", "08")
	send(tragedy + "31528-08.htm")
	check(22, 8)
	s.forestTick(time.Now().Add(4 * time.Second))
	if g.forest.priest != nil {
		t.Fatal("priest release")
	}
	talk(31328, tragedy, "03")
	login(0)
	check(22, 8, 7141, 0)
	talk(31328, tragedy, "05", "06", "07", "08", "09")
	check(22, 9, 7143, 1)
	talk(31529, tragedy, "02", "03")
	login(0)
	talk(31529, tragedy, "04", "05", "06", "07", "08", "09")
	login(0)
	talk(31529, tragedy, "11", "13a")
	send(tragedy + "31529-11.htm")
	check(22, 10, 7144, 1)
	summon := func() *npc {
		t.Helper()
		talk(31527, tragedy, "02")
		page(22, "31527-02.htm")
		n := g.forest.well
		if n == nil {
			t.Fatal("soul missing")
		}
		move(n)
		return n
	}
	n := summon()
	talk(31527, tragedy, "02")
	page(22, "31527-03.htm")
	move(n)
	must(s.land(n, g.forest.wellStart.Add(1*time.Second), 1))
	must(s.land(n, g.forest.wellStart.Add(89*time.Second), 1))
	check(22, 10, 7144, 1, 7145, 0)
	s.forestTick(g.forest.wellStart.Add(120 * time.Second))
	if g.forest.well != nil {
		t.Fatal("well expiry")
	}
	login(0)
	talk(31529, tragedy)
	page(22, "31529-14.htm")
	n = summon()
	must(s.land(n, g.forest.wellStart.Add(90*time.Second), 1))
	must(s.land(n, g.forest.wellStart.Add(91*time.Second), 1))
	check(22, 11, 7144, 0, 7145, 1)
	login(0)
	talk(31529, tragedy)
	check(22, 12)
	talk(31527, tragedy)
	talk(31527, tragedy)
	check(22, 13, 7146, 1)
	login(0)
	talk(31529, tragedy)
	talk(31529, tragedy)
	check(22, 14, 7146, 0, 7145, 0, 7147, 1)
	talk(31328, tragedy, "11")
	check(22, 15, 7147, 0)
	login(0)
	talk(31328, tragedy, "13", "14", "15", "16", "17", "18", "19")
	check(22, 16)
	visitServiceNPC(t, s, 31328)
	click("Script")
	fail(tragedy+"talk", "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
	check(22, 16)
	talk(31328, tragedy)
	page(22, "31328-20.htm")
	xp += 345966
	sp += 31578
	send(tragedy + "talk")
	login(0)
	check(22, -1, 7141, 0, 7142, 0, 7143, 1, 7144, 0, 7145, 0, 7146, 0, 7147, 0)
	s.journal[22] = 16
	if err := s.runDwarf(&dwarfStep{q: 22, n: 31328, action: "talk"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(22, -1)
	const heart = "Script Q00023_LidiasHeart "
	const inhabitants = "Script Q00024_InhabitantsOfTheForestOfTheDead "
	talk(31328, heart)
	page(23, "31328-00a.htm")
	send(heart + "31328-02.htm")
	check(23, 0)
	login(64)
	shelf := func() {
		talk(31328, heart, "02", "03", "05", "06")
		check(23, 2, 7063, 1, 7149, 1)
		talk(31526, heart, "01")
	}
	shelf()
	if recovery {
		talk(31526, heart, "03", "04", "05")
		check(23, 3, 7148, 1)
		abort(23)
		check(23, 0, 7148, 1, 7063, 0, 7149, 0)
		shelf()
	}
	for _, k := range []string{"07", "08", "09", "10", "11"} {
		click(heart + "31526-" + k + ".htm")
	}
	if !recovery {
		check(23, 3, 7148, 0, 7064, 1)
		login(0)
		talk(31526, heart, "03", "04", "05")
	}
	check(23, 4, 7148, 1, 7064, 1)
	login(0)
	talk(31328, heart, "09", "10", "11")
	check(23, 5)
	login(0)
	talk(31328, heart, "12", "15", "16", "17", "18", "19")
	check(23, 6)
	talk(31523, heart, "02")
	talk(31523, heart)
	page(23, "31523-03.htm")
	ghost(g.forest.duke, heart, "02", "03", "04")
	check(23, 7, 7064, 0)
	talk(31523, heart, "05")
	if recovery {
		previous := s
		login(0)
		if !previous.digUntil.IsZero() {
			t.Fatal("dig crossed character selection")
		}
		check(23, 7, 7149, 1)
		talk(31523, heart, "05")
	}
	first := s.digUntil
	talk(31523, heart, "05")
	if first.IsZero() || first != s.digUntil {
		t.Fatal("dig timer")
	}
	must(s.lidiaTick(first.Add(-time.Millisecond)))
	check(23, 7, 7149, 1)
	must(s.lidiaTick(first))
	must(s.lidiaTick(first.Add(time.Second)))
	check(23, 8, 7149, 2)
	login(0)
	talk(31386, heart)
	talk(31530, heart, "02")
	send(heart + "31530-02.htm")
	check(23, 10, 7150, 1, 7149, 1)
	login(0)
	money := s.count(57)
	visitServiceNPC(t, s, 31386)
	fail("Script", "interlude_quests", fmt.Sprintf("character_id<>%d OR quest_id<>23 OR stage<>-1", c.id))
	check(23, 10, 7150, 1, 57, money)
	talk(31386, heart)
	page(23, "31386-03.htm")
	send("Script")
	login(0)
	check(23, -1, 57, money+100000, 7148, 1, 7149, 0, 7150, 0, 7063, 0)
	talk(31386, heart)
	page(23, "31386-04.htm")
	s.journal[23] = 10
	if err := s.runDwarf(&dwarfStep{q: 23, n: 31386, action: "talk"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(23, -1, 57, money+100000)
	talk(31389, inhabitants)
	page(24, "31389-02.htm")
	login(65)
	start24 := func() {
		talk(31389, inhabitants, "03")
		send(inhabitants + "31389-03.htm")
		check(24, 1, 7152, 1)
		talk(31531, inhabitants, "02")
		talk(31389, inhabitants, "08")
		login(0)
		talk(31389, inhabitants, "10", "11", "12", "13")
		check(24, 3, 7153, 1, 7152, 0)
		var guard *npc
		for _, mob := range p.mobiles {
			if mob.data.ID == 25332 {
				guard = mob
			}
		}
		if guard == nil {
			t.Fatal("missing Dorian")
		}
		move(guard)
		must(s.lidiaTick(time.Now()))
		check(24, 3, 7153, 1)
		g.reference = time.Now()
		move(guard)
		for _, n := range s.visible {
			if n.data.ID == 31389 || n.data.ID == 31386 {
				t.Fatal("day NPC visible at night")
			}
		}
		if s.visible[guard.id] == nil {
			t.Fatal("night Dorian missing")
		}
		must(s.lidiaTick(time.Now()))
		must(s.lidiaTick(time.Now()))
		check(24, 4, 7153, 0, 7154, 1)
		g.reference = time.Now().Add(-65 * time.Minute)
		talk(31389, inhabitants, "16a", "17", "18", "19")
		check(24, 5, 7154, 0)
		g.reference = time.Now()
		talk(31532, inhabitants, "02", "03", "04")
		login(0)
		talk(31532, inhabitants, "06")
	}
	start24()
	check(24, 6, 7065, 0, 7148, 0)
	login(0)
	talk(31532, inhabitants, "10")
	if recovery {
		abort(24)
		check(24, 0, 7148, 0)
		g.reference = time.Now().Add(-65 * time.Minute)
		start24()
		check(24, 7, 7065, 1, 7148, 0)
		g.reference = time.Now().Add(-65 * time.Minute)
		talk(31389, inhabitants)
		talk(31389, inhabitants)
		check(24, 8, 7148, 1)
		g.reference = time.Now()
		talk(31532, inhabitants, "06", "09", "10")
	}
	login(0)
	talk(31532, inhabitants, "14")
	login(0)
	talk(31532, inhabitants, "16", "18", "19")
	check(24, 9, 7065, 0, 7148, 0)
	var victim *npc
	for _, mob := range p.mobiles {
		if totemMob(mob.data.ID) && mob.inPeriod(true) {
			victim = mob
			break
		}
	}
	if victim == nil {
		t.Fatal("night totem mob")
	}
	move(victim)
	for _, draw := range []int{10, 9, 0} {
		s.pathDraw = func(int) int { return draw }
		target := &npc{id: victim.id, data: victim.data, point: victim.point, hp: victim.maxHP, maxHP: victim.maxHP, forestPeriod: victim.forestPeriod}
		must(s.land(target, time.Now(), target.maxHP))
		if draw == 10 && s.journal[24] != 9 {
			t.Fatal("totem chance")
		}
	}
	s.pathDraw = nil
	login(0)
	xp, sp = s.selected.Xp, s.selected.Sp
	check(24, 10, 7151, 1)
	talk(31522, inhabitants, "02", "03")
	login(0)
	talk(31522, inhabitants, "05", "06", "07", "08")
	check(24, 11, 7151, 0)
	talk(31522, inhabitants, "10", "13", "14", "15", "16", "17")
	login(0)
	talk(31522, inhabitants, "19", "20")
	fail(inhabitants+"31522-21.htm", "interlude_items", fmt.Sprintf("character_id<>%d OR item_id<>7156", c.id))
	check(24, 11, 7156, 0)
	talk(31522, inhabitants, "19", "20", "21")
	send(inhabitants + "31522-21.htm")
	login(0)
	check(24, -1, 7156, 1)
	talk(31522, inhabitants)
	page(24, "31522-22.htm")
	s.journal[24] = 11
	if err := s.runDwarf(&dwarfStep{q: 24, n: 31522, action: "31522-21.htm"}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(24, -1, 7156, 1)
	const hiding = "Script Q00025_HidingBehindTheTruth "
	talk(31349, hiding)
	page(25, "31349-00.htm")
	send(hiding + "31349-02.htm")
	check(25, 0, 7156, 1)
	login(66)
	if recovery {
		talk(31349, hiding, "02")
		abort(25)
		check(25, 0, 7156, 0)
	}
	talk(31349, hiding, "02", "03")
	if recovery {
		check(25, 2, 7156, 0)
		talk(31522, hiding)
		login(0)
		talk(31522, hiding)
		check(25, 3, 7156, 1)
		talk(31349, hiding, "03")
	}
	page(25, "31349-05.htm")
	click(hiding + "31349-06.htm")
	click(hiding + "31349-07.htm")
	click(hiding + "31349-10.htm")
	talk(31348, hiding, "02", "03", "04", "05", "06", "07")
	send(hiding + "31348-07.htm")
	check(25, 5, 7156, 0, 7157, 1)
	talk(31522, hiding, "04")
	talk(31533, hiding, "02")
	talk(31534, hiding, "02")
	check(25, 6)
	bookshelf := func() { t.Helper(); talk(31535, hiding, "02", "03") }
	bookshelf()
	check(25, 7)
	triol := s.hidingNPC
	if triol == nil || triol.data.ID != 27218 || triol.hate[s.actor] != 999 {
		t.Fatal("missing Triol")
	}
	bookshelf()
	if triol != s.hidingNPC {
		t.Fatal("duplicate Triol")
	}
	if recovery {
		login(0)
		check(25, 7, 7157, 1)
		bookshelf()
		if s.hidingNPC == nil || s.hidingNPC == triol {
			t.Fatal("missing new Triol")
		}
		must(s.dwarfKill(triol, false))
		check(25, 7, 7158, 0)
		triol = s.hidingNPC
		// Expire the original guardian and reject a late kill before re-summoning.
		g.spirits.snapshot(time.Now().Add(301 * time.Second))
		must(s.dwarfKill(triol, false))
		check(25, 7, 7158, 0)
		bookshelf()
		if s.hidingNPC == nil || s.hidingNPC == triol {
			t.Fatal("expired guardian blocked retry")
		}
		triol = s.hidingNPC
	}
	move(triol)
	must(s.land(triol, time.Now(), triol.maxHP))
	must(s.dwarfKill(triol, false))
	login(0)
	xp, sp = s.selected.Xp, s.selected.Sp
	check(25, 8, 7158, 1, 7157, 1)
	bookshelf()
	page(25, "31535-04.htm")
	click(hiding + "31535-05.htm")
	send(hiding + "31535-05.htm")
	check(25, 9, 7066, 1, 7157, 0)
	talk(31522, hiding)
	talk(31532, hiding, "02")
	login(0)
	check(25, 10, 7066, 0)
	talk(31532, hiding, "02", "03", "04", "05", "06")
	talk(31531, hiding, "02")
	check(25, 12)
	if recovery {
		login(0)
		talk(31531, hiding, "02")
	}
	if s.hidingNPC == nil || s.hidingNPC.data.ID != 31536 {
		t.Fatal("missing coffin")
	}
	if recovery {
		old := s.hidingNPC
		g.spirits.snapshot(time.Now().Add(21 * time.Second))
		talk(31531, hiding, "02")
		if old == s.hidingNPC {
			t.Fatal("coffin retry")
		}
	}
	ghost(s.hidingNPC, hiding)
	send("Script")
	check(25, 13, 7155, 1)
	talk(31532, hiding)
	login(0)
	check(25, 14, 7155, 0)
	talk(31532, hiding, "09", "10", "11", "12", "13", "14", "15", "16", "17", "18")
	talk(31522, hiding, "07", "08", "09", "10", "11", "12")
	check(25, 16, 7158, 1)
	stage, recipient, finishPage := int32(17), int32(31532), "31532-20.htm"
	rings, necklaces := 2, 0
	choice := "15"
	if recovery {
		stage, recipient, finishPage = 18, 31522, "31522-15.htm"
		choice = "16"
		rings, necklaces = 0, 1
	}
	talk(31348, hiding, "10", "11", "12", "13", "14", choice)
	login(0)
	check(25, stage, 7158, 0)
	talk(recipient, hiding)
	fail(hiding+finishPage, "interlude_characters", fmt.Sprintf("object_id<>%d OR xp<=%d", c.id, xp))
	check(25, stage, 874, 0, 905, 0, 936, 0)
	talk(recipient, hiding)
	click(hiding + finishPage)
	xp += 572277
	sp += 53750
	send(hiding + finishPage)
	login(0)
	verify := func() {
		t.Helper()
		check(25, 0, 874, 1, 7155, 0, 7156, 0, 7157, 0, 7158, 0, 7066, 0)
		counts := map[int32]int{}
		for _, v := range s.bag() {
			switch v.ItemID {
			case 874, 905, 936:
				if v.Quantity != 1 {
					t.Fatal("stacked jewellery")
				}
				counts[v.ItemID]++
			}
		}
		if counts[874] != 1 || counts[905] != rings || counts[936] != necklaces {
			t.Fatal("incorrect jewellery", counts)
		}
	}
	verify()
	s.journal[25] = stage
	if err := s.runDwarf(&dwarfStep{q: 25, n: recipient, action: finishPage}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	verify()
	talk(31349, hiding, "02", "03")
	send(hiding + finishPage)
	check(25, 2, 7156, 0)
	abort(25)
	verify()
}

func TestForestNightCycle(t *testing.T) {
	b := &npc{maxHP: 100, hp: 100, forestPeriod: "night"}
	r := &raidParty{boss: b}
	b.raid = r
	start := time.Unix(1000, 0)
	r.hellmannCycle(start, start, true)
	actor := &participant{}
	actor.here.Store(&presence{})
	b.hate = map[*participant]int64{actor: 1}
	dawn := start.Add(time.Hour)
	r.hellmannCycle(start, dawn, false)
	if !b.inPeriod(false) {
		t.Fatal("raid vanished mid-combat")
	}
	actor.here.Store(nil)
	r.hellmannCycle(start, dawn.Add(29*time.Second), false)
	if !b.inPeriod(false) {
		t.Fatal("early despawn")
	}
	r.hellmannCycle(start, dawn.Add(30*time.Second), false)
	if b.inPeriod(false) {
		t.Fatal("raid stayed after combat")
	}
	b.hp = 15
	next := start.Add(4 * time.Hour)
	r.hellmannCycle(start, next, true)
	if b.health(next, 0) != b.maxHP {
		t.Fatal("night respawn")
	}
}

func TestForestPrequels(t *testing.T) {
	for _, x := range []dwarfStep{{q: 23, n: 31328, action: "31328-02.htm"}, {q: 24, n: 31389, action: "31389-03.htm"}, {q: 25, n: 31349, action: "31349-02.htm"}} {
		x.level = 66
		x.delta = map[int32]int32{}
		x.resolve()
		if x.stage != 0 || len(x.delta) > 0 {
			t.Fatal("bypassed prequel", x.q)
		}
	}
}
