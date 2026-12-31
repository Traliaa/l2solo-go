package interlude

import (
	"encoding/json"

	"os"
	"testing"
	"time"
)

func testRacialHunt(t *testing.T, g *Game) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string) { t.Helper(); _, err := g.db.ExecContext(ctx, query); must(err) }
	for _, name := range []string{"population", "racial_paths"} {
		b, e := os.ReadFile("../../scripts/world_one_" + name + ".sql")
		must(e)
		exec(string(b))
	}
	exec(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"8"}' WHERE server_id=1;
 SELECT public.ensure_world_one_starters(4,8);
 UPDATE interlude_characters SET pos_x=-71354,pos_y=258267,pos_z=-3104 FROM world_one_starters t WHERE t.actor=object_id;
 INSERT INTO interlude_bags(character_id) SELECT actor FROM world_one_starters;`)
	// A different race's valid profession must not admit a substituted character.
	exec(`BEGIN;
 UPDATE interlude_characters SET class_id=45 WHERE owner_name='w1_starter_5';
 DO $$ BEGIN IF EXISTS(SELECT FROM world_one_population_ready WHERE slot=5) THEN RAISE EXCEPTION 'cross-race promotion'; END IF; END $$;
 ROLLBACK;`)
	home := point{-71354, 258267, -3104}
	g.report.ElvenPaths = true
	g.report.DarkFighters = true
	g.report.OrcPaths = true
	g.report.Artisan = true
	g.report.ShamanScavenger = true
	g.report.FighterPaths = true
	g.pathPages = map[string]string{}
	g.orcPages = map[int32]map[string]string{414: {}, 418: {}}
	g.npcs = cells{}
	g.mobiles = nil
	link := func(cmd string) string { return "<a action=\"bypass " + cmd + "\">go</a>" }
	seq := int32(810000)
	spawn := func(id int32, where point) *npc {
		seq++
		d := &npcData{ID: id, Type: "Trainer", pages: map[int]string{0: link("Script")}}
		if id < 30000 {
			d.Type = "Monster"
			d.Level = 20
			d.Stats.HP.Value = 100
			d.Stats.Defence.Physical = 50
		}
		n := &npc{id: seq, point: where, data: d, hp: 1, maxHP: 1, respawn: time.Hour}
		if n.monster() {
			g.mobiles = append(g.mobiles, n)
		}
		g.npcs[cellID(where)] = append(g.npcs[cellID(where)], n)
		return n
	}
	for _, id := range []int32{0, 10} {
		c := g.classes[id]
		c.pAtk, c.pDef, c.pSpeed = 50, 50, 450
		g.classes[id] = c
	}
	for base, p := range firstPaths {
		c := g.classes[0]
		c.class = base
		c.points = []point{{home.x + base, home.y, home.z}}
		g.classes[base] = c
		c.class = p.class
		c.points = nil
		g.classes[p.class] = c
		for _, id := range []int32{base, p.class} {
			g.kits[id] = json.RawMessage("[]")
		}
		for _, id := range elvenItems[p.quest] {
			g.defs[id] = itemDef{category: 3, stackable: true, noSale: true, slot: -1}
		}
	}
	if os.Getenv("TEST_HUNT_TEN") == "1" {
		testTenHunts(t, g, home, spawn)
		return
	}
	for _, id := range []int32{30327, 30317, 30329, 30422, 30570, 30501, 30527, 30298} {
		spawn(id, home)
	}
	for id, total := range map[int32]int{20035: 20, 20782: 20, 20049: 13, 20038: 1, 20043: 5, 20320: 20, 27054: 2, 20389: 10, 20390: 2, 20017: 1} {
		for range total {
			spawn(id, home)
		}
	}
	g.kuruka = &npcData{ID: 27045, Type: "Monster", Level: 20}
	g.kuruka.Stats.HP.Value = 1
	g.kuruka.Stats.Defence.Physical = 50
	chain := func(pages map[string]string, id int32, script string, nums ...string) {
		for i, num := range nums {
			msg := "done"
			if i+1 < len(nums) {
				msg = link(script + artisanFile(id, nums[i+1]))
			}
			pages[artisanFile(id, num)] = msg
		}
	}
	chain(g.pathPages, 30327, elfKnightScript, "01", "05", "06")
	chain(g.pathPages, 30317, elfKnightScript, "01", "02")
	chain(g.pathPages, 30329, palusScript, "01", "05", "06")
	chain(g.pathPages, 30329, palusScript, "09", "10")
	chain(g.pathPages, 30422, palusScript, "01", "02")
	chain(g.pathPages, 30422, palusScript, "05", "06")
	chain(g.orcPages[414], 30570, raiderScript, "01", "05")
	chain(g.orcPages[414], 30570, raiderScript, "07", "07a")
	chain(g.orcPages[418], 30527, artisanScript, "01", "05", "06")
	chain(g.orcPages[418], 30527, artisanScript, "08", "08a")
	chain(g.orcPages[418], 30317, artisanScript, "01", "02", "03", "04")
	chain(g.orcPages[418], 30298, artisanScript, "01", "02", "03")
	chain(g.orcPages[418], 30298, artisanScript, "05", "06")
	chain(g.orcPages[418], 30317, artisanScript, "09", "10")
	const elf = "Script ElfHumanFighterChange1"
	spawn(30066, home).data.Type = "VillageMasterFighter"
	g.fighters[30066] = fighterMenu{fighterStep: fighterSteps[0], root: link(elf), pages: map[string]string{"30066-11.htm": link(elf + " 30066-12.htm"), "30066-12.htm": link(elf + " 19")}}
	spawn(30290, home).data.pages[0] = link(darkScript)
	g.darkMasters = map[int32]map[string]string{30290: {"": link(darkScript), "30290-01.html": link(darkScript + " 30290-02.html"), "30290-02.html": link(darkScript + " 0")}}
	spawn(30500, home).data.pages[0] = link(orcScript)
	g.orcMasters = map[int32]map[string]string{30500: {"30500-01.htm": link(orcScript + " 30500-02.htm"), "30500-02.htm": link(orcScript + " 45")}}
	spawn(30499, home).data.pages[0] = link(blacksmithScript)
	g.warehouseMasters = map[int32]map[string]string{30499: {"30499-01.htm": link(blacksmithScript + " 30499-02.htm"), "30499-02.htm": link(blacksmithScript + " 56")}}
	spawn(30037, home).data.Type = "VillageMasterPriest"
	for _, id := range []int32{30391, 30409, 30410, 30411, 30412, 30413, 20359, 27030, 27030, 20021} {
		spawn(id, home)
	}
	for i, lv := range []int32{1, 5, 10, 15} {
		for range 5 {
			at := home
			at.x += int32(i) * 1150
			n := spawn(20100+lv, at)
			n.data.Level = lv
			n.data.Reward.XP = 500
			n.hp, n.maxHP = 1, 1
			n.data.Reward.SP = 5
			n.respawn = 15 * time.Second
		}
	}
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { _ = conn.Close() }()
	w := worldTrio{g: g, conn: conn}
	must(w.refresh(ctx))
	defer func() { must(w.close()) }()
	if len(w.members) != 8 || !w.campus.racial {
		t.Fatal("population", len(w.members))
	}
	// Admission can reorder parties by spawn. Follow the persistent identity.
	starter := func(id int32) *huntingParty {
		for _, p := range w.parties {
			if len(p.members) == 1 && p.members[0].selected.ObjectID == id {
				return p
			}
		}
		t.Fatal("missing starter", id)
		return nil
	}
	var ids []int32
	for _, m := range w.members[3:] {
		ids = append(ids, m.selected.ObjectID)
	}
	for _, id := range ids {
		p := starter(id)
		s := p.members[0]
		if s.base().level != 1 || s.selected.Xp != 0 {
			t.Fatal("expected beginner")
		}
		now := time.Now()
		var stats huntWindow
		visited := map[point]bool{}
		restarted := false
		for i := 0; i < 120 && s.base().level < 20; i++ {
			now = now.Add(time.Second)
			must(p.pulse(now))
			stats.observe(p, now)
			visited[p.home] = true
			if !restarted && s.base().level >= 10 && s.base().level < 20 {
				old := s.selected
				must(w.close())
				// savePosition advances an in-flight walk before committing it.
				pos := position(old)
				must(w.refresh(ctx))
				p = starter(id)
				s = p.members[0]
				c := s.selected
				if c.ObjectID != old.ObjectID || c.Xp != old.Xp || c.Sp != old.Sp || c.ClassID != old.ClassID || position(c) != pos {
					t.Fatal("lost progress", s.user, old.Xp, c.Xp, old.Sp, c.Sp, pos, position(c))
				}
				restarted = true
				t.Log("mid-hunt restart", s.user, s.base().level, c.Xp, c.Sp)
			}
		}
		if !restarted || s.base().level != 20 || s.selected.Sp != 20 || len(visited) < 4 {
			for _, n := range w.campus.grounds[1] {
				t.Log("mob", n.id, n.hp, p.priority(n, now), n.location())
			}
			t.Log("state", s.health, s.base().hp, s.sitting, s.picking, len(s.visible), p.fieldLevel, p.focus != nil, s.inside, s.ready)
			t.Fatal("level", s.user, s.base().level, s.selected.Xp, s.selected.Sp, position(s.selected), p.home, len(visited), s.target, len(s.pending), len(s.move.path))
		}
		if stats.lost != 0 || stats.started < 4 || stats.started > stats.assigned || stats.immediate > stats.started {
			t.Fatal("hunt counters", stats)
		}
		t.Logf("hunt sample %s ticks=%d assigned=%d started=%d same_tick=%d lost=%d idle=%d", s.user, stats.ticks, stats.assigned, stats.started, stats.immediate, stats.lost, stats.waiting)
		t.Log("level 1 to 20", s.user, s.selected.Xp, s.selected.Sp, position(s.selected))
		base := s.selected.ClassID
		want := firstPaths[base].class
		if base == 10 {
			want = 11
		}
		s.pathDraw = func(int) int { return 0 }
		s.wizardRoll = func() int { return 0 }
		for i := 0; i < 600 && s.selected.ClassID == base; i++ {
			now = now.Add(500 * time.Millisecond)
			must(p.pulse(now))
		}
		if s.selected.ClassID != want || s.count(8869) != 15 {
			step := s.careerStep(&w.campus)
			t.Fatal("promotion", base, s.selected.ClassID, s.journal[firstPaths[base].quest], s.journal[404], step.npc, step.mobs, s.page, position(s.selected), s.target, len(s.pending), p.trip != nil)
		}
		t.Log("promotion", base, want)
		must(w.refresh(ctx))
	}
	must(w.close())
	must(w.refresh(ctx))
	if len(w.members) != 8 || w.members[3].base().level != 20 {
		t.Fatal("readmission")
	}
	for i, class := range []int32{11, 19, 32, 45, 56} {
		if s := w.members[i+3]; s.selected.ClassID != class || s.base().level != 20 || s.count(8869) != 15 {
			t.Fatal("class", i)
		}
	}
	if os.Getenv("TEST_TRIO_FIVE") == "1" {
		must(w.close())
		testFiveSecondPaths(t, &w, home, spawn)
		return
	}
	if os.Getenv("TEST_TRIO_SECOND") == "1" {
		start := w.members[3].selected.Xp
		must(w.close())
		testSecondHunt(t, g, start)
	}
}

func TestRacialObjectives(t *testing.T) {
	for _, paths := range []map[int32]firstPath{firstPaths, alternatives} {
		for base, p := range paths {
			completeFirstPath(t, base, p)
		}
	}
}

func completeFirstPath(t *testing.T, base int32, p firstPath) fighterState {
	t.Helper()
	ids := elvenItems[p.quest]
	var state fighterState
	count := func(id int32) int32 {
		for i, k := range ids {
			if k == id {
				return state.items[i]
			}
		}
		return 0
	}
	if starterFor(p.class) != base {
		t.Fatal("origin", p.class)
	}
	for cycle := 0; cycle < 100 && count(ids[len(ids)-1]) == 0; cycle++ {
		step := racialObjective(p.quest, state.stage, count)
		if len(step.mobs) > 0 {
			mob := step.mobs[0]
			if mob == 27045 {
				// Two deterministic goblin rolls produce a temporary leader.
				for range 2 {
					state, _ = state.advance(p.quest, pathEvent{20320, pathKill, 0}, base, 19)
				}
			}
			state, _ = state.advance(p.quest, pathEvent{mob, pathKill, 0}, base, 19)
		} else {
			for _, cmd := range step.commands {
				var page string
				state, page = state.advance(p.quest, pathEvent{step.npc, cmd, 0}, base, 19)
				if page == "" {
					t.Fatal("invalid dialogue", base, step.npc, cmd)
				}
			}
		}
	}
	if state.stage != 0 || count(ids[len(ids)-1]) != 1 {
		t.Fatal("missing proof", base, state)
	}
	return state
}
