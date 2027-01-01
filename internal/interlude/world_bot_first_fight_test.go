package interlude

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"l2solo"
	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

func TestWorldFirstQuestFight(t *testing.T) {
	raw := os.Getenv("TEST_QUEST_FIGHT_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL and CT0 XML")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("pgx", raw)
	must(err)
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname='public'").Scan(&count))
	if count != 0 {
		t.Fatal("nonempty database")
	}
	goose.SetBaseFS(l2solo.Assets)
	must(goose.SetDialect("postgres"))
	must(goose.Up(db, "migrations"))
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query); must(e) }
	exec("CREATE ROLE l2solo_game; CREATE ROLE l2solo_web;INSERT INTO game_servers(id,name,address,port,chronicle) VALUES (1,'Solo','127.0.0.1',7777,'interlude')")
	for _, name := range []string{"trio", "population"} {
		data, e := os.ReadFile("../../scripts/world_one_" + name + ".sql")
		must(e)
		exec(string(data))
	}
	exec(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"11"}' WHERE server_id=1; SELECT ensure_world_one_starters(4,11)`)
	for _, tc := range []struct{ slot, q, stage, id, item, qty, next int32 }{
		{10, 407, 2, 20053, 1208, 4, 30337},
		{4, 404, 2, 20359, 1281, 1, 30411},
		{11, 411, 3, 20369, 1248, 10, 30382},
	} {
		t.Run(fmt.Sprint(tc.q), func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx := t.Context()
			c := &character{PosX: -71354, PosY: 258267, PosZ: -3104}
			must(db.QueryRowContext(ctx, `SELECT r.username,r.actor,r.name,c.class_id,c.xp FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE r.slot=$1`, tc.slot).Scan(&c.OwnerName, &c.ObjectID, &c.Name, &c.ClassID, &c.Xp))
			if c.Xp != 0 {
				t.Fatal("expected beginner")
			}
			g := &Game{autoLoot: true, db: db, q: storage.New(db), reference: midnight(time.Now())}
			g.server.ID = 1
			root := os.Getenv("TEST_QUEST_PACK")
			xp, err := loadExperience(root)
			must(err)
			if xp == nil {
				t.Fatal("missing experience table")
			}
			g.experience = xp
			g.geo, err = parseRegion(flatMap(-3104))
			must(err)
			g.classes = fixtureRoster()
			g.mods = &statMods{}
			g.kits = map[int32]json.RawMessage{c.ClassID: json.RawMessage("[]")}
			g.defs = itemDefs{}
			for id := int32(1200); id <= 1310; id++ {
				g.defs[id] = itemDef{category: 3, slot: -1, noSale: true, stackable: true}
			}
			g.pathPages, g.wizardPages = map[string]string{}, map[string]string{}
			g.report.ElvenPaths, g.report.DarkFighters, g.report.WizardQuest = true, true, true
			g.classes[22] = template{class: 22}
			g.classes[35] = template{class: 35}
			cls := g.classes[0]
			cls.class = c.ClassID
			cls.hp, cls.mp, cls.reach, cls.pAtk, cls.pSpeed, cls.mods, cls.curve = 100, 100, 80, 50, 450, g.mods, xp
			cls.gains = map[int]levelGain{}
			for i := 1; i <= 30; i++ {
				cls.gains[i] = levelGain{Level: i, HP: 100, MP: 100}
			}
			g.classes[c.ClassID] = cls
			s := &play{inside: true, worldBot: true, game: g, ctx: ctx, selected: c, user: c.OwnerName, chars: []character{*c}, visible: map[int32]*npc{}, stream: &stream{Conn: &packetSink{}}}
			s.enter()
			defer s.leave()
			must(s.loadBags(ctx))
			var xml struct {
				NPCs []npcData `xml:"npc"`
			}
			start := tc.id / 100 * 100
			must(readDataXML(filepath.Join(root, "data", "stats", "npcs", fmt.Sprintf("%d-%d.xml", start, start+99)), &xml))
			var data *npcData
			for i := range xml.NPCs {
				if xml.NPCs[i].ID == tc.id {
					data = &xml.NPCs[i]
					break
				}
			}
			if data == nil || data.Reward.XP == 0 {
				t.Fatal("missing NPC")
			}
			// Use a short-lived target like testRacialHunt. Only the identity,
			// level and reward come from the NPC archive, not combat stats.
			n := lessonMob(s, 810777, 0, 16)
			n.data.ID, n.data.Level, n.data.Reward = data.ID, data.Level, data.Reward
			n.hp, n.maxHP = 1, 1
			n.respawn = time.Second
			g.npcs = cells{cellID(n.point): {n}}
			g.mobiles = []*npc{n}
			now := time.Now()
			for i := 0; s.base().level < 19 && i < 12000 && s.health > 0; i++ {
				now = now.Add(2 * time.Second)
				n.health(now, 0)
				must(s.engageMob(n, now))
				must(s.tick(now.Add(time.Second)))
			}
			if s.base().level != 19 {
				t.Fatal("training", s.base().level, c.Xp, n.hp, s.auto != nil, s.health)
			}
			t.Log("trained", c.ClassID, c.Xp)
			must(s.action(packet{0x37}.short(0), now.Add(time.Second)))
			now = now.Add(3 * time.Second)
			must(s.tick(now))
			event := func(id int32, cmd string) { t.Helper(); must(s.fighterEvent(tc.q, pathEvent{npc: id, cmd: cmd}, nil)) }
			rolls := 0
			switch tc.q {
			case 407:
				event(30328, elfScoutScript+"30328-05.htm")
				event(30337, elfScoutScript+"30337-03.htm")
			case 411:
				event(30416, assassinScript+"30416-05.htm")
				event(30419, assassinScript+"30419-05.htm")
				event(30382, assassinScript+"30382-03.htm")
			case 404:
				must(s.applyWizard(q404.Event{Kind: q404.Confirm, NPC: 30391}))
				must(s.applyWizard(q404.Event{Kind: q404.Talk, NPC: 30411}))
				s.wizardRoll = func() int { rolls++; return 9 - rolls }
			}
			if s.journal[tc.q] != tc.stage {
				t.Fatal("stage", s.journal[tc.q])
			}
			next := &npc{id: 810778, point: n.point, data: &npcData{ID: tc.next, Type: "Trainer"}}
			m := &courseMap{racial: true, populationSecond: true, extended: true, byID: map[int32][]*npc{tc.id: {n}, tc.next: {next}}}
			p := huntingParty{members: []*play{s}, campus: m, home: position(c)}
			now = now.Add(time.Minute)
			n.health(now, 0)
			p.trip = p.chooseCourse(now)
			if p.trip == nil || p.trip.target != n {
				t.Fatal("target", s.careerStep(m).mobs, s.auto != nil, s.partyIdle(), s.closingOn != nil, s.health, len(s.pending), n.health(now, 0), s.visible[n.id] == n)
			}
			retried := false
			for i := 0; i < 600 && s.journal[tc.q] == tc.stage; i++ {
				now = now.Add(time.Second)
				n.health(now, 0)
				// Q404 must retry after the failed roll. Q407 and Q411
				// must keep hunting after the first item.
				incomplete := tc.q == 404 && rolls == 1 && s.count(tc.item) == 0 || tc.q != 404 && s.count(tc.item) == 1
				must(p.pulse(now))
				if incomplete && p.trip != nil && p.trip.target == n && s.auto == n {
					retried = true
				}
			}
			if !retried {
				t.Fatal("did not retry incomplete objective")
			}
			if s.journal[tc.q] != tc.stage+1 || tc.q == 404 && rolls != 2 {
				t.Fatal("quest stall", s.journal[tc.q], s.count(tc.item), rolls, n.hp, s.health)
			}
			must(s.loadBags(ctx))
			var stage int32
			must(db.QueryRowContext(ctx, "SELECT stage FROM interlude_quests WHERE character_id=$1 AND quest_id=$2", c.ObjectID, tc.q).Scan(&stage))
			if stage != tc.stage+1 {
				t.Fatal("stored stage", stage)
			}
			for i := int32(0); i < tc.qty; i++ {
				id, qty := tc.item, tc.qty
				if tc.q == 407 {
					id += i
					qty = 1
				}
				if s.count(id) != qty {
					t.Fatal("stored quantity", id, s.count(id), qty)
				}
			}
			t.Log("stored", stage, tc.item, tc.qty, "rolls", rolls)
			// A delayed decision may see a respawn instead of a corpse.
			now = now.Add(30 * time.Second)
			if n.health(now, 0) <= 0 {
				t.Fatal("expected respawn")
			}
			must(p.pulse(now))
			if p.trip == nil || p.trip.back || p.trip.target != next || s.auto == n || s.closingOn == n || len(s.pending) != 0 {
				t.Fatal("did not switch to the next NPC after respawn", s.careerStep(m).npc)
			}
		})
	}
}
