package interlude

import (
	"encoding/json"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"testing"
)

func TestCT0CrumaPack(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		f := filepath.Join(root, path)
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("scripts/ai/areas/CrumaTower/30483.html", `<a action="bypass -h Script CrumaTower ENTER">`)
	write("scripts/ai/areas/CrumaTower/30483-1.html", "<html/>")
	write("html/teleporter/30484.htm", `<a action="bypass -h npc_%objectId%_teleport OTHER 0">`)
	load := func(id int32, kind string) *npcData {
		d := &npcData{Type: kind, ID: id}
		if err := d.loadPages(root); err != nil {
			t.Fatal(err)
		}
		return d
	}
	if !load(30483, "Folk").cruma || load(30483, "Merchant").cruma || load(30484, "Teleporter").cruma {
		t.Fatal("missing or wrong service")
	}
	for _, extra := range []string{"", ` feeCount="1"`, ` minLevel="1"`} {
		write("teleporters/others/30484.xml", `<list><npc id="30484"><teleport type="OTHER"><location x="17253" y="114232" z="-3440"`+extra+`/></teleport></npc></list>`)
		if load(30484, "Teleporter").cruma != (extra == "") {
			t.Fatal("bad exit", extra)
		}
	}
}

func TestCT0CrumaReturn(t *testing.T) {
	root, geo := os.Getenv("QA_CRUMA_DATA"), os.Getenv("QA_CRUMA_GEO")
	if root == "" || geo == "" {
		t.Skip("requires original Cruma pages, XML and 20_21.l2j")
	}
	db := qaCartDB(t)
	s := qaMidHunter(t, qaPaths[4])
	s.selected.ClassID, s.selected.Xp = 57, 4100
	g := s.game
	g.db, g.q, g.kits = db, storage.New(db), map[int32]json.RawMessage{}
	tile, e := loadTile(filepath.Join(geo, "20_21.l2j"))
	if e != nil {
		t.Fatal(e)
	}
	g.geo = &region{tiles: map[[2]int32]*region{{20, 21}: tile}}
	a := &npc{id: 71, point: point{17296, 114176, -3439}, data: &npcData{ID: 30483, Type: "Folk"}}
	b := &npc{id: 72, point: point{17725, 113906, -11671}, data: &npcData{ID: 30484, Type: "Teleporter"}}
	for _, n := range []*npc{a, b} {
		if err := n.data.loadPages(root); err != nil || !n.data.cruma {
			t.Fatal(n.id, err)
		}
	}
	s.visible = map[int32]*npc{a.id: a, b.id: b}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.ExecContext(t.Context(), q, args...); must(err) }
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,pos_x integer,pos_y integer,pos_z integer,heading integer,qa_dion_leg smallint DEFAULT 0,qa_dion_until_ms bigint DEFAULT 0)")
	exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL,equipped_slot integer NOT NULL,enchant_level integer NOT NULL,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000)")
	exec("INSERT INTO interlude_items VALUES (1,1,57,123,-1,0)")
	open := func(n *npc) { t.Helper(); s.target = n.id; must(s.showPage(n, n.data.pages[0])) }
	check := func(want point) {
		t.Helper()
		var got point
		must(db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=1").Scan(&got.x, &got.y, &got.z))
		if got != want || got != position(s.selected) || s.count(57) != 123 {
			t.Fatal(got, want, s.count(57))
		}
	}
	open(a)
	g.npcs = cells{cellID(b.point): {b}}
	if !s.crumaReturnAvailable() {
		t.Fatal("unreachable Ponti")
	}
	must(s.crumaTravel(crumaEnter)) // no character row to update
	if position(s.selected) != a.point || s.target != a.id {
		t.Fatal("moved on failed save")
	}
	exec("INSERT INTO interlude_characters VALUES (1,$1,$2,$3,$4,0)", s.user, a.x, a.y, a.z)
	must(s.loadBags(t.Context()))
	g.npcs = nil
	must(s.crumaTravel(crumaEnter))
	check(a.point)
	g.npcs = cells{cellID(b.point): {b}}
	s.pageSource = b
	must(s.crumaTravel(crumaEnter))
	check(a.point)
	open(a)
	s.selected.PosX += 251
	must(s.crumaTravel(crumaEnter))
	s.selected.PosX -= 251
	check(a.point)
	tpl := g.classes[57]
	tpl.curve = &experienceData{Max: 57, ToLevel: make([]int64, 57)}
	for i := 2; i <= 56; i++ {
		tpl.curve.ToLevel[i] = int64(i) * 100
		tpl.gains[i] = levelGain{Level: i, HP: 100, MP: 100}
	}
	g.classes[57] = tpl
	s.selected.Xp = 5600
	must(s.crumaTravel(crumaEnter))
	if s.page != a.data.pages[1] {
		t.Fatal("expected original refusal page")
	}
	check(a.point)
	s.selected.Xp = 5500
	must(s.crumaTravel(crumaEnter))
	check(a.point)
	open(a)
	must(s.crumaTravel(crumaEnter))
	at := position(s.selected)
	if distance3(at, crumaLandings[0]) > 80 && distance3(at, crumaLandings[1]) > 80 {
		t.Fatal("landing", at)
	}
	check(at)
	must(s.crumaTravel(crumaEnter))
	check(at)
	open(b)
	must(s.crumaTravel("npc_72_teleport OTHER 1"))
	check(at)
	must(s.crumaTravel("npc_72_teleport OTHER 0"))
	out := position(s.selected)
	if distance3(out, crumaOutside) > 80 {
		t.Fatal("exit", out)
	}
	check(out)
	must(s.crumaTravel("npc_72_teleport OTHER 0"))
	check(out)
}
