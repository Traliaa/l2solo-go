package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestArtisanWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_418")
	if root == "" {
		t.Skip("requires private artisan pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.Artisan {
		t.Fatal(err, p.report)
	}

	counts := map[int32]int{}
	for _, group := range p.npcs {
		for _, n := range group {
			counts[n.data.ID]++
		}
	}
	if counts[20389] != 17 || counts[20390] != 16 || counts[32052] != 1 || counts[20017] != 33 || len(p.orcPages[418]) != 65 {
		t.Fatal("artisan spawns or pages", counts[20389], counts[20390], counts[32052], counts[20017], len(p.orcPages[418]))
	}
	for _, concurrent := range []bool{false, true} {
		for route, name := range []string{"KlutoHigh", "KlutoLow", "Lockirin", "Obi", "Rydel", "Hitchi"} {
			if concurrent {
				name += "/concurrent"
			}
			t.Run(name, func(t *testing.T) {
				const q int32 = 418
				const parent, skill, class, proof int32 = 53, 254, 56, 1635
				gain := int32(3490)
				script, choice, low, after, missing, already, masters, menus := blacksmithScript, 2, 8, 10, 11, 6, []int32{30499, 30504, 30595, 32093}, p.warehouseMasters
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

				click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
				visit := func(id int32) { t.Helper(); visitQuestNPC(t, s, id) }
				check := func(stage int32) {
					t.Helper()
					if s.journal[q] != stage {
						t.Fatal(q, stage, s.pathState(q), s.page)
					}
				}
				promote := func(id int32, want int) {
					t.Helper()
					visit(id)
					click(script)
					click(fmt.Sprintf("%s %d-%02d.htm", script, id, choice))
					click(fmt.Sprintf("%s %d", script, class))
					if s.page != menus[id][fmt.Sprintf("%d-%02d.htm", id, want)] {
						t.Fatal("transfer", id, want, s.page)
					}
				}
				promote(masters[0], low+1)

				talk := func(id int32, pages string) {
					t.Helper()
					visit(id)
					click("Script")
					if hasBypass(s.page, artisanScript+"talk") {
						click(artisanScript + "talk")
					}
					for _, page := range strings.Fields(pages) {
						cmd := artisanScript + artisanFile(id, page)
						if !hasBypass(s.page, cmd) {
							t.Fatal(id, cmd, s.pathState(q), s.page)
						}
						click(cmd)
					}
				}
				kill := func(id int32, roll int) {
					t.Helper()
					n := visitQuestNPC(t, s, id)
					s.pathDraw = func(int) int { return roll }
					must(s.land(n, time.Now(), n.maxHP))
					n.health(time.Now().Add(time.Hour), 0)
				}
				talk(30527, "")
				click(artisanScript + "30527-06.htm")
				check(0)
				talk(30527, "05 06")
				check(1)
				kill(20390, 4)
				must(s.process(ctx, packet{0x64}.ints(q)))
				reconnect()
				if s.pathState(q) != (fighterState{}) {
					t.Fatal("cancel", s.pathState(q))
				}
				talk(30527, "05 06")
				kill(20390, 5)
				kill(20389, 7)
				if s.count(1636)+s.count(1637) != 0 {
					t.Fatal("drop threshold")
				}
				for range 3 {
					kill(20390, 4)
				}
				reconnect()
				for range 10 {
					kill(20389, 6)
				}
				check(2)
				var id int32
				var pages string
				if route < 2 {
					talk(30527, "08a")
					check(3)
					talk(30317, []string{"02 03 04", "05 06 07"}[route])
					check(4)
					talk(30298, "02 03")
					check(5)
					kill(20017, 2)
					check(5)
					kill(20017, 1)
					check(6)
					talk(30298, "06")
					check(7)
					id, pages = 30317, "11 12"
					if route == 0 {
						gain = 6980
						pages = "10"
					}
				} else {
					talk(30527, "08b")
					check(8)
					talk(32052, []string{"02 02a 04 05 06", "03 04 05 06"}[route%2])
					check(9)
					switch route {
					case 2:
						talk(31963, "02 03")
						check(10)
						id, pages = 30531, "02 03 04 05"
					case 3:
						talk(31963, "02 05")
						check(11)
						id, pages = 32052, "08 09 10 11"
					case 4:
						talk(31963, "06 07")
						check(12)
						id, pages = 31956, "02 03 04"
					case 5:
						id, pages = 31963, "06 09 10"
					}
				}
				reconnect()
				xp, sp := s.selected.Xp, s.selected.Sp
				if concurrent {
					before := s.pathState(q)
					steps := strings.Fields(pages)
					finish := pathEvent{id, artisanScript + artisanFile(id, steps[len(steps)-1]), 0}
					raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
						return c.applyFighterPath(ctx, conn, q, before, finish, p.experience.ToLevel[19])
					})
				} else {
					talk(id, pages)
					check(0)
				}
				reconnect()
				if s.selected.Xp != xp+3200 || s.selected.Sp != sp+gain || s.count(proof) != 1 || len(s.bag()) != 2 {
					t.Fatal("payout", s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
				}
				for _, id := range masters {
					promote(id, low)
				}
				exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
				exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proof)
				reconnect()
				promote(masters[1], missing)
				if s.selected.ClassID != parent || s.count(8869) != 0 {
					t.Fatal("missing proof")
				}
				// Java takes the whole proof stack and awards one set of coupons.
				quantity := 1
				if route == 0 && !concurrent {
					quantity = 2
				}
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, proof, quantity)
				reconnect()
				promote(masters[3], after)
				click(fmt.Sprintf("%s %d", script, class))
				reconnect()
				if s.selected.ClassID != class || s.count(8869) != 15 || s.count(proof) != 0 {
					t.Fatal("transfer", class)
				}
				promote(masters[2], already)
				if len(p.recipes) > 0 {
					exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,172,1)", c.id)
					must(s.resumeTraining(ctx))
					if s.craftLimit() != 50 {
						t.Fatal("Artisan lost starting craft")
					}
					must(s.process(ctx, packet{0xac}.ints(0)))
				}
				t.Log("reconnected", q, class, gain)
			})
		}
	}

}

func TestArtisanGuards(t *testing.T) {
	start := pathEvent{npc: 30527, cmd: artisanScript + "30527-06.htm"}
	for _, v := range []struct {
		class, level, proof int32
		page                string
	}{{53, 18, 0, "03"}, {54, 19, 0, "02"}, {56, 20, 0, "02a"}, {53, 19, 1, "04"}} {
		s := fighterState{items: pathItems{9: v.proof}}
		if got, page := s.advance(418, start, v.class, v.level); got != s || page != v.page {
			t.Fatal(v, got, page)
		}
	}
	finish := pathEvent{npc: 30317, cmd: artisanScript + "30317-10.htm"}
	for _, stage := range []int32{0, 3, 7, 9, 10, 11, 12} {
		s := fighterState{stage: stage, items: pathItems{1: 1, 2: 1}}
		if got, _ := s.advance(418, finish, 53, 19); got != s {
			t.Fatal("missing box or wrong route", got)
		}
	}
	s := fighterState{stage: 1, items: pathItems{0: 1, 3: 10, 4: 1}}
	got, _ := s.advance(418, pathEvent{20390, pathKill, 4}, 53, 19)
	if got.stage != 2 || got.items[4] != 2 {
		t.Fatal("leader last", got)
	}
}
