package interlude

import (
	"os"
	"path/filepath"
	"testing"
)

// Use the archived parentClassId, not the planner table, as the oracle.
// This verifies admission and intended branches, not earned promotions.
func TestNormalParentsCT0(t *testing.T) {
	root := os.Getenv("QA_TUTORIAL_DATA")
	if root == "" {
		t.Skip("requires archived CT0 class templates and skill trees")
	}
	classes, err := loadRoster(root, 81)
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) != 9 {
		t.Fatal("starting templates", len(classes))
	}
	g := &Game{}
	g.server.ID = 1
	g.classes = classes
	w := worldTrio{g: g}
	w.campus.racial, w.campus.extended, w.campus.normalPaths = true, true, true
	players := filepath.Join(root, "data", "stats", "players")
	parents := map[int32]int32{}
	for _, tier := range []struct {
		name  string
		count int
	}{{"1stClass", 18}, {"2ndClass", 31}} {
		files, err := filepath.Glob(filepath.Join(players, "skillTrees", tier.name, "*.xml"))
		if err != nil || len(files) != tier.count {
			t.Fatal(tier.name, len(files), err)
		}
		for _, path := range files {
			var tree struct {
				Rows []struct {
					Class  *int32 `xml:"classId,attr"`
					Parent *int32 `xml:"parentClassId,attr"`
				} `xml:"skillTree"`
			}
			if err := readDataXML(path, &tree); err != nil || len(tree.Rows) != 1 || tree.Rows[0].Class == nil || tree.Rows[0].Parent == nil {
				t.Fatal(path, err)
			}
			id, parent := *tree.Rows[0].Class, *tree.Rows[0].Parent
			if _, ok := parents[id]; ok {
				t.Fatal("duplicate class", id)
			}
			parents[id] = parent
		}
		files, err = filepath.Glob(filepath.Join(players, "templates", tier.name, "*.xml"))
		if err != nil || len(files) != tier.count {
			t.Fatal(tier.name, len(files), err)
		}
		for _, path := range files {
			var d templateXML
			if err := readDataXML(path, &d); err != nil || d.Class == nil {
				t.Fatal(path, err)
			}
			id := *d.Class
			parent, ok := parents[id]
			if _, exists := classes[id]; exists || !ok {
				t.Fatal("template without unique tree", path)
			}
			p, ok := classes[parent]
			if !ok {
				t.Fatal("invalid parent", id, parent)
			}
			child, err := d.build(template{class: id, race: p.race}, 81)
			if err != nil {
				t.Fatal(path, err)
			}
			child.points = nil
			classes[id] = child
		}
	}
	seen := map[int32]bool{}
	for _, s := range starters {
		for wave := range 6 {
			first, second := normalPathsChoice(s.class, wave)
			f, ok := parents[first]
			if !ok || f != s.class || parents[second] != first {
				t.Fatal("illegal planned path", s.class, first, second)
			}
			for _, id := range []int32{s.class, first, second} {
				if w.campus.starterFor(id) != s.class || !w.hasTemplate(3+wave*9, id) {
					t.Fatal("invalid home or admission after login", s.class, first, second, id)
				}
				seen[id] = true
			}
		}
	}
	if len(seen) != 58 {
		t.Fatal("incomplete coverage", len(seen))
	}
}
