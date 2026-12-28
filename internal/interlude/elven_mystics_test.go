package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestMagePaths(t *testing.T) {
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		var s fighterState
		step := func(id int32, cmd string, roll int) {
			s, _ = s.advance(408, pathEvent{id, cmd, roll}, 25, 19)
		}
		step(30414, mageScript+"30414-06.htm", 0)
		for _, idx := range order {
			g := gemTasks[idx]
			step(30414, mageScript+"30414-"+g.choice+".htm", 0)
			sent := s
			step(30414, mageScript+"30414-"+gemTasks[(idx+1)%3].choice+".htm", 0)
			if s != sent {
				t.Fatal("overlapping assignments")
			}
			step(g.npc, "Script", 0)
			if g.npc != 30423 {
				step(g.npc, mageScript+fmt.Sprintf("%d-02.htm", g.npc), 0)
			}
			for roll := range 10 {
				next, _ := s.advance(408, pathEvent{g.mob, pathKill, roll}, 25, 19)
				if (next != s) != (roll < []int{7, 4, 4}[idx]) {
					t.Fatal(order, roll)
				}
			}
			for j := range g.limit + 1 {
				step(g.mob, pathKill, 0)
				if s.items[g.trophy] != min(j+1, g.limit) {
					t.Fatal(order, j)
				}
			}
			step(g.npc, "Script", 0)
			done := s
			step(30414, mageScript+"30414-"+g.choice+".htm", 0)
			if done != s || s.items[g.gem] != 1 {
				t.Fatal("duplicate stone", order)
			}
		}
		step(30414, "Script", 0)
		if s.stage != 0 || s.items[13] != 1 {
			t.Fatal(order, s)
		}
	}
	for _, e := range []pathEvent{{30414, mageScript + "30414-06.htm", 0}, {30293, oracleScript + "30293-05.htm", 0}} {
		for _, v := range [][2]int32{{25, 18}, {10, 19}, {26, 20}, {29, 20}} {
			if s, _ := (fighterState{}).advance(mageNPC(e.npc), e, v[0], v[1]); s != (fighterState{}) {
				t.Fatal(e, v)
			}
		}
	}
	for id := int32(27032); id <= 27034; id++ {
		s := fighterState{stage: 2, items: pathItems{1}}
		next, _ := s.advance(409, pathEvent{id, pathKill, 0}, 25, 19)
		if next.stage != 3 || next.items[3] != 1 {
			t.Fatal(id, next)
		}
		again, _ := next.advance(409, pathEvent{id, pathKill, 0}, 25, 19)
		if again != next {
			t.Fatal("extra order")
		}
	}
}
func TestMageWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_MAGES")
	if root == "" {
		t.Skip("requires private mage pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.ElvenMystics {
		t.Fatal(err, p.report)
	}
	t.Run("shared summons", func(t *testing.T) {
		g := &Game{gamePack: p}
		var wg sync.WaitGroup
		for range 16 {
			wg.Go(func() { g.spawnOracle(2); g.spawnOracle(4) })
		}
		wg.Wait()
		live := g.spirits.snapshot(time.Now())
		if len(live) != 4 {
			t.Fatal("duplicate summons", len(live))
		}
		for _, n := range live {
			g.removeOracle(n)
		}
		if len(g.spirits.snapshot(time.Now())) != 0 {
			t.Fatal("unreleased summons")
		}
	})
	for _, q := range []int32{408, 409} {
		ctx, open, db, c := quest404Database(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		exec := func(query string, args ...any) { t.Helper(); _, e := db.ExecContext(ctx, query, args...); must(e) }
		exec("UPDATE interlude_characters SET xp=$2,class_id=25 WHERE object_id=$1", c.id, p.experience.ToLevel[19])
		exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1040,1)", c.id)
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
			if !s.inside || s.count(57) != 123 || len(s.learned) != 1 || s.learned[0].ID != 1040 {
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
		npc, proof, class, gain, choice, low := int32(30414), int32(1230), int32(26), int32(1890), 9, 26
		accept := mageScript + "30414-06.htm"
		if q == 409 {
			npc, proof, class, gain, choice, low = 30293, 1235, 29, 1130, 12, 30
			accept = oracleScript + "30293-05.htm"
		}
		if _, ok := starter(class); ok || p.classes[class].class != class {
			t.Fatal("class", class)
		}
		start := func() { t.Helper(); talk(npc); click(accept); click(accept); check(1) }
		start()
		must(s.process(ctx, packet{0x64}.ints(q)))
		reconnect()
		if s.pathState(q) != (fighterState{}) {
			t.Fatal("cancel", q)
		}
		start()
		if q == 408 {
			for _, j := range []int{1, 2, 0} {
				g := gemTasks[j]
				talk(30414)
				click(mageScript + "30414-" + g.choice + ".htm")
				if g.npc == 30157 {
					exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,2,4)", c.id)
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,689,1)", c.id)
					reconnect()
					talk(30157)
					if s.page != greenisMenu {
						t.Fatal("quest menu", s.page)
					}
					click("Script")
					if s.journal[2] != 5 || s.count(693) != 1 {
						t.Fatal("quest 2")
					}
				}
				talk(g.npc)
				if g.npc == 30157 {
					click(mageScript + "ruby")
				}
				if g.npc != 30423 {
					click(mageScript + fmt.Sprintf("%d-02.htm", g.npc))
				}
				if s.count(elvenItems[q][g.token]) != 1 {
					t.Fatal("missing token", g, s.page)
				}
				s.pathDraw = func(int) int { return g.odds }
				must(s.land(visit(g.mob), time.Now(), 100000))
				if s.count(elvenItems[q][g.trophy]) != 0 {
					t.Fatal("miss")
				}
				for k := range g.limit {
					s.pathDraw = func(int) int { return g.odds - 1 }
					n := visit(g.mob)
					must(s.land(n, time.Now(), n.maxHP))
					if k == 0 {
						reconnect()
					}
					if s.count(elvenItems[q][g.trophy]) != k+1 {
						t.Fatal("trophy", g, k, s.pathState(q))
					}
				}
				talk(g.npc)
				if g.npc == 30157 {
					click(mageScript + "ruby")
				}
				if s.count(elvenItems[q][g.gem]) != 1 {
					t.Fatal("gem", g, s.page)
				}
			}
		} else {
			summon := func() {
				talk(30424)
				click(spawnLizards)
				click(oracleScript + "30424-07.htm")
				click(oracleScript + "30424-09.htm")
				click(spawnLizards)
				check(2)
				if len(s.game.spirits.snapshot(time.Now())) != 3 {
					t.Fatal("group", s.page)
				}
			}
			summon()
			summon()
			reconnect()
			check(2)
			summon()
			strike := func(id int32) {
				t.Helper()
				for _, n := range s.game.spirits.snapshot(time.Now()) {
					if n.data.ID != id {
						continue
					}
					if s.visible[n.id] != n {
						t.Fatal("invisible", id, n.point, position(s.selected))
					}
					if _, ok := clericApproach(p.geo, n); !ok {
						t.Fatal("blocked", id)
					}
					must(s.land(n, time.Now(), n.maxHP))
					return
				}
				t.Fatal("missing monster", id, s.page)
			}
			strike(27033)
			check(3)
			strike(27032)
			strike(27034)
			if s.count(1234) != 1 {
				t.Fatal("order")
			}
			talk(30424)
			check(4)
			for _, arg := range []string{"02", "03"} {
				talk(30428)
				click(oracleScript + "30428-" + arg + ".htm")
				click(spawnTamil)
				if len(s.game.spirits.snapshot(time.Now())) != 1 {
					t.Fatal("Tamil", s.page)
				}
			}
			strike(27035)
			check(5)
			reconnect()
			talk(30428)
			check(6)
			talk(30424)
			check(7)
		}
		reconnect()
		xp, sp := s.selected.Xp, s.selected.Sp
		if s.knight != nil {
			before := s.pathState(q)
			raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
				return c.applyFighterPath(ctx, conn, q, before, pathEvent{npc, "Script", 0}, p.experience.ToLevel[19])
			})
		} else {
			talk(npc)
			check(0)
		}
		reconnect()
		check(0)
		wantBag := 2
		if q == 408 {
			wantBag++
			if s.count(693) != 1 {
				t.Fatal("quest 2 item lost")
			}
		}
		if s.selected.Xp != xp+3200 || s.selected.Sp != sp+gain || s.count(proof) != 1 || len(s.bag()) != wantBag {
			t.Fatal("payout", s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
		}
		promote := func(id int32, want int) {
			t.Helper()
			visit(id)
			click(levianScript)
			click(fmt.Sprintf("%s %d-%02d.htm", levianScript, id, choice))
			click(fmt.Sprintf("%s %d", levianScript, class))
			if s.page != p.mageMasters[id][fmt.Sprintf("%d-%02d.htm", id, want)] {
				t.Fatal("transfer page", id, want, s.page)
			}
		}
		for _, id := range mageMasters {
			promote(id, low)
		}
		exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
		exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proof)
		reconnect()
		promote(30070, low+3)
		if s.selected.ClassID != 25 || s.count(8869) != 0 {
			t.Fatal("no proof")
		}
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, proof)
		reconnect()
		promote(30289, low+2)
		click(fmt.Sprintf("%s %d", levianScript, class))
		reconnect()
		if s.selected.ClassID != class || s.count(8869) != 15 || s.count(proof) != 0 {
			t.Fatal("promotion", class)
		}
		t.Log("reconnected", q, class)
	}
}
