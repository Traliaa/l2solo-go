package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestPaths417World(t *testing.T) {
	root := os.Getenv("TEST_CT0_417")
	if root == "" {
		t.Skip("requires private shaman and scavenger pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.ShamanScavenger {
		t.Fatal(err, p.report)
	}
	for _, route := range []struct {
		q   int32
		alt bool
	}{{416, false}, {416, true}, {417, false}, {417, true}} {
		t.Run(fmt.Sprint(route.q, route.alt), func(t *testing.T) {
			// Routes share the imported world. Advance the respawn clock between runs.
			for _, n := range p.mobiles {
				if n.hp == 0 {
					n.health(time.Now().Add(time.Hour), 0)
				}
			}
			q := route.q
			parent, skill, class, proof, gain := int32(49), int32(1090), int32(50), int32(1631), int32(2600)
			script, choice, low, after, missing, already, masters, menus := orcScript, 7, 19, 22, 21, 9, []int32{30500, 30505, 30508, 32097}, p.orcMasters
			if route.alt {
				gain = 3250
			}
			if q == 417 {
				parent, skill, class, proof, gain = 53, 254, 54, 1642, 7080
				script, choice, low, after, missing, already, masters, menus = warehouseScript, 2, 8, 10, 11, 6, []int32{30498, 30503, 30594, 32092}, p.warehouseMasters
			}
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
			visit := func(id int32) {
				t.Helper()
				if id == 30556 || id == 30316 || id == 30498 {
					var n *npc
					if id == 30556 {
						n = s.game.currentToma(time.Now())
					} else {
						for _, group := range p.npcs {
							for _, v := range group {
								if v.data.ID == id {
									n = v
								}
							}
						}
					}
					if n == nil {
						t.Fatal("missing NPC", id)
					}
					a, ok := clericApproach(p.geo, n)
					if id != 30556 {
						// Gludin warehouse geodata returns the roof at the counter. Talk from
						// the walkable floor 48 units north. Service NPCs only require proximity.
						a = n.point
						a.y -= 48
						h, found := p.geo.nearest(a)
						a.z = h.z
						ok = found && h.mask != 0 && distance3(a, n.point) <= 250
					}
					if !ok {
						t.Fatal("unreachable NPC", n.point)
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					s.actor.here.Store(&presence{a, s.base().level})
					must(s.syncNPCs())
					if s.visible[n.id] != n {
						t.Fatal("missing NPC", id)
					}
					s.target = 0
					action := packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)
					must(s.process(ctx, action))
					must(s.process(ctx, action))
				} else {
					visitQuestNPC(t, s, id)
				}
			}
			talk := func(id int32) { t.Helper(); visit(id); click("Script") }
			check := func(stage int32) {
				t.Helper()
				if s.journal[q] != stage {
					t.Fatal(q, stage, s.pathState(q), s.page)
				}
			}
			draw := func(v int) {
				s.pathDraw = func(n int) int {
					if v >= n {
						t.Fatal("roll", n, v)
					}
					return v
				}
			}
			kill := func(id, owner int32) {
				t.Helper()
				var n *npc
				if id == 27056 || id == 27058 {
					live := s.game.spirits.snapshot(time.Now())
					if len(live) != 1 || live[0].data.ID != id || s.visible[live[0].id] != live[0] {
						t.Fatal("missing summon", id, s.pathState(q))
					}
					n = live[0]
				} else {
					n = visitQuestNPC(t, s, id)
				}
				if owner == c.id {
					// Use the learned Spoil effect against the selected target. Model MP
					// recovery and retry misses without running the auto-attack timer.
					s.target = n.id
					w := s.learned[0].Attack
					if w == nil || w.id != 254 {
						t.Fatal("missing Spoil")
					}
					for tries := 0; n.spoil == nil && tries < 12; tries++ {
						s.mp = int32(s.base().mp)
						must(s.spoilImpact(impact{target: n, spell: w}, time.Now()))
						must(s.stopAttack())
						s.pending = nil
						s.closingOn = nil
					}
					if n.spoil == nil || n.spoil.owner != c.id {
						t.Fatal("Spoil failed", id, n.location(), position(s.selected), w.escape)
					}
				} else if owner != 0 {
					n.spoil = &spoilClaim{owner: owner}
				}
				must(s.land(n, time.Now(), n.maxHP))
				state := s.pathState(q)
				must(s.land(n, time.Now(), n.maxHP))
				if state != s.pathState(q) {
					t.Fatal("corpse replay")
				}
				if n.respawn > 0 {
					n.health(time.Now().Add(time.Hour), 0)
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
			start := func() {
				if q == 416 {
					talk(30585)
					click(shamanScript + "30585-06.htm")
					check(0)
					click(shamanScript + "30585-05.htm")
					click(shamanScript + "30585-06.htm")
				} else {
					talk(30524)
					click(scavengerScript + "30524-05.htm")
				}
				check(1)
			}
			start()
			if q == 417 {
				talk(30519)
				draw(0)
				click(scavengerScript + "30519_1")
				talk(30538)
				check(3)
			}
			must(s.process(ctx, packet{0x64}.ints(q)))
			reconnect()
			if s.pathState(q) != (fighterState{}) {
				t.Fatal("cancel")
			}
			start()
			var finish pathEvent
			if q == 416 {
				for _, id := range []int32{20479, 20479, 20415, 20478} {
					kill(id, 0)
				}
				check(2)
				talk(30585)
				check(3)
				talk(30592)
				click(shamanScript + "30592-02.htm")
				click(shamanScript + "30592-03.htm")
				check(4)
				talk(30585)
				click(shamanScript + "30585-11a.htm")
				if route.alt {
					click(shamanScript + "30585-11c.htm")
					check(12)
					talk(31979)
					check(13)
					talk(32057)
					click(shamanScript + "32057-02.htm")
					check(14)
					kill(27319, 0)
					check(14)
					reconnect()
					if s.pathState(q).counter != 1 {
						t.Fatal("lost leopard")
					}
					kill(27319, 0)
					check(15)
					talk(32090)
					check(16)
					kill(27319, 0)
					check(17)
					talk(32090)
					click(shamanScript + "32090-03.htm")
					click(shamanScript + "32090-04.htm")
					check(18)
					kill(27319, 0)
					check(19)
					talk(32090)
					check(20)
					talk(32057)
					click(shamanScript + "32057-05.htm")
					check(21)
					finish = pathEvent{31979, "Script", 0}
				} else {
					click(shamanScript + "30585-11b.htm")
					check(5)
					talk(30502)
					check(6)
					for range 3 {
						kill(20335, 0)
					}
					check(7)
					talk(30502)
					check(8)
					talk(30593)
					click(shamanScript + "30593-02.htm")
					click(shamanScript + "30593-03.htm")
					check(9)
					draw(9)
					for j := range 8 {
						kill([]int32{20038, 20043}[j%2], 0)
					}
					reconnect()
					draw(9)
					kill(20043, 0)
					kill(27056, 0)
					check(10)
					talk(30593)
					check(11)
					finish = pathEvent{30502, shamanScript + "30502-07.htm", 0}
				}
			} else {
				talk(30519)
				draw(0)
				click(scavengerScript + "30519_1")
				check(2)
				for j := range 5 {
					talk([]int32{30538, 30517, 30525}[j%3])
					check(3)
					if j == 1 {
						reconnect()
						if s.pathState(q).counter != 20 {
							t.Fatal("lost Mion points")
						}
					}
					talk(30519)
					if j == 4 {
						break
					}
					draw((j + 1) % 3)
					click(scavengerScript + "30519_2")
					if route.alt && j == 2 {
						talk(30519)
						click(scavengerScript + "30519-09.htm")
						break
					}
				}
				check(4)
				talk(30556)
				check(5)
				for j := range 7 {
					draw(10)
					for k := range 22 {
						kill(20777, 0)
						if j == 0 && k == 10 {
							reconnect()
							draw(10)
							stale := s.pathState(q)
							stale.counter--
							applied, err := c.applyFighterPath(ctx, db, q, stale, pathEvent{20777, pathKill, 0}, p.experience.ToLevel[19])
							must(err)
							if applied {
								t.Fatal("stale bear counter accepted")
							}
							if s.pathState(q).counter != 11 {
								t.Fatal("lost bear counter")
							}
						}
					}
					owner := c.id
					switch j {
					case 0:
						owner = 0
					case 1:
						owner++
					}
					kill(27058, owner)
					if s.count(1655) != max(0, int32(j-1)) {
						t.Fatal("honey", j, s.pathState(q))
					}
				}
				check(6)
				talk(30556)
				check(7)
				draw(0)
				kill(20403, 0)
				kill(20508, c.id+1)
				draw(33)
				kill(20403, c.id)
				draw(60)
				kill(20508, c.id)
				if s.count(1656) != 0 {
					t.Fatal("incorrect bead credit")
				}
				for range 10 {
					draw(32)
					kill(20403, c.id)
					draw(59)
					kill(20508, c.id)
				}
				check(8)
				talk(30556)
				if route.alt {
					click(scavengerScript + "30556-06b.htm")
					check(12)
					finish = pathEvent{31958, scavengerScript + "31958-02.htm", 0}
				} else {
					click(scavengerScript + "30556-05b.htm")
					check(9)
					talk(30316)
					click(scavengerScript + "30316-03.htm")
					check(10)
					talk(30557)
					click(scavengerScript + "30557-02.htm")
					click(scavengerScript + "30557-03.htm")
					check(11)
					finish = pathEvent{30316, "Script", 0}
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
				if finish.cmd != "Script" {
					click(finish.cmd)
				}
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
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, proof)
			reconnect()
			promote(masters[3], after)
			click(fmt.Sprintf("%s %d", script, class))
			reconnect()
			if s.selected.ClassID != class || s.count(8869) != 15 || s.count(proof) != 0 {
				t.Fatal("transfer", class)
			}
			promote(masters[2], already)
			if q == 417 && len(p.recipes) > 0 {
				exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,172,1)", c.id)
				must(s.resumeTraining(ctx))
				if s.craftLimit() != 50 {
					t.Fatal("Scavenger lost starting craft")
				}
				must(s.process(ctx, packet{0xac}.ints(0)))
			}
			t.Log("reconnected", q, class, gain)
		})
	}
}

func TestPaths417Limits(t *testing.T) {
	for _, v := range []struct {
		q, parent int32
		e         pathEvent
	}{{416, 49, pathEvent{30585, shamanScript + "30585-06.htm", 0}}, {417, 53, pathEvent{30524, scavengerScript + "30524-05.htm", 0}}} {
		for _, pair := range [][2]int32{{v.parent, 18}, {44, 19}, {50, 20}, {54, 20}} {
			if got, _ := (fighterState{}).advance(v.q, v.e, pair[0], pair[1]); got != (fighterState{}) {
				t.Fatal(v, pair, got)
			}
		}
		var done fighterState
		done.items[len(elvenItems[v.q])-1] = 1
		if got, page := done.advance(v.q, v.e, v.parent, 19); got != done || page != "04" {
			t.Fatal(v, got, page)
		}
	}
	for parasites, want := range []int{0, 0, 0, 0, 0, 1, 2, 2, 10} {
		spawns := 0
		for roll := range 10 {
			state := fighterState{stage: 9, items: pathItems{11: 1, 13: int32(parasites)}}
			next, _ := state.advance(416, pathEvent{20043, pathKill, roll}, 49, 19)
			if next.items[13] == 0 {
				spawns++
			} else if next.items[13] != int32(parasites+1) {
				t.Fatal(next)
			}
		}
		if spawns != want {
			t.Fatal(parasites, spawns)
		}
	}
	for kills := range int32(31) {
		spawns := 0
		for roll := range 100 {
			state := fighterState{stage: 5, counter: kills, items: pathItems{10: 1}}
			next, _ := state.advance(417, pathEvent{20777, pathKill, roll}, 53, 19)
			if next.counter == 0 {
				spawns++
			}
		}
		if spawns != []int{0, 11, 21, 31, 41, 51, 61, 71, 81, 91, 100}[max(0, kills-20)] {
			t.Fatal(kills, spawns)
		}
	}
	for _, v := range []struct {
		q, parent int32
		s         fighterState
		e         pathEvent
	}{
		{416, 49, fighterState{stage: 11}, pathEvent{30502, shamanScript + "30502-07.htm", 0}},
		{416, 49, fighterState{stage: 3, items: pathItems{4: 1}}, pathEvent{30592, shamanScript + "30592-03.htm", 0}},
		{417, 53, fighterState{stage: 8, items: pathItems{11: 1, 13: 19}}, pathEvent{30556, scavengerScript + "30556-05b.htm", 0}},
		{417, 53, fighterState{stage: 12}, pathEvent{31958, scavengerScript + "31958-02.htm", 0}},
		{417, 53, fighterState{stage: 11}, pathEvent{30316, "Script", 0}},
		{417, 53, fighterState{stage: 3, items: pathItems{5: 1}}, pathEvent{30525, "Script", 0}},
	} {
		if got, _ := v.s.advance(v.q, v.e, v.parent, 19); got != v.s {
			t.Fatal(v, got)
		}
	}
}

func TestPaths417Toma(t *testing.T) {
	g := &Game{}
	g.tomaData = &npcData{ID: 30556, Type: "Folk"}
	now := time.Now()
	first := g.currentToma(now)
	if g.currentToma(now.Add(30*time.Minute-time.Nanosecond)) != first {
		t.Fatal("early rotation")
	}
	now = now.Add(30 * time.Minute)
	found := make(chan *npc, 16)
	for range cap(found) {
		go func() { found <- g.currentToma(now) }()
	}
	next := g.currentToma(now)
	if next.id == first.id {
		t.Fatal("stale Toma")
	}
	for range cap(found) {
		if <-found != next {
			t.Fatal("duplicate Toma")
		}
	}
}
