package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestOrcFighterWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_ORCS")
	if root == "" {
		t.Skip("requires private orc pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.OrcPaths {
		t.Fatal(err, p.report)
	}
	for _, route := range []struct {
		q   int32
		alt bool
	}{{414, false}, {414, true}, {415, false}, {415, true}} {
		t.Run(fmt.Sprint(route.q, route.alt), func(t *testing.T) {
			// Routes share the imported world. Advance the respawn clock between runs.
			for _, n := range p.mobiles {
				if n.hp == 0 {
					n.health(time.Now().Add(time.Hour), 0)
				}
			}
			q := route.q
			parent, skill := int32(44), int32(3)
			ctx, open, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, e := db.ExecContext(ctx, query, args...); must(e) }
			exec("UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[19], parent)
			exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,$2,1)", c.id, skill)
			var s *play
			reconnect := func() {
				t.Helper()
				if s != nil {
					s.leave()
				}
				db = open()
				s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if !s.inside || s.count(57) != 123 || len(s.learned) != 1 || s.learned[0].ID != skill {
					t.Fatal("login")
				}
				t.Cleanup(s.leave)
			}
			reconnect()
			visit := func(id int32) *npc { t.Helper(); return visitQuestNPC(t, s, id) }
			click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
			talk := func(id int32) { t.Helper(); visit(id); click("Script") }
			check := func(stage int32) {
				t.Helper()
				if s.journal[q] != stage {
					t.Fatal(q, s.pathState(q), s.page)
				}
			}
			kill := func(id int32) {
				t.Helper()
				n := visit(id)
				must(s.land(n, time.Now(), n.maxHP))
				before := s.pathState(q)
				must(s.land(n, time.Now(), n.maxHP))
				if s.pathState(q) != before {
					t.Fatal("corpse replay", id)
				}
			}

			class, proof, gain, choice, low := int32(45), int32(1592), int32(2360), 2, 11
			if q == 415 {
				class, proof, gain, choice, low = 47, 1615, 1500, 4, 15
				if route.alt {
					gain = 4230
				}
			}
			promote := func(id int32, want int) {
				t.Helper()
				visit(id)
				click(orcScript)
				click(fmt.Sprintf("%s %d-%02d.htm", orcScript, id, choice))
				click(fmt.Sprintf("%s %d", orcScript, class))
				if s.page != p.orcMasters[id][fmt.Sprintf("%d-%02d.htm", id, want)] {
					t.Fatal("transfer", id, want, s.page)
				}
			}
			promote(30500, low+1)
			start := func() {
				if q == 414 {
					talk(30570)
					click(raiderScript + "30570-05.htm")
				} else {
					talk(30587)
					click(monkScript + "30587-06.htm")
					check(0)
					click(monkScript + "30587-05.htm")
					click(monkScript + "30587-06.htm")
				}
				check(1)
			}
			start()
			must(s.process(ctx, packet{0x64}.ints(q)))
			reconnect()
			if s.pathState(q) != (fighterState{}) {
				t.Fatal("cancel")
			}
			start()
			if q == 415 {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,2369,1,7)", c.id)
				reconnect()
				kill(20014)
				reconnect()
				if s.pathState(q) != (fighterState{}) {
					t.Fatal("sword must cancel the path even outside the current hunt")
				}
				exec("UPDATE interlude_items SET item_id=2368 WHERE character_id=$1 AND item_id=2369", c.id)
				reconnect()
				start()
			}
			draw := func(v int) {
				s.pathDraw = func(n int) int {
					if v >= n {
						t.Fatal("roll", n, v)
					}
					return v
				}
			}
			finish := pathEvent{30501, "Script", 0}
			if q == 414 {
				now := time.Now()
				s.game.spawnKuruka(position(s.selected), now)
				expired := s.game.spirits.snapshot(now)[0]
				must(s.land(expired, now.Add(5*time.Minute), expired.maxHP))
				if s.count(1580) != 0 || len(s.game.spirits.snapshot(now)) != 0 {
					t.Fatal("expired Kuruka")
				}
				draw(0)
				for j := range 10 {
					kill(20320)
					if s.count(1578) != 1 {
						t.Fatal("blood", j, s.pathState(q))
					}
					kill(20320)
					live := s.game.spirits.snapshot(time.Now())
					if len(live) != 1 || live[0].data.ID != 27045 || s.visible[live[0].id] != live[0] || s.count(1578) != 0 {
						t.Fatal("spawn", j, live)
					}
					must(s.land(live[0], time.Now(), live[0].maxHP))
					if len(s.game.spirits.snapshot(time.Now())) != 0 || s.count(1580) != int32(j+1) {
						t.Fatal("tooth", j, s.pathState(q))
					}
					if j == 4 {
						reconnect()
						draw(0)
					}
				}
				check(2)
				talk(30570)
				if route.alt {
					click(raiderScript + "30570-07b.htm")
					check(5)
					talk(31978)
					click(raiderScript + "31978-02.htm")
					click(raiderScript + "31978-03.htm")
					check(6)
					draw(6)
					kill(27320)
					check(6)
					draw(5)
					kill(27320)
					check(7)
					finish.npc = 31978
				} else {
					click(raiderScript + "30570-07a.htm")
					check(3)
					draw(2)
					kill(27054)
					draw(1)
					kill(27054)
					check(3)
					talk(30501)
					if s.page != p.orcPages[q]["30501-02.htm"] {
						t.Fatal("kasman", s.page)
					}
					kill(27054)
					check(4)
				}
			} else {
				for j, id := range []int32{20479, 20478, 20415} {
					talk(30590)
					check(int32(j*2 + 2))
					for range 5 {
						kill(id)
					}
					check(int32(j*2 + 3))
					if s.count(1597+int32(j)) != 1 || s.count(1600+int32(j)) != 0 {
						t.Fatal("pouch", j)
					}
					reconnect()
				}
				exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=2368", c.id)
				reconnect()
				talk(30590)
				check(8)
				talk(30587)
				if route.alt {
					click(monkScript + "30587-09b.htm")
					check(14)
					talk(32056)
					click(monkScript + "32056-02.htm")
					click(monkScript + "32056-03.htm")
					check(15)
					draw(1)
					kill(20478)
					draw(0)
					for j := range 6 {
						kill(20476 + int32(j%2)*2)
					}
					check(16)
					talk(32056)
					check(17)
					kill(21118)
					check(18)
					talk(32056)
					check(19)
					reconnect()
					talk(32056)
					click(monkScript + "32056-08.htm")
					check(20)
					finish = pathEvent{31979, monkScript + "31979-03.htm", 0}
				} else {
					click(monkScript + "30587-09a.htm")
					check(9)
					// Both paths use Kasman and have identically named HTML pages.
					exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,414,3)", c.id)
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1589,1),($1,1590,1)", c.id)
					reconnect()
					talk(30501)
					if s.page != kasmanMenu {
						t.Fatal("missing Kasman menu", s.page)
					}
					click(raiderScript + "select")
					if s.page != p.orcPages[414]["30501-01.htm"] {
						t.Fatal("wrong Kasman route", s.page)
					}
					check(9)
					talk(30501)
					click(monkScript + "select")
					must(s.process(ctx, packet{0x64}.ints(414)))
					reconnect()
					if s.pathState(414) != (fighterState{}) {
						t.Fatal("parallel cleanup")
					}
					check(10)
					talk(30591)
					check(11)
					for range 3 {
						for _, id := range []int32{20017, 20014, 20024, 20359} {
							kill(id)
						}
					}
					check(12)
					talk(30591)
					check(13)
				}
			}
			reconnect()
			xp, sp := s.selected.Xp, s.selected.Sp
			if s.knight != nil {
				before := s.pathState(q)
				raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
					return c.applyFighterPath(ctx, conn, q, before, finish, p.experience.ToLevel[19])
				})
			} else {
				talk(finish.npc)
				if finish.npc == 31979 {
					click(monkScript + "31979-02.htm")
					click(monkScript + "31979-04.htm")
					check(20)
					talk(31979)
					click(monkScript + "31979-02.htm")
					click(finish.cmd)
				}
				check(0)
			}
			reconnect()
			if s.selected.Xp != xp+3200 || s.selected.Sp != sp+gain || s.count(proof) != 1 || len(s.bag()) != 2 {
				t.Fatal("payout", s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
			}
			for _, id := range []int32{30500, 30505, 30508, 32097} {
				promote(id, low)
			}
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
			exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proof)
			reconnect()
			promote(30505, low+2)
			if s.selected.ClassID != 44 || s.count(8869) != 0 {
				t.Fatal("missing proof")
			}
			// Java takes the whole proof stack and awards one set of coupons.
			quantity := 1
			if q == 414 && route.alt {
				quantity = 2
			}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, proof, quantity)
			reconnect()
			promote(32097, low+3)
			click(fmt.Sprintf("%s %d", orcScript, class))
			reconnect()
			if s.selected.ClassID != class || s.count(8869) != 15 || s.count(proof) != 0 {
				t.Fatal("transfer", class)
			}
			promote(30508, 9)
			t.Log("reconnected", q, class, gain)
		})
	}
}

