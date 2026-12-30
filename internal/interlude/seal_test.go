package interlude

import (
	"errors"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestSealWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_SEAL")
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
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func(class, level int32) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, e := db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=$2,xp=$3 WHERE object_id=$1", c.id, class, p.experience.ToLevel[level])
			must(e)
		}
		s = &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	talk := func(file string) {
		t.Helper()
		visitQuestNPC(t, s, talloth)
		click("Script")
		if s.page == "" || s.page != p.stories[file] {
			t.Fatalf("expected %s, got %s", file, s.page)
		}
	}
	kill := func(id int32) {
		t.Helper()
		m := visitQuestNPC(t, s, id)
		s.target = m.id
		must(s.land(m, time.Now(), m.maxHP))
		m.health(time.Now().Add(time.Hour), 0)
	}
	login(10, 16)
	defer func() { s.leave() }()
	talk("30141-00.htm")
	click(sealAccept)
	if s.journal[3] != 0 {
		t.Fatal("race")
	}
	login(31, 15)
	talk("30141-01.html")
	click(sealAccept)
	if s.journal[3] != 0 {
		t.Fatal("level")
	}
	login(31, 16)
	talk("30141-02.htm")
	click(sealAccept)
	click(sealAccept)
	if s.journal[3] != 1 || s.page != p.stories["30141-03.htm"] {
		t.Fatal("accept")
	}
	// Select the guest twice. A duplicate stone does not reroll to the killer.
	_, _, _, peer := quest404Database(t)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=31,xp=$2 WHERE object_id=$1", peer.id, p.experience.ToLevel[16])
	must(err)
	guest := &play{game: g, ctx: ctx, user: peer.owner, stream: &stream{Conn: &packetSink{}}}
	must(guest.list(ctx))
	must(guest.process(ctx, packet{13}.ints(0)))
	must(guest.process(ctx, packet{3}))
	defer guest.leave()
	visitQuestNPC(t, guest, talloth)
	must(guest.process(ctx, packet{0x21}.text("Script")))
	must(guest.process(ctx, packet{0x21}.text(sealAccept)))
	must(s.process(ctx, packet{0x29}.text(guest.actor.name).ints(0)))
	must(guest.process(ctx, packet{0x2a}.ints(1)))
	if s.actor.roster() == nil || guest.actor.roster() != s.actor.roster() {
		t.Fatal("party")
	}
	s.pathDraw = func(n int) int { return n - 1 }
	for _, mob := range []int32{20041, 20046, 20048, 20031} {
		m := visitQuestNPC(t, s, mob)
		s.target = m.id
		guest.actor.here.Store(&presence{point: m.location(), level: 16})
		must(s.land(m, time.Now(), m.maxHP))
		m.health(time.Now().Add(time.Hour), 0)
		must(guest.process(ctx, packet{0x63}))
	}
	if guest.journal[3] != 2 || guest.count(1082) != 1 || s.count(1082) != 0 || s.journal[3] != 1 {
		t.Fatal("party progress", guest.journal[3], guest.count(1082), s.count(1082))
	}
	must(guest.process(ctx, packet{0x64}.ints(3)))
	if guest.journal[3] != 0 || guest.count(1081)+guest.count(1082)+guest.count(1083) != 0 {
		t.Fatal("guest abort")
	}
	must(guest.process(ctx, packet{0x2b}))
	s.pathDraw = nil
	kill(20041)
	kill(20046)
	login(0, 0)
	if s.journal[3] != 1 || s.count(1082) != 1 {
		t.Fatal("partial progress")
	}
	talk("30141-04.html")
	click(sealDetails)
	if s.page != p.stories["30141-05.html"] {
		t.Fatal("details")
	}
	must(s.process(ctx, packet{0x64}.ints(3)))
	if s.count(1082) != 0 || s.journal[3] != 0 {
		t.Fatal("abort")
	}
	talk("30141-02.htm")
	click(sealAccept)
	kill(20048)
	kill(20052)
	kill(20057)
	kill(20046)
	kill(20031)
	login(0, 0)
	if s.journal[3] != 2 || s.count(1081) != 1 || s.count(1082) != 1 || s.count(1083) != 1 {
		t.Fatal("ready", s.journal[3], s.count(1081), s.count(1082), s.count(1083))
	}
	total := func(id int32) int32 {
		var n int32
		for _, v := range s.bag() {
			if v.ItemID == id {
				n += v.Quantity
			}
		}
		return n
	}
	before := total(956)
	// Fail the last write after the three removals. The quest and items must roll back.
	reward := g.defs[956]
	delete(g.defs, 956)
	visitQuestNPC(t, s, talloth)
	click("Script")
	g.defs[956] = reward
	login(0, 0)
	if s.journal[3] != 2 || total(1081) != 1 || total(1082) != 1 || total(1083) != 1 || total(956) != before {
		t.Fatal("partial payout")
	}
	talk("30141-06.html")
	s.journal[3] = 2
	if err := s.advanceStory(3, sealTalk(2, 16, 2, "Script")); !errors.Is(err, errRefused) {
		t.Fatal("stale claim", err)
	}
	login(0, 0)
	talk("alreadycompleted")
	click(sealAccept)
	if s.journal[3] != -1 || total(956) != before+1 || total(1081)+total(1082)+total(1083) != 0 {
		t.Fatal("payout")
	}
}

