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
	"l2solo/internal/storage"
)

func TestOrdinaryObjectiveFight(t *testing.T) {
	raw := os.Getenv("TEST_OBJECTIVE_DB")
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
	exec(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"6"}' WHERE server_id=1; SELECT ensure_world_one_starters(4,6)`)
	for _, tc := range []struct{ slot, q int32 }{{6, 410}, {5, 406}} {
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
			g.pathPages = map[string]string{}
			g.report.ElvenPaths, g.report.DarkFighters = true, true
			g.classes[19] = template{class: 19}
			g.classes[32] = template{class: 32}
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
			trainFirstTransfer(t, s, filepath.Join(root, "data"))
			s.visible = map[int32]*npc{}
			g.npcs = cells{}
			campus := &courseMap{racial: true, populationSecond: true, extended: true, byID: map[int32][]*npc{}}
			spawn := func(id int32, offset int32) *npc {
				t.Helper()
				n := lessonMob(s, 820000+id, 0, offset)
				start := id / 100 * 100
				var doc struct {
					NPCs []npcData `xml:"npc"`
				}
				must(readDataXML(filepath.Join(root, "data", "stats", "npcs", fmt.Sprintf("%d-%d.xml", start, start+99)), &doc))
				for i := range doc.NPCs {
					if d := &doc.NPCs[i]; d.ID == id {
						n.data.ID, n.data.Level, n.data.Reward = d.ID, d.Level, d.Reward
						break
					}
				}
				if n.data.ID != id || n.data.Reward.XP == 0 {
					t.Fatal("missing mob", id)
				}
				n.hp, n.maxHP, n.respawn = 1, 1, time.Second
				g.mobiles = append(g.mobiles, n)
				g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
				campus.byID[id] = []*npc{n}
				return n
			}
			talk := func(id int32, cmd string) { t.Helper(); must(s.fighterEvent(tc.q, pathEvent{npc: id, cmd: cmd}, nil)) }
			now := s.ready.Add(time.Minute)
			p := huntingParty{members: []*play{s}, campus: campus, home: position(c)}
			fight := func(stage, id, item, qty, next int32) {
				t.Helper()
				if s.journal[tc.q] != stage || s.count(item) != 0 {
					t.Fatal("entry", s.journal[tc.q], s.count(item))
				}
				n := campus.byID[id][0]
				// Keep the same trip across the two stage-four objectives.
				// A fresh choice here would hide a stale target after 1241.
				if item != 1242 {
					p.trip = p.chooseCourse(now)
				}
				if p.trip == nil || p.trip.target != n || !p.trip.profession {
					t.Fatal("objective", id, s.careerStep(campus).mobs)
				}
				kills := 0
				for i := 0; i < 1200 && s.count(item) < qty; i++ {
					now = now.Add(time.Second)
					must(p.pulse(now))
					if len(s.pathKills) == 0 {
						continue
					}
					if len(s.pathKills) != 1 || s.pathKills[0].mob != id || s.pathKills[0].due.Sub(now) != 2500*time.Millisecond {
						t.Fatal("kill receipt", id)
					}
					kills++
					before := s.count(item)
					due := s.pathKills[0].due
					// The mob is alive again before Attackable's deferred credit arrives.
					if n.health(due.Add(-time.Millisecond), 0) <= 0 {
						t.Fatal("missing respawn")
					}
					must(p.pulse(due.Add(-time.Millisecond)))
					if s.count(item) != before || len(s.pathKills) != 1 || s.auto != nil || len(s.pending) != 0 {
						t.Fatal("premature credit or extra attack", id)
					}
					now = due
					must(p.pulse(now))
					if len(s.pathKills) != 0 || s.count(item) < before || s.count(item) > before+1 {
						t.Fatal("incorrect credit", id)
					}
				}
				must(s.loadBags(ctx))
				var saved int32
				must(db.QueryRowContext(ctx, "SELECT stage FROM interlude_quests WHERE character_id=$1 AND quest_id=$2", c.ObjectID, tc.q).Scan(&saved))
				want := stage + 1
				if item == 1241 {
					want = stage
				}
				if s.journal[tc.q] != want || saved != want || s.count(item) != qty {
					t.Fatal("stored", tc.q, id, saved, s.count(item))
				}
				t.Log("credited", tc.q, id, kills, item, s.count(item), saved)
				if p.trip == nil || p.trip.target != campus.byID[next][0] || p.trip.back || s.auto != nil || s.closingOn != nil || len(s.pending) != 0 {
					t.Fatal("still attacking after threshold", id, "want", next, "auto", s.auto == n, "pending", len(s.pending))
				}
			}
			trainer := func(id int32) {
				campus.byID[id] = []*npc{{id: 820000 + id, data: &npcData{ID: id, Type: "Trainer"}, point: position(c)}}
			}
			if tc.q == 410 {
				spawn(20049, 16)
				spawn(20038, 20)
				spawn(20043, 25)
				trainer(30329)
				trainer(30422)
				talk(30329, palusScript+"30329-06.htm")
				fight(1, 20049, 1238, 13, 30329)
				talk(30329, palusScript+"30329-10.htm")
				talk(30422, palusScript+"30422-02.htm")
				fight(4, 20038, 1241, 1, 20043)
				fight(4, 20043, 1242, 5, 30422)
			} else {
				spawn(20035, 16)
				spawn(20782, 20)
				trainer(30327)
				trainer(30317)
				talk(30327, elfKnightScript+"30327-06.htm")
				fight(1, 20035, 1205, 20, 30327)
				talk(30327, "Script")
				talk(30317, elfKnightScript+"30317-02.htm")
				fight(4, 20782, 1206, 20, 30317)
			}
		})
	}
}