func TestOrcFighterConditions(t *testing.T) {
	for q, e := range map[int32]pathEvent{414: {30570, raiderScript + "30570-05.htm", 0}, 415: {30587, monkScript + "30587-06.htm", 0}} {
		for _, v := range [][2]int32{{44, 18}, {45, 20}, {47, 20}, {49, 20}, {0, 19}} {
			if next, _ := (fighterState{}).advance(q, e, v[0], v[1]); next != (fighterState{}) {
				t.Fatal(q, v, next)
			}
		}
		var done fighterState
		done.items[len(elvenItems[q])-1] = 1
		if next, page := done.advance(q, e, 44, 19); next != done || page != "04" {
			t.Fatal("repeat", q, page)
		}
	}
	for blood := range int32(21) {
		for roll := range 20 {
			s := fighterState{stage: 1, items: pathItems{blood, 1}}
			next, _ := s.advance(414, pathEvent{20320, pathKill, roll}, 44, 19)
			want := blood + 1
			if int32(roll) < blood {
				want = 0
			}
			if next.items[0] != want {
				t.Fatal(blood, roll, next)
			}
		}
	}
	for _, v := range []struct {
		q int32
		s fighterState
		e pathEvent
	}{
		{414, fighterState{stage: 2, items: pathItems{1: 1, 2: 9}}, pathEvent{30570, raiderScript + "30570-07a.htm", 0}},
		{414, fighterState{stage: 4, items: pathItems{3: 1, 4: 1, 5: 1}}, pathEvent{30501, "Script", 0}},
		{415, fighterState{stage: 13, items: pathItems{10: 1, 20: 1}}, pathEvent{30501, "Script", 0}},
		{415, fighterState{stage: 20}, pathEvent{31979, monkScript + "31979-03.htm", 0}},
		{415, fighterState{stage: 11, items: pathItems{14: 1, 16: 3}}, pathEvent{20017, pathKill, 0}},
	} {
		if next, _ := v.s.advance(v.q, v.e, 44, 19); next != v.s {
			t.Fatal(v, next)
		}
	}
}
