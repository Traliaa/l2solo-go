package interlude

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBaitQuestsPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_BAIT")
	if root == "" || os.Getenv("CT0_FISHING_ROOT") == "" {
		t.Skip("requires private fishing pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for i := range baitRoutes {
		r := &baitRoutes[i]
		t.Run(fmt.Sprint(r.delivery), func(t *testing.T) { checkBaitRoute(t, p, r) })
	}
}
func checkBaitRoute(t *testing.T, p gamePack, r *baitRoute) {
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
	login(r.level - 1)
	defer func() { s.leave() }()
	q, b := r.delivery, r.prerequisite
	prefixes := map[int32]string{426: shotScript}
	for _, d := range dwarfQuests {
		prefixes[d.id] = "Script " + d.name + " "
	}
	send := func(cmd string) error { return s.process(ctx, packet{0x21}.text(cmd)) }
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing %s on %.220s", cmd, s.page)
		}
		must(send(cmd))
	}
	talk := func(id, n, step int32) {
		t.Helper()
		visitServiceNPC(t, s, n)
		click("Script")
		if n == r.fisherman {
			for _, other := range []int32{426, q, b} {
				if !hasBypass(s.page, prefixes[other]+"talk") {
					t.Fatalf("missing %d on %s", other, s.page)
				}
			}
			click(prefixes[id] + "talk")
		}
		if step != 0 && s.page != p.dwarves.pages[id][r.page(n, step)] {
			t.Fatalf("quest %d expected %s got %.160s", id, r.page(n, step), s.page)
		}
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
	start := prefixes[q] + r.page(r.fisherman, 4)
	take := prefixes[q] + r.page(r.fisherman, 7)
	finish := prefixes[q] + r.page(r.customer, 2)
	talk(b, r.fisherman, 2)
	talk(q, r.fisherman, 2)
	login(r.level)
	talk(q, r.fisherman, 3)
	must(send(start))
	check(q, 0)
	talk(426, r.fisherman, 0)
	click(shotScript + "03.htm")
	check(426, 1)
	collect := func() { t.Helper(); talk(b, r.fisherman, 1); click(prefixes[b] + r.page(r.fisherman, 3)) }
	collect()
	var mob *npc
	for _, m := range p.mobiles {
		if m.data.ID == r.monster {
			mob = m
			break
		}
	}
	if mob == nil {
		t.Fatal("missing hunt")
	}
	s.pathDraw = func(int) int { return 33 }
	must(s.dwarfKill(mob, false))
	check(b, 1, r.material, 0)
	s.pathDraw = func(int) int { return 32 }
	must(s.dwarfKill(mob, false))
	check(b, 1, r.material, 1)
	abort(b)
	check(b, 0, r.material, 0)
	collect()
	// A nearby party member may collect from another player's kill.
	ctx2, _, _, other := quest404Database(t)
	peer := &play{game: g, user: other.owner, ctx: ctx2, stream: &stream{Conn: &packetSink{}}}
	must(peer.list(ctx2))
	must(peer.process(ctx2, packet{13}.ints(0)))
	must(peer.process(ctx2, packet{3}))
	group := &partyRoster{members: []*participant{peer.actor, s.actor}}
	peer.actor.party.Store(group)
	s.actor.party.Store(group)
	peer.pathDraw = func(int) int { return 0 }
	here := position(s.selected)
	peer.selected.PosX, peer.selected.PosY, peer.selected.PosZ = here.x+1501, here.y, here.z
	must(peer.dwarfKill(mob, false))
	must(s.syncPartyLoot())
	check(b, 1, r.material, 0)
	peer.selected.PosX = here.x
	must(peer.dwarfKill(mob, false))
	must(s.syncPartyLoot())
	check(b, 1, r.material, 1)
	peer.actor.party.Store(nil)
	s.actor.party.Store(nil)
	peer.leave()
	login(0)
	check(b, 1, r.material, 1)
	s.pathDraw = func(int) int { return 0 }
	pos := mob.location()
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
	s.actor.here.Store(&presence{pos, s.base().level})
	must(s.syncNPCs())
	must(s.land(mob, time.Now(), mob.maxHP))
	check(b, 1, r.material, 2)
	for range 97 {
		must(s.dwarfKill(mob, false))
	}
	check(b, 1, r.material, 99)
	talk(b, r.fisherman, 5)
	must(s.dwarfKill(mob, false))
	must(s.dwarfKill(mob, false))
	check(b, 2, r.material, 100)
	login(0)
	talk(b, r.fisherman, 4)
	claim := prefixes[b] + r.page(r.fisherman, 7)
	rejectAward := func(cmd string, item int32) {
		t.Helper()
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT bait_failure CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, item))
		failure := send(cmd)
		exec("ALTER TABLE interlude_items DROP CONSTRAINT bait_failure")
		if failure == nil {
			t.Fatal("missing database error")
		}
		login(0)
	}
	rejectAward(claim, r.lure)
	check(b, 2, r.material, 100, r.lure, 0)
	talk(b, r.fisherman, 4)
	click(claim)
	must(send(claim))
	login(0)
	check(b, -1, r.material, 0, r.lure, 4)
	talk(q, r.fisherman, 1)
	click(start)
	talk(q, r.fisherman, 6)
	must(send(take))
	check(q, 1, r.parcel, 0)
	// Supply a rod and use the pack's actual fishing definitions.
	rod := map[int32]int32{27: 6529, 28: 6529, 29: 6530, 30: 6532}[q]
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, rod)
	login(0)
	for _, id := range []int32{rod, r.lure} {
		v := s.findItem(id)
		if v == nil {
			t.Fatal(id)
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
	}
	rank := map[int32]int32{27: 9, 28: 12, 29: 16, 30: 20}[q]
	var cast, pump skillDefinition
	for _, v := range s.anglingData().skills {
		if v.ID == 1312 {
			cast = v.Def
		}
		if v.Level == rank && v.ID == 1315 {
			s.learned = append(s.learned, v.Def)
		}
		if v.Level == rank && v.ID == 1313 {
			pump = v.Def
		}
	}
	now := time.Now().Add(time.Minute)
	fish := func() {
		t.Helper()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ, s.selected.Heading = 2868, 95180, -3632, 32768
		zero := func(int) int { return 0 }
		must(s.useFishing(cast, now, zero))
		a := s.fishingSession
		if a == nil || a.kind.Item != r.chest {
			t.Fatalf("cast %+v", a)
		}
		now = a.next
		must(s.fishTick(now, zero))
		if !a.fighting {
			t.Fatal("no bite")
		}
		for i := 0; i < 30 && s.fishingSession != nil; i++ {
			now = a.next
			must(s.fishTick(now, zero))
			pull := true
			must(s.useFishing(pump, now, func(n int) int {
				if pull {
					pull = false
					return 0
				}
				return n - 1
			}))
		}
		if s.fishingSession != nil {
			t.Fatalf("pump did not finish: hp=%d mp=%d skill=%d", a.hp, s.mp, pump.ID)
		}
		now = now.Add(time.Minute)
	}

	fish()
	fish()
	fish()
	login(0)
	check(q, 1, r.chest, 3)
	talk(q, r.fisherman, 5)
	click(take)
	must(send(take))
	check(q, 2, r.chest, 2, r.parcel, 1)
	abort(q)
	check(q, 0, r.parcel, 0, r.chest, 2)
	talk(q, r.fisherman, 1)
	click(start)
	talk(q, r.fisherman, 5)
	click(take)
	login(0)
	check(q, 2, r.parcel, 1, r.chest, 1)
	talk(q, r.fisherman, 9)
	talk(q, r.customer, 1)
	rejectAward(finish, r.reward)
	check(q, 2, r.parcel, 1, r.reward, 0)
	talk(q, r.customer, 1)
	click(finish)
	must(send(finish))
	login(0)
	check(q, -1, r.reward, 1, r.chest, 1, r.parcel, 0)
	s.journal[q] = 2
	if err := s.runDwarf(&dwarfStep{q: q, n: r.customer, action: r.page(r.customer, 2)}); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	login(0)
	check(426, 1)
	check(q, -1)
	var rewards int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, r.reward).Scan(&rewards))
	if rewards != 1 {
		t.Fatal("duplicate rewards", rewards)
	}
}

