package interlude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchivePackPaths(t *testing.T) {
	dir := os.Getenv("TEST_ARCHIVE_PACK")
	if dir == "" {
		t.Skip("requires focused XML and converted CT0 reference fixtures")
	}
	for _, format := range []string{"xml", "json"} {
		t.Run(format, func(t *testing.T) {
			root := filepath.Join(dir, format)
			routes, err := loadTownRoutes(filepath.Join(root, "data"))
			if err != nil || len(routes) == 0 {
				t.Fatal("routes", len(routes), err)
			}
			d := &dwarfPack{managers: map[int32]map[string]string{31921: {}}, summons: map[int32]*npcData{}}
			if err := d.loadTombDoors(root, map[int32]bool{}); err != nil {
				t.Fatal(err)
			}
			const name = "Q00620_FourGoblets"
			pages := map[string]string{}
			files, err := filepath.Glob(filepath.Join(root, "data/scripts/quests", name, "*.htm"))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				body, err := pathHTML(f)
				if err != nil {
					t.Fatal(err)
				}
				pages[filepath.Base(f)] = body
			}
			p := gamePack{defs: itemDefs{}}
			if err := p.loadGoblets(root, d, pages, name); err != nil {
				t.Fatal(err)
			}
		})
	}
}
