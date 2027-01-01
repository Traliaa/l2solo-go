package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func firstSaveMenus(g *Game) {
	link := func(cmd string) string { return `<a action="bypass ` + cmd + `">go</a>` }
	g.humanMasters = map[int32]map[int]string{}
	for _, id := range []int32{30037, 30070, 30289} {
		g.humanMasters[id] = map[int]string{
			0: link(levianScript),
			1: link(fmt.Sprintf("%s %d-02.htm", levianScript, id)) + link(fmt.Sprintf("%s %d-05.htm", levianScript, id)),
			2: link(levianScript + " 11"), 5: link(levianScript + " 15"),
			19: "not eligible", 20: "wizard", 24: "cleric",
		}
	}
	g.levian = g.humanMasters[30037]
	g.report.WizardQuest, g.report.ClericQuest = true, true
	for _, id := range []int32{11, 15} {
		f := g.classes[10]
		f.class = id
		g.classes[id] = f
	}
}

func TestFirstMysticChange(t *testing.T) {
	s := wizardSession(t)
	firstSaveMenus(s.game)
	m := courseMap{byID: map[int32][]*npc{}}
	for _, id := range []int32{30070, 30289, 30037} {
		n := testNPC404(s, id, "Script")
		n.data.Type = "VillageMasterPriest"
		n.point.x = int32(len(m.byID)+1) * 40
		m.byID[id] = []*npc{n}
	}
	check := func(class, id int32, file, final string) {
		t.Helper()
		step := m.firstMysticChange(s, class)
		if step.npc != id || !slices.Equal(step.commands, []string{levianScript, levianScript + " " + file, levianScript + " " + final}) {
			t.Fatalf("class %d expected %d, got %d %v", class, id, step.npc, step.commands)
		}
	}
	check(11, 30070, "30070-02.htm", "11")
	check(15, 30070, "30070-05.htm", "15")
	m.byID[30070][0].data.Type = "Trainer"
	check(11, 30289, "30289-02.htm", "11")
	s.game.humanMasters[30289][1] = s.game.levian[1]
	check(11, 30037, "30037-02.htm", "11")
	delete(m.byID, 30037)
	if step := m.firstMysticChange(s, 11); step.npc != 0 {
		t.Fatal("unusable menu", step)
	}
}

// Use the original slot 4 after its field hunt. Visiting an alternate
// master's menu manually must not bypass either transfer requirement.
func TestBotFirstSavePostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_FIRST_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL after ROSTER")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("pgx", raw)
	must(err)
	defer func() { must(db.Close()) }()
	var id trioID
	var site point
	must(db.QueryRowContext(ctx, `SELECT r.username,r.actor,r.name,r.first_class,c.pos_x,c.pos_y,c.pos_z
 FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE r.slot=4`).Scan(&id.user, &id.id, &id.name, &id.class, &site.x, &site.y, &site.z))
	if id.user != "w1_starter_4" || id.class != 10 {
		t.Fatal("requires ordinary Human Mystic")
	}
	terrain := flatMap(-3570)
	copy(terrain[len(terrain)/2:], flatMap(-3104))
	geo, err := parseRegion(terrain)
	must(err)
	site.x += 40
	n := &npc{id: 810044, point: site, hp: 100, maxHP: 100, data: &npcData{ID: 30070, Type: "VillageMasterPriest"}}
	for attempt := range 2 {
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, reference: midnight(time.Now())}
		g.server.ID = 1
		g.geo = geo
		g.mods = &statMods{}
		g.classes = fixtureRoster()
		for _, class := range []int32{0, 10} {
			f := g.classes[class]
			f.hp, f.mp, f.mods = 100, 100, g.mods
			if class == 10 {
				f.points = []point{{-90875, 248162, -3570}}
			}
			g.classes[class] = f
		}
		firstSaveMenus(g)
		g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 10: json.RawMessage("[]")}
		g.defs = itemDefs{57: {slot: -1, stackable: true}, 6101: {slot: 6, kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}}
		g.npcs = cells{cellID(site): {n}}
		conn, err := db.Conn(ctx)
		must(err)
		w := worldTrio{g: g, conn: conn}
		must(w.refresh(ctx))
		w.campus.index(g)
		if len(w.members) != 4 || w.members[3].selected.ObjectID != id.id {
			t.Fatal("missing starter")
		}
		s := w.members[3]
		if !s.ownsCharacter() || s.qaPilot || s.base().level != 1 || s.selected.Xp != 50 || s.selected.Sp != 5 || s.selected.ClassID != 10 || s.journal[404] != 0 || s.count(1292) != 0 || s.count(8869) != 0 || s.careerStep(&w.campus).npc != 0 {
			t.Fatal("unexpected admission or progression", attempt)
		}
		if attempt == 0 {
			must(s.syncNPCs())
			step := w.campus.firstMysticChange(s, 11)
			if step.npc != 30070 {
				t.Fatal(step)
			}
			must(s.visitCourse(n, step, time.Now()))
			if s.pageSource != n || s.page != "not eligible" {
				t.Fatalf("missing rejection: %q, visible=%t, sight=%t, target=%d, from=%v to=%v", s.page, s.visible[n.id] == n, geo.canSeeTarget(position(s.selected), n.location()), s.target, position(s.selected), n.location())
			}
		}
		must(w.close())
		must(conn.Close())
	}
	t.Log("30070 refused level 1, reentered as Human Mystic with XP=50 SP=5 and no transfer reward")
}
