package interlude

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFarmAdult(t *testing.T) {
	for species, base := range []int32{21460, 21479, 21498} {
		for variant := range int32(8) {
			id, food := base+variant, 6643+variant/4
			zero := func(int) int { return 0 }
			if farmAdult(id, food, false, 0, zero) != 0 || farmAdult(id, 13287-food, true, 0, zero) != 0 || farmAdult(id, food, true, 0, func(int) int { return 25 }) != 0 {
				t.Fatal("blocked", id)
			}
			tame := [...]int32{16017, 16013, 16015}[species]
			if farmAdult(id, food, true, 0, zero) != tame || farmAdult(id, food, true, 115, zero) != tame+1 {
				t.Fatal("taming", id)
			}
			for i, want := range []int32{21824 + int32(species)*2 + variant%2, base + 8 + variant%2} {
				roll := func(limit int) int {
					switch limit {
					case 100:
						return 24
					case 2:
						return 1
					case 5:
						return i
					}
					panic(limit)
				}
				if got := farmAdult(id, food, true, 10, roll); got != want {
					t.Fatal(id, got, want)
				}
			}
		}
	}
}

func checkPasture(t *testing.T, p gamePack) {
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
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
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, xp)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside || s.career == nil {
			t.Fatal("login")
		}
	}
	login(62)
	defer func() { s.leave() }()
	const pasture = "Script Q00019_GoToThePastureland "
	const love = "Script Q00020_BringUpWithLove "
	send := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	page := func(q int32, file string) {
		t.Helper()
		if s.page == "" || s.page != p.dwarves.pages[q][file] {
			t.Fatalf("expected %d %s got %.100s", q, file, s.page)
		}
	}
	exec("UPDATE interlude_items SET quantity=100000 WHERE character_id=$1 AND item_id=57", c.id)
	login(0)
	money, sp := s.count(57), s.selected.Sp
	check := func(q19, q20, meat, jewel int32) {
		t.Helper()
		if s.journal[19] != q19 || s.journal[20] != q20 || s.count(7547) != meat || s.count(7185) != jewel || s.count(57) != money || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatalf("stages %d/%d meat %d jewel %d adena %d/%d xp %d/%d sp %d/%d", s.journal[19], s.journal[20], s.count(7547), s.count(7185), s.count(57), money, s.selected.Xp, xp, s.selected.Sp, sp)
		}
	}
	fail := func(b packet, item int32) {
		t.Helper()
		exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT pasture_failure CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, item))
		err := s.process(ctx, b)
		exec("ALTER TABLE interlude_items DROP CONSTRAINT pasture_failure")
		if err == nil || !strings.Contains(err.Error(), "pasture_failure") {
			t.Fatal("expected DB rejection", err)
		}
	}
	abort := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x64}.ints(id))); login(0) }
	supplyTalk(t, s, 19, 31302)
	page(19, "31302-03.htm")
	send(pasture + "31302-01.htm")
	check(0, 0, 0, 0)
	login(63)
	supplyTalk(t, s, 15, 31302, "31302-01.htm")
	start19 := func() {
		t.Helper()
		supplyTalk(t, s, 19, 31302, "31302-01.htm")
		send(pasture + "31302-01.htm")
		login(0)
		check(1, 0, 1, 0)
		supplyTalk(t, s, 19, 31302)
		page(19, "31302-02.htm")
		if s.journal[15] != 1 {
			t.Fatal("shared Vladimir")
		}
	}
	start19()
	abort(19)
	check(0, 0, 0, 0)
	start19()
	supplyTalk(t, s, 19, 31537)
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=7547", c.id)
	send(pasture + "019_finish")
	page(19, "31537-02.htm")
	login(0)
	check(1, 0, 0, 0)
	abort(19)
	start19()
	login(64)
	supplyTalk(t, s, 20, 31537)
	page(20, "31537-02.htm")
	send(love + "31537-09.htm")
	check(1, 0, 1, 0)
	login(65)
	supplyTalk(t, s, 631, 31537, "31537-03.htm")
	start20 := func(branch string) {
		t.Helper()
		supplyTalk(t, s, 20, 31537)
		send(love + "31537-09.htm")
		check(1, 0, 1, 0)
		supplyTalk(t, s, 20, 31537, "31537-03.htm", "31537-04.htm", branch, "31537-07.htm", "31537-08.htm", "31537-09.htm")
		send(love + "31537-09.htm")
		login(0)
		supplyTalk(t, s, 20, 31537)
		page(20, "31537-10.htm")
		send(love + "31537-12.htm")
		check(1, 1, 1, 0)
	}
	now := time.Now()
	s.spawnFarm(21824, position(s.selected), now)
	must(s.tickFarm(now.Add(9 * time.Second)))
	if len(s.career.farmMorph) != 1 {
		t.Fatal("early polymorph")
	}
	must(s.tickFarm(now.Add(10 * time.Second)))
	if len(s.career.farmMorph) != 0 {
		t.Fatal("late polymorph")
	}
	var adult *npc
	for n := range s.career.objects {
		if n.data.ID == 21468 {
			adult = n
		}
	}
	if adult == nil || !s.careerOwns(adult, 631, now) {
		t.Fatal("missing hostile adult")
	}
	start20("31537-05.htm")
	abort(20)
	start20("31537-06.htm")
	supplyVisit(t, s, 31366)
	send(fmt.Sprintf("npc_%d_Buy 3136600", s.target))
	must(s.process(ctx, packet{0x1f}.ints(3136600, 1, 6643, 15)))
	if s.count(6643) != 15 || s.count(57) >= money {
		t.Fatal("spice purchase")
	}
	money = s.count(57)
	raise := func(failure bool, draw int) {
		t.Helper()
		beast := findFarmBeast(t, s)
		s.pathDraw = func(int) int { return 0 }
		defer func() { s.pathDraw = nil }()
		for _, id := range []int32{21452, 21460, 16018} {
			a := position(s.selected)
			must(s.process(ctx, packet{4}.ints(beast.id, a.x, a.y, a.z).bytes(0)))
			if s.target != beast.id {
				t.Fatal("target", id)
			}
			before := s.count(6643)
			b := packet{0x14}.ints(s.findItem(6643).ObjectID, 0)
			if id == 16018 {
				if failure {
					fail(b, 7185)
					if !liveFarmBeast(beast) || s.count(6643) != before {
						t.Fatal("failed taming")
					}
					check(1, 1, 1, 0)
				}
				rolls := []int{24, 0, draw}
				s.pathDraw = func(int) int { r := rolls[0]; rolls = rolls[1:]; return r }
			}
			must(s.process(ctx, b))
			if s.count(6643) != before-1 || s.career.objects[beast] != 0 {
				t.Fatal("spend", id)
			}
			count := 0
			for n := range s.career.objects {
				if n.data.ID == id {
					beast = n
					count++
				}
			}
			if count != 1 {
				t.Fatal("growth", id, count)
			}
			must(s.process(ctx, b))
			if s.count(6643) != before-1 {
				t.Fatal("replayed feeding")
			}
		}
	}
	raise(false, 5)
	check(1, 1, 1, 0)
	oldBeast := s.career.trained.n
	raise(true, 4)
	if liveFarmBeast(oldBeast) || s.careerOwns(oldBeast, 631, time.Now()) {
		t.Fatal("old beast still active")
	}
	checkTrained(t, s)
	check(1, 2, 1, 1)
	abort(20)
	check(1, 0, 1, 0)
	start20("31537-05.htm")
	raise(false, 0)
	raise(false, 0)
	previous := s.career.trained.n
	login(0)
	if liveFarmBeast(previous) || s.career.trained != nil {
		t.Fatal("beast survived logout")
	}
	check(1, 2, 1, 1)
	for _, claim := range []struct {
		q             int32
		prefix, event string
	}{{19, pasture, "019_finish"}, {20, love, "31537-12.htm"}} {
		supplyTalk(t, s, claim.q, 31537)
		cmd := claim.prefix + claim.event
		owner := s.user
		s.user = "wrong_owner"
		send(cmd)
		s.user = owner
		supplyTalk(t, s, claim.q, 31537)
		fail(packet{0x21}.text(cmd), 57)
		login(0)
		if claim.q == 19 {
			check(1, 2, 1, 1)
			money += 30000
		} else {
			check(-1, 2, 0, 1)
			money += 68500
		}
		supplyTalk(t, s, claim.q, 31537, claim.event)
		send(cmd)
		login(0)
		if claim.q == 19 {
			check(-1, 2, 0, 1)
		} else {
			check(-1, -1, 0, 0)
		}
		s.journal[claim.q] = claim.q - 18
		if err := s.runDwarf(&dwarfStep{q: claim.q, n: 31537, action: claim.event}); !errors.Is(err, errRefused) {
			t.Fatal("stale claim", err)
		}
		login(0)
	}
	check(-1, -1, 0, 0)
	if s.journal[631] != 1 || s.journal[15] != 1 {
		t.Fatal("other quests changed")
	}
}
