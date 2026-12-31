package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFighterPathOdds(t *testing.T) {
	for _, tc := range []struct {
		q, mob, hand int32
		wins         int
	}{
		{401, 20035, 0, 4}, {401, 20042, 1181, 4}, {403, 20035, 1181, 2}, {403, 20045, 1182, 2}, {403, 20051, 1182, 2}, {403, 20042, 1182, 3}, {403, 20054, 1181, 8}, {403, 20060, 1182, 8}, {403, 20035, 0, 0}, {403, 20060, 1142, 0},
	} {
		s := fighterState{stage: 2, hand: tc.hand}
		s.items[1], s.items[2] = 1, 1
		for roll := -1; roll <= 10; roll++ {
			next, _ := s.advance(tc.q, pathEvent{tc.mob, pathKill, roll}, 0, 19)
			if (next != s) != (roll >= 0 && roll < tc.wins) {
				t.Fatal(tc, roll)
			}
		}
	}
	for _, q := range []int32{401, 403} {
		action := warriorScript + "30010-06.htm"
		npc := int32(30010)
		if q == 403 {
			action = rogueScript + "30379-06.htm"
			npc = 30379
		}
		for _, v := range [][2]int32{{0, 18}, {10, 19}, {4, 20}} {
			if next, _ := (fighterState{}).advance(q, pathEvent{npc, action, 0}, v[0], v[1]); next.stage != 0 {
				t.Fatal("invalid start", q, v)
			}
		}
	}
}

func TestFighterPathsWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_PATHS")
	if root == "" {
		t.Skip("requires private fighter paths pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.FighterPaths {
		t.Fatal(err, p.report)
	}
	classes, quests := []int32{1, 7}, []int32{401, 403}
	if p.report.ElvenPaths {
		classes = append(classes, 19, 22)
		quests = append(quests, 406, 407)
	}
	for _, class := range classes {
		if _, ok := starter(class); ok || p.classes[class].class != class || len(p.classes[class].points) != 0 {
			t.Fatal("class roster", class)
		}
	}
	for _, q := range quests {
		ctx, open, db, c := quest404Database(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		exec := func(query string, args ...any) { t.Helper(); _, e := db.ExecContext(ctx, query, args...); must(e) }
		parent := int32(0)
		if q >= 406 {
			parent = 18
		}
		exec("UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[19], parent)
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,17,100)", c.id)
		var s *play
		roll := 0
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
			s.pathDraw = func(n int) int {
				if roll >= n {
					t.Fatal("wrong draw", n)
				}
				return roll
			}
			if !s.inside || s.count(57) != 123 {
				t.Fatal("world entry")
			}
			t.Cleanup(s.leave)
		}
		reconnect()
		visit := func(id int32) *npc {
			t.Helper()
			for _, group := range p.npcs {
				for _, n := range group {
					if n.data.ID == id && n.hp <= 0 && q >= 406 {
						n.health(n.revive, 0)
					}
					if n.data.ID != id || n.hp <= 0 {
						continue
					}
					a, ok := clericApproach(p.geo, n)
					if !ok {
						continue
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					s.actor.here.Store(&presence{a, s.base().level})
					s.visible = map[int32]*npc{n.id: n}
					s.target = 0
					if !n.monster() {
						click := packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)
						must(s.process(ctx, click))
						must(s.process(ctx, click))
						if s.pageSource != n {
							t.Fatal("menu", id)
						}
					}
					return n
				}
			}
			t.Fatal("missing spawn", id)
			return nil
		}
		click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
		talk := func(id int32) {
			t.Helper()
			visit(id)
			click("Script")
			if id == 30334 && hasBypass(s.page, elfScoutScript+"talk") {
				click(elfScoutScript + "talk")
			}
			if s.page == beziqueMenu {
				click(rogueScript + "start")
			}
		}
		equip := func(id int32) {
			t.Helper()
			v := s.findItem(id)
			if v == nil {
				t.Fatal("missing weapon", id, s.page)
			}
			must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
			if s.pathState(q).hand != id {
				t.Fatal("equip", id)
			}
		}
		kill := func(id int32) {
			t.Helper()
			n := visit(id)
			now := time.Now()
			must(s.land(n, now, n.maxHP))
			must(s.knightTick(now.Add(2500 * time.Millisecond)))
			after := s.pathState(q)
			must(s.land(n, now, n.maxHP))
			must(s.knightTick(now.Add(2500 * time.Millisecond)))
			if s.pathState(q) != after {
				t.Fatal("corpse replay")
			}
		}
		check := func(stage int32) {
			t.Helper()
			if s.journal[q] != stage {
				t.Fatal(q, s.pathState(q), s.page)
			}
		}
		npc, proof, class, choice := int32(30010), int32(1145), int32(1), "02.htm"
		script := warriorScript
		if q == 403 {
			npc, proof, class, choice, script = 30379, 1190, 7, "08.htm", rogueScript
		}
		var gain int32
		if q >= 406 {
			if q == 406 {
				npc, proof, class, choice, gain = 30327, 1204, 19, "12.htm", 2280
			} else {
				npc, proof, class, choice, gain = 30328, 1217, 22, "15.htm", 1000
			}
			startElf := func() {
				talk(npc)
				if q == 406 {
					click(elfKnightScript + "30327-06.htm")
					check(0)
					click(elfKnightScript + "30327-05.htm")
					click(elfKnightScript + "30327-06.htm")
				} else {
					click(elfScoutScript + "30328-05.htm")
				}
				check(1)
			}
			startElf()
			if q == 406 {
				roll = 6
				kill(20035)
			}
			must(s.process(ctx, packet{0x64}.ints(q)))
			reconnect()
			if s.pathState(q) != (fighterState{}) {
				t.Fatal("elf cancellation", q)
			}
			startElf()
			if q == 406 {
				roll = 7
				kill(20042)
				if s.count(1205) != 0 {
					t.Fatal("topaz miss")
				}
				roll = 6
				for range 20 {
					kill(20042)
				}
				check(2)
				talk(30327)
				check(3)
				talk(30317)
				reconnect()
				click(elfKnightScript + "30317-02.htm")
				check(3)
				if s.count(1202) != 1 || s.count(1205) != 20 {
					t.Fatal("lost Sorius letter or topaz")
				}
				talk(30317)
				click(elfKnightScript + "30317-02.htm")
				check(4)
				reconnect()
				if s.count(1276) != 1 || s.count(1205) != 20 {
					t.Fatal("Kluto memo")
				}
				roll = 5
				kill(20782)
				if s.count(1206) != 0 {
					t.Fatal("emerald miss")
				}
				roll = 4
				for range 20 {
					kill(20782)
				}
				check(5)
				talk(30317)
				check(6)
			} else {
				talk(30337)
				click(elfScoutScript + "30337-03.htm")
				check(1)
				click(elfScoutScript + "30337-02.htm")
				click(elfScoutScript + "30337-03.htm")
				check(2)
				talk(30334)
				for j := range int32(4) {
					kill(20053)
					if s.count(1208+j) != 1 {
						t.Fatal("letter order", j)
					}
				}
				check(3)
				talk(30337)
				check(4)
				if s.knight != nil {
					talk(30426)
					check(5)
				}
				roll = 6
				kill(27031)
				if s.count(1293) != 0 {
					t.Fatal("key miss")
				}
				roll = 5
				kill(27031)
				check(6)
				reconnect()
				if s.count(1293) != 1 {
					t.Fatal("missing key")
				}
				talk(30426)
				check(7)
				talk(30337)
				check(8)
			}
			reconnect()
			check(pathLimit(q))
			xp, sp := s.selected.Xp, s.selected.Sp
			if s.knight != nil {
				before := s.pathState(q)
				raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
					return c.applyFighterPath(ctx, conn, q, before, pathEvent{npc, "Script", 0}, p.experience.ToLevel[19])
				})
			} else {
				talk(npc)
				check(0)
				click("Script")
			}
			reconnect()
			check(0)
			if s.selected.Xp != xp+3200 || s.selected.Sp != sp+gain || s.count(proof) != 1 || len(s.bag()) != 3 {
				t.Fatal("elf reward", q, s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
			}
		} else {
			if q == 403 && s.knight != nil {
				talk(30417)
				for _, i := range []int{5, 6, 7, 8} {
					click(knightScript + fmt.Sprintf("30417-%02d.htm", i))
				}
				if s.journal[402] != 1 {
					t.Fatal("start knight")
				}
			}
			start := func() {
				t.Helper()
				talk(npc)
				accept := script + fmt.Sprintf("%d-06.htm", npc)
				click(accept)
				check(0)
				click(script + fmt.Sprintf("%d-05.htm", npc))
				click(accept)
				click(accept)
				check(1)
				if q == 401 {
					talk(30253)
					click(warriorScript + "30253-02.htm")
				} else {
					talk(30425)
					for _, i := range []int{3, 4, 5} {
						click(rogueScript + fmt.Sprintf("30425-%02d.htm", i))
					}
				}
				check(2)
			}
			start()
			if q == 403 {
				equip(1181)
				if s.bag().arrowFor("") == nil {
					t.Fatal("no arrows")
				}
			}
			must(s.process(ctx, packet{0x64}.ints(q)))
			reconnect()
			if s.pathState(q) != (fighterState{}) || s.count(17) != 100 {
				t.Fatal("abort", q)
			}
			start()
			if q == 403 {
				kill(20035)
				if s.count(1183) != 0 {
					t.Fatal("unarmed bones")
				}
				equip(1182)
			}
			roll = 9
			kill(20035)
			check(2)
			roll = 0
			for i := range 10 {
				kill(20042)
				if i == 4 {
					reconnect()
					check(2)
				}
			}
			check(3)
			if q == 401 {
				talk(30253)
				check(4)
				talk(30010)
				click(warriorScript + "30010-10.htm")
				click(warriorScript + "30010-11.htm")
				check(5)
				kill(20038)
				if s.count(1144) != 0 {
					t.Fatal("unarmed spider")
				}
				equip(1142)
				for i := range 20 {
					kill(20038 + int32(i%2)*5)
				}
			} else {
				talk(30425)
				check(4)
				talk(30379)
				check(5)
				equip(1181)
				for _, v := range []int{0, 0, 1, 2, 3} {
					roll = v
					check(5)
					kill(27038)
					if s.count(1186) != 1 {
						t.Fatal("duplicate stolen object")
					}
				}
			}
			check(6)
			reconnect()
			check(6)
			if s.pathState(q).hand == 0 {
				t.Fatal("lost weapon")
			}
			xp, sp := s.selected.Xp, s.selected.Sp
			if q == 401 || s.knight == nil {
				talk(npc)
				check(0)
				click("Script")
			} else {
				before := s.pathState(q)
				// Force the last write to fail after removing the equipped bow and quiver.
				exec("UPDATE interlude_characters SET sp=2147483647 WHERE object_id=$1", c.id)
				if ok, e := c.applyFighterPath(ctx, db, q, before, pathEvent{npc, "Script", 0}, p.experience.ToLevel[19]); ok || e == nil {
					t.Fatal("expected reward overflow")
				}
				exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", c.id, sp)
				reconnect()
				if s.pathState(q) != before || s.bag().arrowFor("") == nil || s.selected.Xp != xp {
					t.Fatal("partial turn-in")
				}
				raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
					return c.applyFighterPath(ctx, conn, q, before, pathEvent{npc, "Script", 0}, p.experience.ToLevel[19])
				})
			}
			reconnect()
			check(0)
			wantBag := 3
			if q == 403 && s.knight != nil {
				wantBag++
				if s.count(1271) != 1 {
					t.Fatal("Knight mark missing")
				}
			}
			if s.count(proof) != 1 || s.count(17) != 100 || len(s.bag()) != wantBag || s.selected.Xp != xp+3200 || s.selected.Sp != sp+1500 {
				t.Fatal("turn in", q, s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
			}
		}
		promote := func(master int32) {
			t.Helper()
			visit(master)
			click("Script ElfHumanFighterChange1")
			click(fmt.Sprintf("Script ElfHumanFighterChange1 %d-%s", master, choice))
			click(fmt.Sprintf("Script ElfHumanFighterChange1 %d", class))
		}
		low := map[int32]int{401: 21, 403: 29, 406: 33, 407: 37}[q]
		for _, master := range fighterSteps[0].masters {
			promote(master)
			want := p.fighters[master].pages[fmt.Sprintf("%d-%02d.htm", master, low)]
			if s.page != want || s.selected.ClassID != parent || s.count(proof) != 1 {
				t.Fatal("level gate", master, s.page)
			}
		}
		exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
		reconnect()
		// The session has a proof, but the authoritative inventory does not.
		exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proof)
		promote(30066)
		reconnect()
		if s.selected.ClassID != parent || s.count(8869) != 0 {
			t.Fatal("promotion without proof")
		}
		if q >= 406 {
			promote(30288)
			if s.page != p.fighters[30288].pages[fmt.Sprintf("30288-%02d.htm", low+3)] || s.selected.ClassID != parent {
				t.Fatal("no proof page", s.page)
			}
		}
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, proof)
		reconnect()
		promote(30373)
		if s.actor.profession != class {
			t.Fatal("promotion", s.page)
		}
		click(fmt.Sprintf("Script ElfHumanFighterChange1 %d", class))
		reconnect()
		if s.selected.ClassID != class || s.count(proof) != 0 || s.count(8869) != 15 || s.count(17) != 100 {
			t.Fatal("transfer", q)
		}
		if q == 403 && s.knight != nil {
			if s.journal[402] != 1 {
				t.Fatal("lost knight quest")
			}
			must(s.process(ctx, packet{0x64}.ints(402)))
			reconnect()
			if s.journal[402] != 0 || s.count(8869) != 15 {
				t.Fatal("knight cleanup")
			}
		}
		t.Log("reconnected", q, class)
	}
}

