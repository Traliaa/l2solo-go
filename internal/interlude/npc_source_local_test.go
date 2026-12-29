//go:build localdev

package interlude

import (
	"database/sql"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

func TestLocalNPCSelection(t *testing.T) {
	t.Setenv("CT0_LOCAL_NPC_JSON", "")
	if read, n, err := localNPCSource(); read != nil || n != 0 || err != nil {
		t.Fatal("XML default changed")
	}
	path := filepath.Join(t.TempDir(), "npc.json")
	t.Setenv("CT0_LOCAL_NPC_JSON", path)
	if _, _, err := localNPCSource(); err == nil {
		t.Fatal("missing snapshot ignored")
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := localNPCSource(); err == nil {
		t.Fatal("corrupt snapshot ignored")
	}
}

func TestLocalNPCBatches(t *testing.T) {
	root, path := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_NPC_JSON")
	if root == "" || path == "" {
		t.Skip("requires private CT0 pack and NPC JSON")
	}
	t.Setenv("CT0_LOCAL_NPC_JSON", path)
	read, n, err := localNPCSource()
	if err != nil || n != gamedata.NPCCount {
		t.Fatal(n, err)
	}
	// A deliberately different local XML label proves that JSON wins.
	fixture := filepath.Join(t.TempDir(), "one.xml")
	if err = os.WriteFile(fixture, []byte(`<list><npc id="35060" name="synthetic" level="1" type="Monster"/></list>`), 0600); err != nil {
		t.Fatal(err)
	}
	sample, err := read(fixture)
	if err != nil || len(sample) != 1 || sample[0].Name == "synthetic" || sample[0].Level != 75 || sample[0].Type != "Folk" {
		t.Fatal("JSON core not applied", err)
	}
	files, err := filepath.Glob(filepath.Join(root, "data", "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	total, matched := 0, 0
	for _, f := range files {
		rows, err := read(f)
		if err != nil {
			t.Fatal(err)
		}
		old, err := readXMLNPCBatch(f)
		if err == nil {
			if !reflect.DeepEqual(old, rows) {
				t.Fatalf("batch changed: %s", f)
			}
			matched++
		} else if filepath.Base(f) != "35000-35099.xml" {
			t.Fatal(err)
		}
		for _, d := range rows {
			total++
			if d.ID == 35060 {
				packet := (&npc{data: d}).info(nil)
				if d.fractionalWalk != 36.48 || binary.LittleEndian.Uint32(packet[45:49]) != 36 || d.Stats.Run.Speed != 195 {
					t.Fatal("35060 ground speeds")
				}
			}
		}
	}
	if total != n || matched != 81 {
		t.Fatal(total, matched)
	}
	t.Logf("%d definitions, %d unchanged batches", total, matched)
}

func TestLocalNPCListeners(t *testing.T) {
	root, path, dsn := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_NPC_JSON"), os.Getenv("TEST_LOCAL_GAME_DB")
	if root == "" || path == "" || dsn == "" {
		t.Skip("requires private data and temporary PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t.Setenv("CT0_LOCAL_NPC_JSON", path)
	index, err := gamedata.LocalNPCs()
	if err != nil || index[35060].Stats.Walk.Speed != 36.48 {
		t.Fatal("bad NPC snapshot", err)
	}
	if _, e := ListenGame(t.Context(), "192.0.2.1:7777", db, storage.InterludeServersRow{}, "", root); e == nil || e.Error() != "local NPC JSON requires a loopback game address" {
		t.Fatal("non-loopback guard", e)
	}
	for _, snapshot := range []string{"", path} {
		t.Setenv("CT0_LOCAL_NPC_JSON", snapshot)
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		addr := ln.Addr().(*net.TCPAddr)
		if e = ln.Close(); e != nil {
			t.Fatal(e)
		}
		row := storage.InterludeServersRow{ID: 7, Port: int32(addr.Port)}
		game, e := ListenGame(t.Context(), addr.String(), db, row, "", root)
		if e != nil {
			t.Fatal(e)
		}
		atlas := game.Atlas()
		game.Close()
		if (snapshot == "") != (game.report.JSONNPCs == 0) || len(atlas.Actors) == 0 || len(atlas.Actors) != game.report.NPCs {
			t.Fatal(game.report)
		}
		for _, a := range atlas.Actors {
			n, ok := index[a.Template]
			if !ok || n.Name != a.Name || n.Type != a.Role || n.Level != a.Level {
				t.Fatalf("Observer mismatch %d", a.Template)
			}
		}
		t.Logf("JSON definitions %d, atlas actors %d, monsters %d", game.report.JSONNPCs, len(atlas.Actors), game.report.Monsters)
	}
}