func TestSealRecipients(t *testing.T) {
	a, b := peerPair(t)
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	b.actor.seal.Store(&sealRun{})
	a.target = 123
	a.visible = map[int32]*npc{123: {point: point{x: 5000}}}
	for _, tc := range []struct {
		z  int32
		ok bool
	}{{1499, true}, {1500, false}} {
		b.actor.here.Store(&presence{point: point{x: 5000, z: tc.z}})
		if (a.sealRecipient().a == b.actor) != tc.ok {
			t.Fatal("party radius", tc.z)
		}
	}
	b.actor.here.Store(&presence{point: point{x: 5000}})
	b.actor.seal.Load().ready.Store(true)
	if a.sealRecipient().a != nil {
		t.Fatal("ready member selected")
	}
}

func TestSealConcurrentDrops(t *testing.T) {
	ctx, open, db, c := quest404Database(t)
	if _, err := db.ExecContext(ctx, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,3,1)", c.id); err != nil {
		t.Fatal(err)
	}
	member := &participant{id: c.id, owner: c.owner}
	member.seal.Store(&sealRun{})
	member.here.Store(&presence{})
	party := &partyRoster{members: []*participant{member}}
	var killers []*play
	for range 2 {
		conn := open()
		g := &Game{db: conn, q: storage.New(conn), gamePack: gamePack{defs: itemDefs{1081: {}, 1082: {}, 1083: {}}}}
		killer := &play{ctx: ctx, life: life{actor: &participant{}}, selected: &character{}, game: g}
		killers = append(killers, killer)
		party.members = append(party.members, killer.actor)
	}
	for _, a := range party.members {
		a.party.Store(party)
	}
	for _, items := range [][2]int32{{1081, 1081}, {1082, 1083}} {
		start := make(chan struct{})
		result := make(chan error, 2)
		for i, s := range killers {
			go func() { <-start; result <- s.sealKill(items[i]) }()
		}
		close(start)
		for range killers {
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		}
	}
	var count, quantity, stage int
	err := db.QueryRowContext(ctx, `SELECT count(DISTINCT item_id),sum(quantity),max(stage)
 FROM interlude_items i JOIN interlude_quests q USING(character_id)
 WHERE character_id=$1 AND quest_id=3 AND item_id BETWEEN 1081 AND 1083`, c.id).Scan(&count, &quantity, &stage)
	if err != nil || count != 3 || quantity != 3 || stage != 2 || !member.seal.Load().ready.Load() {
		t.Fatal(err, count, quantity, stage)
	}
}

func TestSealTalk(t *testing.T) {
	for _, tc := range []struct {
		stage, level, race int32
		cmd, page          string
		next               int32
	}{
		{0, 16, 0, sealAccept, "30141-00.htm", 0},
		{0, 15, 2, sealAccept, "30141-01.html", 0},
		{0, 16, 2, sealAccept, "30141-03.htm", 1},
		{1, 16, 2, sealAccept, "noquest", 0},
		{1, 16, 2, sealDetails, "30141-05.html", 0},
		{2, 16, 2, sealDetails, "noquest", 0},
		{2, 16, 2, "Script", "30141-06.html", -1},
		{-1, 16, 2, sealAccept, "alreadycompleted", 0},
	} {
		step := sealTalk(tc.stage, tc.level, tc.race, tc.cmd)
		if step.page != tc.page || step.next != tc.next {
			t.Fatal(tc, step)
		}
	}
}
