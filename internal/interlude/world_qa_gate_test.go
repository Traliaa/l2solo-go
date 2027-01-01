package interlude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func qaOriginalGate(t *testing.T, s *play, id int32, file string, at point) *npc {
	t.Helper()
	dir := os.Getenv("QA_CRUMA_DATA")
	if dir == "" {
		t.Skip("requires original teleporter data")
	}
	var doc struct {
		Rows []struct {
			ID    int32 `xml:"id,attr"`
			Lists []struct {
				Type string        `xml:"type,attr"`
				Dest []destination `xml:"location"`
			} `xml:"teleport"`
		} `xml:"npc"`
	}
	if err := readDataXML(filepath.Join(dir, "teleporters", "town", file+".xml"), &doc); err != nil {
		t.Fatal(err)
	}
	if s.game.gates == nil {
		s.game.gates = map[int32][]destination{}
	}
	for _, row := range doc.Rows {
		if row.ID == id {
			for _, list := range row.Lists {
				if list.Type == "NORMAL" {
					s.game.gates[id] = list.Dest
				}
			}
		}
	}
	html, err := os.ReadFile(filepath.Join(dir, "html", "teleporter", "teleports.htm"))
	if err != nil {
		t.Fatal(err)
	}
	s.game.gateHTML = string(html)
	n := &npc{id: id + 100000, point: at, data: &npcData{Type: "Teleporter", ID: id}}
	if err := n.data.loadPages(dir); err != nil {
		t.Fatal(err)
	}
	if !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
		t.Fatal("missing gate menu", id)
	}
	return n
}

func qaGateTerrain(t *testing.T, tiles ...[2]int32) *region {
	t.Helper()
	dir := os.Getenv("QA_CRUMA_GEO")
	if dir == "" {
		t.Skip("requires original geodata")
	}
	r := &region{tiles: map[[2]int32]*region{}}
	for _, k := range tiles {
		tile, err := loadTile(filepath.Join(dir, fmt.Sprintf("%d_%d.l2j", k[0], k[1])))
		if err != nil {
			t.Fatal(err)
		}
		r.tiles[k] = tile
	}
	return r
}

func qaGateWallet(t *testing.T, s *play, money int32) {
	t.Helper()
	db := qaCartDB(t)
	s.game.db, s.game.q, s.game.kits = db, storage.New(db), map[int32]json.RawMessage{}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,pos_x integer,pos_y integer,pos_z integer,heading integer,qa_dion_leg smallint DEFAULT 0,qa_dion_until_ms bigint DEFAULT 0)")
	exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL,equipped_slot integer NOT NULL,enchant_level integer NOT NULL,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000)")
	c := s.selected
	exec("INSERT INTO interlude_characters VALUES (1,$1,$2,$3,$4,0)", s.user, c.PosX, c.PosY, c.PosZ)
	if money > 0 {
		exec("INSERT INTO interlude_items VALUES (1,1,57,$1,-1,0)", money)
	}
	if err := s.loadBags(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestCT0TrishaFare(t *testing.T) {
	geo := qaGateTerrain(t, [2]int32{20, 21}, [2]int32{20, 22})
	tue := time.Date(2026, 12, 29, 23, 59, 59, 0, time.UTC)
	wed := tue.Add(time.Second)
	for _, tc := range []struct {
		name                string
		level, money, spent int32
		offer, pay          time.Time
		move                bool
	}{
		{"free", 40, 0, 0, tue, wed, true},
		{"short", 41, 2299, 0, wed, wed, false},
		{"last coin", 41, 2300, 2300, wed, wed, true},
		{"discount", 41, 1200, 1150, wed, tue, true},
		{"expired", 41, 1200, 0, tue, wed, false},
		{"reprice", 41, 2400, 2300, tue, wed, true},
		{"rollback", 41, 2400, 0, tue, wed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := qaMidHunter(t, qaPaths[4])
			s.selected.ClassID, s.selected.Xp = 57, int64(tc.level)*100
			s.game.geo = geo
			from := point{15631, 142885, -2704}
			n := qaOriginalGate(t, s, 30059, "30059", from)
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
			s.visible = map[int32]*npc{n.id: n}
			s.target = n.id
			qaGateWallet(t, s, tc.money)
			d := s.game.gates[30059][9]
			if d.Fee != 2300 || (point{d.X, d.Y, d.Z}) != (point{17225, 114173, -3440}) || d.normalCost(40, true, wed) != 2300 {
				t.Fatal(d)
			}
			s.writes.at = tc.offer
			if err := s.gateMenu(n); err != nil {
				t.Fatal(err)
			}
			marker := ">" + d.Name
			if fee := d.cost(tc.level, tc.offer); fee > 0 {
				marker += fmt.Sprintf(" - %d Adena", fee)
			}
			if !strings.Contains(s.page, marker+"</a>") {
				t.Fatal("incorrect quote")
			}
			s.writes.at = tc.pay
			if tc.name == "rollback" {
				if _, err := s.game.db.ExecContext(t.Context(), "CREATE FUNCTION pg_temp.refuse_move() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END'; CREATE TRIGGER reject BEFORE UPDATE ON interlude_characters FOR EACH ROW EXECUTE FUNCTION pg_temp.refuse_move()"); err != nil {
					t.Fatal(err)
				}
			}
			check := func() {
				t.Helper()
				if err := s.travel(n, 9); err != nil {
					t.Fatal(err)
				}
				var saved point
				if err := s.game.db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z FROM interlude_characters").Scan(&saved.x, &saved.y, &saved.z); err != nil {
					t.Fatal(err)
				}
				if err := s.loadBags(t.Context()); err != nil {
					t.Fatal(err)
				}
				if saved != position(s.selected) || s.count(57) != tc.money-tc.spent || tc.move && distance3(saved, point{d.X, d.Y, d.Z}) > 80 || !tc.move && saved != from {
					t.Fatal(saved, s.count(57))
				}
			}
			check()
			if tc.move {
				check()
			}
		})
	}
}