func TestFighterPathElfGates(t *testing.T) {
	for _, tc := range []struct {
		q, npc, class int32
		cmd           string
	}{
		{406, 30327, 19, elfKnightScript + "30327-06.htm"},
		{407, 30328, 22, elfScoutScript + "30328-05.htm"},
	} {
		e := pathEvent{npc: tc.npc, cmd: tc.cmd}
		for _, v := range []struct {
			class, level int32
			page         string
		}{{0, 20, "02"}, {18, 18, "03"}, {tc.class, 20, "02a"}} {
			next, page := (fighterState{}).advance(tc.q, e, v.class, v.level)
			if next != (fighterState{}) || page != v.page {
				t.Fatal(tc, v, next, page)
			}
		}
		var s fighterState
		s.items[len(elvenItems[tc.q])-1] = 1
		if next, page := s.advance(tc.q, e, 18, 19); next != s || page != "04" {
			t.Fatal("already completed", tc)
		}
	}
	for _, id := range []int32{20035, 20042, 20045, 20051, 20054, 20060} {
		s := fighterState{stage: 1}
		for roll := range 10 {
			next, _ := s.advance(406, pathEvent{id, pathKill, roll}, 18, 19)
			if (next.items[2] == 1) != (roll < 7) {
				t.Fatal(id, roll)
			}
		}
	}
}