func TestBaitConcurrentDrops(t *testing.T) {
	for i := range baitRoutes {
		r := &baitRoutes[i]
		t.Run(fmt.Sprint(r.prerequisite), func(t *testing.T) { checkBaitConcurrentDrops(t, r) })
	}
}

func checkBaitConcurrentDrops(t *testing.T, r *baitRoute) {
	ctx, open, db, c := quest404Database(t)
	if _, err := db.ExecContext(ctx, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,$2,1)", c.id, r.prerequisite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,99)", c.id, r.material); err != nil {
		t.Fatal(err)
	}
	member := &participant{id: c.id, owner: c.owner}
	member.here.Store(&presence{})
	member.rememberCollection(r.prerequisite, 1)
	group := &partyRoster{members: []*participant{member}}
	start := make(chan struct{})
	result := make(chan error, 2)
	for range 2 {
		conn := open()
		killer := &play{ctx: ctx, game: &Game{db: conn, q: storage.New(conn)}, life: life{actor: &participant{}}, selected: &character{}}
		killer.pathDraw = func(int) int { return 0 }
		group.members = append(group.members, killer.actor)
		go func() { <-start; result <- killer.baitKill(r) }()
	}
	for _, a := range group.members {
		a.party.Store(group)
	}
	close(start)
	for range 2 {
		if err := <-result; err != nil {
			t.Error(err)
		}
	}
	var quantity, stage int
	err := db.QueryRowContext(ctx, "SELECT sum(quantity),max(stage) FROM interlude_items JOIN interlude_quests USING(character_id) WHERE character_id=$1 AND quest_id=$2 AND item_id=$3", c.id, r.prerequisite, r.material).Scan(&quantity, &stage)
	if err != nil || quantity != 100 || stage != 2 {
		t.Fatal(err, quantity, stage)
	}
}
