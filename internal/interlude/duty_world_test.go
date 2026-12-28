package interlude

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	q "l2solo/internal/interlude/quest212"
	"l2solo/internal/storage"
)

func TestDutyWorldPostgres(t *testing.T) {
	root, dir, dsn := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_QUEST212_PAGES"), os.Getenv("TEST_CT0_REWARD_DB")
	if root == "" || dsn == "" || dir == "" {
		t.Skip("requires private CT0 pack, original pages and disposable PostgreSQL")
	}
	t.Setenv("CT0_QUEST212_DIR", dir)
	t.Setenv("CT0_QUEST212_PAUSED", "")
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	t.Setenv("TEST_QUEST404_DB", dsn)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	if !p.report.DutyQuest {
		t.Fatal("quest missing")
	}
	actors := map[int32]*npc{}
	for _, group := range p.npcs {
		for _, n := range group {
			if n.monster() {
				if _, ok := huntApproach(p.geo, n); !ok {
					continue
				}
			}
			actors[n.data.ID] = n
		}
	}
	ctx, open, db, c := quest404Database(t)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=4 WHERE object_id=$1", c.id, p.experience.ToLevel[35])
	must(err)
	roll := 0
	session := func() *play {
		conn := open()
		queries := storage.New(conn)
		rows, e := queries.InterludeCharacters(ctx, c.owner)
		must(e)
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: queries, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0]}
		must(s.loadBags(ctx))
		must(s.process(ctx, packet{3}))
		s.duty.draw = func(int) int { return roll }
		return s
	}
	s := session()
	defer func() { s.leave() }()
	login := func() { s.leave(); s = session() }
	place := func(s *play, n *npc) {
		t.Helper()
		if n == nil {
			t.Fatal("missing actor")
		}
		pos := n.location()
		if n.monster() {
			var ok bool
			pos, ok = huntApproach(p.geo, n)
			if !ok {
				t.Fatal("unreachable", n.data.ID)
			}
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
		s.actor.here.Store(&presence{pos, s.base().level})
		must(s.syncNPCs())
		if s.visible[n.id] != n {
			t.Fatal("not visible", n.data.ID)
		}
		s.target = 0
		must(s.process(ctx, packet{4}.ints(n.id, pos.x, pos.y, pos.z).bytes(0)))
		if s.target != n.id {
			t.Fatal("target", n.id)
		}
	}
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	visit := func(id int32, pages ...string) {
		t.Helper()
		n := actors[id]
		place(s, n)
		must(s.process(ctx, packet{4}.ints(n.id, n.x, n.y, n.z).bytes(0)))
		click("Script")
		for i, name := range pages {
			full := fmt.Sprintf("%d-%s.htm", id, name)
			if i > 0 {
				click(dutyScript + strings.Replace(full, "30109-04a.htm", "30109-04.htm", 1))
			}
			if s.page == "" || s.page != p.duty.pages[full] {
				t.Fatalf("expected %s at stage %d, got %s", full, s.journal[212], s.duty.page)
			}
		}
	}
	stage := func(v int32) {
		t.Helper()
		if s.journal[212] != v {
			t.Fatalf("want %d got %+v", v, s.duty.state)
		}
	}
	kill := func(id int32) {
		t.Helper()
		n := actors[id]
		place(s, n)
		now := time.Now()
		if n.health(now, 0) == 0 && n.respawn > 0 {
			n.health(now.Add(n.respawn+time.Second), 0)
		}
		if n.health(now, 0) <= 0 {
			t.Fatal("not alive", id)
		}
		must(s.land(n, now, n.maxHP))
		before := s.duty.state
		must(s.dutyTick(now.Add(2499 * time.Millisecond)))
		if s.duty.state != before {
			t.Fatal("early kill")
		}
		must(s.dutyTick(now.Add(2500 * time.Millisecond)))
		must(s.syncNPCs())
		for _, other := range s.visible {
			if other.data.ID == 27119 && other.health(now, 0) > 0 || other.data.ID == 30656 {
				actors[other.data.ID] = other
			}
		}
	}
	// The new areas include a two-slot ring. Exercise both fingers
	// independently on a second disposable character.
	checkDutyRings(t, p)
	visit(30109, "03")
	s.selected.PosX += 251
	click(dutyScript + "30109-04.htm")
	stage(0)
	visit(30109, "03", "04a")
	stage(1)
	if s.count(7562) != 45 {
		t.Fatal("diamonds")
	}
	visit(30653, "01")
	stage(2)
	equip := func() {
		t.Helper()
		v := s.findItem(3027)
		if v == nil {
			t.Fatal("sword")
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
		if s.dutyHand() != 3027 {
			t.Fatal("cannot equip sword")
		}
	}
	equip()
	must(s.process(ctx, packet{0x64}.ints(212)))
	login()
	stage(0)
	if s.dutyHand() == 3027 || s.count(3027) != 0 {
		t.Fatal("abort retained sword")
	}
	visit(30109, "03", "04")
	stage(1)
	if s.count(7562) != 45 {
		t.Fatal("repeated diamonds")
	}
	visit(30653, "01")
	roll = 1
	kill(20190)
	if actors[27119] != nil {
		t.Fatal("wrong roll")
	}
	roll = 0
	kill(20191)
	kill(27119)
	stage(2)
	equip()
	login()
	if s.dutyHand() != 3027 {
		t.Fatal("lost equipped sword")
	}
	kill(20190)
	kill(27119)
	stage(3)
	visit(30653, "03")
	stage(4)
	if s.dutyHand() == 3027 || s.count(2635) != 0 {
		t.Fatal("sword or tear retained")
	}
	visit(30654, "01")
	stage(5)
	for i := 0; i < 9; i++ {
		kill(int32(20200 + i%2))
	}
	login()
	stage(5)
	if s.count(2638) != 9 {
		t.Fatal("report fragments")
	}
	kill(20201)
	stage(6)
	visit(30654, "03")
	stage(7)
	roll = 33
	kill(20144)
	stage(7)
	roll = 32
	kill(20144)
	stage(8)
	if len(s.game.spirits.snapshot(time.Now())) != 1 {
		t.Fatal("missing Talianus")
	}
	visit(30656, "01")
	must(s.syncNPCs())
	if s.visible[actors[30656].id] != nil || s.target != 0 {
		t.Fatal("removed spirit still targeted")
	}
	stage(9)
	if len(s.game.spirits.snapshot(time.Now())) != 0 {
		t.Fatal("spirit not removed")
	}
	visit(30654, "05")
	stage(10)
	visit(30655, "02")
	stage(11)
	for i := 0; i < 19; i++ {
		kill(int32(20577 + i%6))
	}
	login()
	visit(30655, "03")
	stage(11)
	kill(20582)
	visit(30655, "04")
	stage(13)
	visit(30116, "01")
	click(dutyScript + "30116-05.htm")
	stage(13)
	visit(30116, "01", "02", "03", "04", "05")
	stage(14)
	roll = 0
	kill(20270)
	if s.count(2643) != 0 {
		t.Fatal("failed roll")
	}
	roll = 1
	kill(20270)
	login()
	kill(20270)
	kill(20270)
	stage(15)
	visit(30116, "07")
	stage(16)
	visit(30311, "01")
	stage(17)
	visit(30116, "08")
	login()
	stage(18)
	if s.count(2634) != 1 || s.count(2633) != 0 {
		t.Fatal("proof before exchange")
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	// Force an overflow on the last write and check that all earlier writes roll back.
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=2147483647 WHERE object_id=$1", c.id)
	must(err)
	place(s, actors[30109])
	must(s.talk(actors[30109], 0))
	if err = s.process(ctx, packet{0x21}.text("Script")); err == nil {
		t.Fatal("expected reward overflow")
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", c.id, sp)
	must(err)
	login()
	stage(18)
	if s.count(2634) != 1 || s.count(2633) != 0 || s.selected.Xp != xp {
		t.Fatal("partial payout")
	}
	other := session()
	defer other.leave()
	for _, v := range []*play{s, other} {
		place(v, actors[30109])
		must(v.talk(actors[30109], 0))
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, v := range []*play{s, other} {
		go func() { <-start; done <- v.process(ctx, packet{0x21}.text("Script")) }()
	}
	close(start)
	must(<-done)
	must(<-done)
	if (s.page == p.duty.pages["30109-05.htm"]) == (other.page == p.duty.pages["30109-05.htm"]) {
		t.Fatal("expected one winner")
	}
	login()
	stage(-1)
	visit(30109)
	if s.page != p.stories["alreadycompleted"] || s.count(q.MarkOfDuty) != 1 || s.count(2634) != 0 || s.selected.Xp != xp+79832 || s.selected.Sp != sp+3750 {
		t.Fatal("final reward")
	}
	t.Logf("quest 212 complete, mark=%d XP=%d SP=%d", s.count(2633), s.selected.Xp-xp, s.selected.Sp-sp)
}

func checkDutyRings(t *testing.T, p gamePack) {
	t.Helper()
	ctx, _, db, c := quest404Database(t)
	if p.defs[880].mask != 48 || p.defs[880].slot != 4 {
		t.Fatal("ring definition")
	}
	_, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,880,1),($1,880,1)", c.id)
	if err != nil {
		t.Fatal(err)
	}
	queries := storage.New(db)
	rows, err := queries.InterludeCharacters(ctx, c.owner)
	if err != nil {
		t.Fatal(err)
	}
	s := &play{ctx: ctx, user: c.owner, game: &Game{db: db, q: queries, gamePack: p}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0]}
	if err = s.loadBags(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		v := s.findItem(880)
		if v == nil {
			t.Fatal("missing ring")
		}
		if err = s.changeGear(ctx, packet{0x14}.ints(v.ObjectID, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.loadBags(ctx); err != nil {
		t.Fatal(err)
	}
	var slots int
	for _, v := range s.bag() {
		if v.ItemID == 880 && v.EquippedSlot >= 0 {
			slots |= 1 << v.EquippedSlot
		}
	}
	if slots != 48 {
		t.Fatal("ring slots", slots)
	}
}
