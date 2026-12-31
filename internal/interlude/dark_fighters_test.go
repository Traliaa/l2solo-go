package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func visitQuestNPC(t *testing.T, s *play, id int32) *npc {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Helper()
	for _, group := range s.game.npcs {
		for _, n := range group {
			if n.data.ID != id || n.hp <= 0 {
				continue
			}
			a, ok := clericApproach(s.game.geo, n)
			if !ok {
				continue
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
			s.actor.here.Store(&presence{a, s.base().level})
			must(s.syncNPCs())
			if s.visible[n.id] != n {
				t.Fatal("missing visible NPC", id)
			}
			s.target = 0
			if !n.monster() {
				click := packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)
				must(s.process(s.ctx, click))
				must(s.process(s.ctx, click))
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

func TestDarkFighterConditions(t *testing.T) {
	for _, tc := range []struct {
		q, npc int32
		accept string
	}{{410, 30329, palusScript + "30329-06.htm"}, {411, 30416, assassinScript + "30416-05.htm"}} {
		e := pathEvent{npc: tc.npc, cmd: tc.accept}
		for _, v := range [][2]int32{{0, 19}, {31, 18}, {38, 20}, {32, 20}, {35, 20}} {
			if s, _ := (fighterState{}).advance(tc.q, e, v[0], v[1]); s != (fighterState{}) {
				t.Fatal(tc, v)
			}
		}
		var s fighterState
		s.items[len(elvenItems[tc.q])-1] = 1
		if next, page := s.advance(tc.q, e, 31, 20); s != next || page != "04" {
			t.Fatal("already finished", tc, page)
		}
	}
	for _, seq := range [][]int32{{20038, 20038, 20043, 20043, 20043, 20043, 20043}, {20043, 20043, 20043, 20043, 20043, 20043, 20038}} {
		s := fighterState{stage: 4, items: pathItems{3: 1}}
		for i, id := range seq {
			if s.stage != 4 {
				t.Fatal("early completion", seq, i)
			}
			s, _ = s.advance(410, pathEvent{npc: id, cmd: pathKill}, 31, 19)
		}
		if s.stage != 5 || s.items[4] != 1 || s.items[5] != 5 {
			t.Fatal(seq, s)
		}
	}
	for _, stage := range []int32{1, 2, 3, 4, 6, 7} {
		s := fighterState{stage: stage}
		if next, _ := s.advance(411, pathEvent{npc: 27036, cmd: pathKill}, 31, 19); next != s {
			t.Fatal("early or duplicate tears", stage)
		}
	}
}

func TestDarkFighterWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_DARK_FIGHTERS")
	if root == "" {
		t.Skip("requires private dark fighter pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.DarkFighters {
		t.Fatal(err, p.report)
	}
	quests := []int32{410, 411}
	if p.report.DarkMystics {
		quests = append(quests, 412, 413)
	}
	for _, q := range quests {
		parent, skill := int32(31), int32(3)
		if q >= 412 {
			parent, skill = 38, 1040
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
			now := time.Now()
			must(s.land(n, now, n.maxHP))
			must(s.knightTick(now.Add(2500 * time.Millisecond)))
			before := s.pathState(q)
			must(s.land(n, now, n.maxHP))
			must(s.knightTick(now.Add(2500 * time.Millisecond)))
			if s.pathState(q) != before {
				t.Fatal("corpse replay", id)
			}
		}
		npc, proof, class, gain, choice, low, index := int32(30329), int32(1244), int32(32), int32(1500), 2, 15, 0
		if q == 411 {
			npc, proof, class, gain, choice, low, index = 30416, 1252, 35, 3930, 5, 19, 1
		}
		if q == 412 {
			npc, proof, class, gain, choice, low, index = 30421, 1261, 39, 1650, 9, 23, 2
		}
		if q == 413 {
			npc, proof, class, gain, choice, low, index = 30330, 1270, 42, 3120, 12, 27, 3
		}
		if _, ok := starter(class); ok || p.classes[class].class != class {
			t.Fatal("class", class)
		}
		promote := func(id int32, want int) {
			t.Helper()
			visit(id)
			click(darkScript)
			click(fmt.Sprintf("%s %d-%02d.html", darkScript, id, choice))
			click(fmt.Sprintf("%s %d", darkScript, index))
			if s.page != p.darkMasters[id][fmt.Sprintf("%d-%02d.html", id, want)] {
				t.Fatal("transfer page", id, want, s.page)
			}
		}
		promote(30290, low)
		start := func() {
			t.Helper()
			talk(npc)
			switch q {
			case 412:
				click(darkWizardScript + "30421-05.htm")
			case 413:
				click(shillienScript + "30330-06.htm")
				check(0)
				click(shillienScript + "30330-05.htm")
				click(shillienScript + "30330-06.htm")
				click(shillienScript + "30330-06a.htm")
				click(shillienScript + "30330-06b.htm")
				if s.page != p.darkMysticPages["30330-06b.htm"] {
					t.Fatal("Sidra lore")
				}
			case 410:
				click(palusScript + "30329-06.htm")
				check(0)
				click(palusScript + "30329-05.htm")
				click(palusScript + "30329-06.htm")
			default:
				click(assassinScript + "30416-05.htm")
			}
			check(1)
		}
		start()
		switch q {
		case 412:
			talk(30419)
		case 413:
			talk(30377)
			click(shillienScript + "30377-02.htm")
			kill(20776)
		case 410:
			kill(20049)
		default:
			talk(30419)
			click(assassinScript + "30419-02.htm")
			click(assassinScript + "30419-05.htm")
			check(2)
		}
		must(s.process(ctx, packet{0x64}.ints(q)))
		reconnect()
		if s.pathState(q) != (fighterState{}) {
			t.Fatal("cancel", q)
		}
		start()
		switch q {
		case 412:
			s.pathDraw = func(int) int { return 0 }
			kill(20015)
			kill(20518)
			kill(20045)
			if s.count(1257)+s.count(1259)+s.count(1260) != 0 {
				t.Fatal("missing token")
			}
			talk(30421)
			click(darkWizardScript + "30421-07.htm")
			talk(30415)
			click(darkWizardScript + "30415-03.htm")
			if s.count(1277) != 0 {
				t.Fatal("dialog skip")
			}
			click(darkWizardScript + "30415-02.htm")
			click(darkWizardScript + "30415-03.htm")
			talk(30418)
			click(darkWizardScript + "30418-02.htm")
			talk(30419)
			if s.page != p.darkMysticPages["30419-01.htm"] || s.count(1279) != 1 {
				t.Fatal("Arkenia page", s.page)
			}
			reconnect()
			check(1)
			for _, id := range []int32{20015, 20022, 20045, 20517, 20518} {
				s.pathDraw = func(int) int { return 5 }
				kill(id)
			}
			if s.count(1257)+s.count(1259)+s.count(1260) != 0 {
				t.Fatal("miss")
			}
			s.pathDraw = func(int) int { return 4 }
			for _, id := range []int32{20015, 20517, 20045, 20015, 20518, 20045, 20015, 20045, 20022, 20015, 20045} {
				kill(id)
			}
			reconnect()
			if s.count(1257) != 3 || s.count(1259) != 2 || s.count(1260) != 3 {
				t.Fatal("trophies", s.pathState(q))
			}
			talk(30421)
			check(1)
			talk(30419)
			talk(30415)
			talk(30418)
			for id := int32(1253); id <= 1256; id++ {
				if s.count(id) != 1 {
					t.Fatal("seed", id)
				}
			}
		case 413:
			talk(30377)
			click(shillienScript + "30377-02.htm")
			check(2)
			kill(20457)
			for j := range int32(5) {
				kill(20776)
				if j == 2 {
					reconnect()
				}
				if s.count(1263) != 4-j || s.count(1264) != j+1 {
					t.Fatal("sheets", j, s.pathState(q))
				}
			}
			check(3)
			kill(20776)
			talk(30377)
			check(4)
			talk(30375)
			click(shillienScript + "30375-04.htm")
			check(4)
			for _, page := range []string{"02", "03", "04"} {
				click(shillienScript + "30375-" + page + ".htm")
			}
			check(5)
			kill(20776)
			for j := range 10 {
				kill([]int32{20457, 20458, 20514, 20515}[j%4])
			}
			check(6)
			kill(20458)
			reconnect()
			if s.count(1268) != 10 || s.count(1265) != 1 {
				t.Fatal("bones", s.pathState(q))
			}
			talk(30375)
			check(7)
			if s.count(1269) != 1 || s.count(1265) != 1 {
				t.Fatal("books")
			}
		case 410:
			kill(20038)
			if s.count(1241) != 0 {
				t.Fatal("early carapace")
			}
			for range 12 {
				kill(20049)
			}
			reconnect()
			check(1)
			if s.count(1238) != 12 {
				t.Fatal("skulls")
			}
			kill(20049)
			check(2)
			kill(20049)
			if s.count(1238) != 13 {
				t.Fatal("excess skulls")
			}
			talk(30329)
			reconnect()
			click(palusScript + "30329-10.htm")
			check(2)
			if s.count(1237) != 1 || s.count(1238) != 13 {
				t.Fatal("lost talisman or skulls")
			}
			talk(30329)
			click(palusScript + "30329-10.htm")
			check(3)
			talk(30422)
			click(palusScript + "30422-02.htm")
			check(4)
			if s.knight != nil {
				kill(20038)
			}
			for range 5 {
				kill(20043)
			}
			if s.knight == nil {
				check(4)
				kill(20038)
			}
			check(5)
			talk(30422)
			click(palusScript + "30422-06.htm")
			check(6)
			if s.count(1243) != 1 || s.count(1241)+s.count(1242)+s.count(1240) != 0 {
				t.Fatal("coffin")
			}
		default:
			talk(30419)
			click(assassinScript + "30419-05.htm")
			check(1)
			click(assassinScript + "30419-02.htm")
			click(assassinScript + "30419-04.htm")
			click(assassinScript + "30419-05.htm")
			check(2)
			talk(30382)
			click(assassinScript + "30382-02.htm")
			click(assassinScript + "30382-03.htm")
			check(3)
			for range 9 {
				kill(20369)
			}
			reconnect()
			check(3)
			if s.count(1248) != 9 {
				t.Fatal("molars")
			}
			kill(20369)
			kill(20369)
			check(4)
			if s.count(1248) != 10 {
				t.Fatal("excess molars")
			}
			talk(30382)
			check(5)
			kill(27036)
			check(6)
			reconnect()
			if s.count(1250) != 1 || s.count(1247)+s.count(1248) != 0 {
				t.Fatal("tears")
			}
			talk(30419)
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
			click("Script")
		}
		reconnect()
		check(0)
		if s.selected.Xp != xp+3200 || s.selected.Sp != sp+gain || s.count(proof) != 1 || len(s.bag()) != 2 {
			t.Fatal("payout", s.pathState(q), s.selected.Xp-xp, s.selected.Sp-sp)
		}
		for _, id := range []int32{30290, 30297, 30462} {
			promote(id, low+1)
		}
		exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
		reconnect()
		exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proof)
		visit(30297)
		click(darkScript)
		click(fmt.Sprintf("%s 30297-%02d.html", darkScript, choice))
		click(fmt.Sprintf("%s %d", darkScript, index))
		reconnect()
		promote(30297, low+2)
		if s.selected.ClassID != parent || s.count(8869) != 0 {
			t.Fatal("no proof")
		}
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, proof)
		reconnect()
		// One path may remain active after the player selects the other.
		other := int32(411)
		switch q {
		case 412:
			other = 413
			talk(30330)
			click(shillienScript + "30330-05.htm")
			click(shillienScript + "30330-06.htm")
		case 413:
			other = 412
			talk(30421)
			click(darkWizardScript + "30421-05.htm")
		case 410:
			talk(30416)
			click(assassinScript + "30416-05.htm")
		default:
			other = 410
			talk(30329)
			click(palusScript + "30329-05.htm")
			click(palusScript + "30329-06.htm")
		}
		if s.journal[other] != 1 {
			t.Fatal("parallel quest", other)
		}
		promote(30462, low+3)
		click(fmt.Sprintf("%s %d", darkScript, index))
		reconnect()
		if s.selected.ClassID != class || s.count(8869) != 15 || s.count(proof) != 0 {
			t.Fatal("promotion", class)
		}
		if s.journal[other] != 1 {
			t.Fatal("lost parallel quest")
		}
		must(s.process(ctx, packet{0x64}.ints(other)))
		reconnect()
		if s.pathState(other) != (fighterState{}) || s.count(8869) != 15 {
			t.Fatal("parallel cancellation")
		}
		visit(30290)
		click(darkScript)
		if s.page != p.darkMasters[30290]["30290-32.html"] {
			t.Fatal("already promoted")
		}
		t.Log("reconnected", q, class)
	}
}