func TestKnightPathCreditAfterDeath(t *testing.T) {
	for _, tc := range []struct {
		q, class, mob, stage, mark int32
		slot, roll                 int
	}{
		{406, 18, 20035, 1, 1202, 2, 6},
		{406, 18, 20782, 4, 1276, 3, 4},
		{410, 31, 20049, 1, 1237, 1, 0},
		{410, 31, 20038, 4, 1240, 4, 0},
		{410, 31, 20043, 4, 1240, 5, 0},
	} {
		t.Run(fmt.Sprint(tc.mob), func(t *testing.T) {
			g := &Game{}
			g.pathPages = map[string]string{}
			g.report.DarkFighters = true
			s := &play{inside: true, user: "fighter", game: g, selected: &character{ObjectID: 1, OwnerName: "fighter", ClassID: tc.class}}
			s.actor = &participant{id: 1, owner: "fighter"}
			s.health = 1
			s.journal[tc.q] = tc.stage
			s.bags = map[int32]bag{1: {{InterludeItem: storage.InterludeItem{ItemID: tc.mark, Quantity: 1, EquippedSlot: -1}}}}
			draws := 0
			s.pathDraw = func(n int) int {
				draws++
				if n != 10 || tc.q != 406 || draws > 1 {
					t.Fatal("unexpected roll")
				}
				return tc.roll
			}
			hit := s.knightPathHit(tc.mob)
			now := time.Unix(100, 0)
			s.queueKnightPath(hit, now)
			s.queueKnightPath(hit, now)
			s.health = 0
			if _, _, ok := s.nextKnightPath(now.Add(2499 * time.Millisecond)); ok || draws != 0 || len(s.pathKills) != 1 {
				t.Fatal("early or duplicate event")
			}
			q, e, ok := s.nextKnightPath(now.Add(2500 * time.Millisecond))
			if !ok || q != tc.q || s.ownsCharacter() || e.roll != tc.roll || len(s.pathKills) != 0 {
				t.Fatal("lost kill or allowed live action", e)
			}
			next, _ := s.pathState(tc.q).advance(tc.q, e, tc.class, 20)
			if next.items[tc.slot] != 1 {
				t.Fatal("missing item", next)
			}
			if _, ok := hit.take(s); ok {
				t.Fatal("replayed kill")
			}

			s.health = 1
			hit = s.knightPathHit(tc.mob)
			s.journal[tc.q] = 0
			if _, ok := hit.take(s); ok {
				t.Fatal("cancelled quest")
			}
			s.journal[tc.q] = tc.stage
			if _, ok := hit.take(s); ok {
				t.Fatal("reused rejected kill")
			}
			hit = s.knightPathHit(tc.mob)
			s.actor = &participant{id: 1, owner: s.user}
			if _, ok := hit.take(s); ok {
				t.Fatal("kill crossed reconnect")
			}
			hit = s.knightPathHit(tc.mob)
			s.selected.OwnerName = "other"
			if _, ok := hit.take(s); ok {
				t.Fatal("wrong owner")
			}
		})
	}
}
