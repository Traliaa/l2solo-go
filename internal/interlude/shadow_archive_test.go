package interlude

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"l2solo/internal/gamedata"
)

func TestShadowWeaponArchive(t *testing.T) {
	python := os.Getenv("TEST_CT0_IMPORT_PYTHON")
	if python == "" {
		t.Skip("set TEST_CT0_IMPORT_PYTHON to a Python 3 interpreter")
	}
	t.Run("synthetic", func(t *testing.T) { checkShadowArchive(t, python, "") })
	if data := os.Getenv("TEST_SHADOW_XML"); data != "" {
		t.Run("reference", func(t *testing.T) { checkShadowArchive(t, python, data) })
	}
}

func checkShadowArchive(t *testing.T, python, data string) {
	dir := filepath.Join(t.TempDir(), "cases")
	cmd := exec.CommandContext(t.Context(), python, "-B", "../../scripts/testdata/shadow_archives.py", dir)
	cmd.Env = append(os.Environ(), "TEST_SHADOW_XML="+data)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage archives: %v\n%s", err, out)
	}
	for _, name := range []string{"old", "lists", "legacy_json"} {
		t.Run(name, func(t *testing.T) {
			p := gamePack{defs: itemDefs{57: {price: 1}}}
			err := p.loadShadowWeapons(filepath.Join(dir, name))
			if err != nil {
				t.Fatal("legacy pack rejected", err)
			}
			if p.shadow != nil || len(p.defs) != 1 || p.defs[57].price != 1 {
				t.Fatal("partial service published or unrelated definition changed")
			}
		})
	}
	t.Run("partial", func(t *testing.T) {
		p := gamePack{defs: itemDefs{57: {price: 1}}}
		err := p.loadShadowWeapons(filepath.Join(dir, "partial"))
		if !errors.Is(err, os.ErrNotExist) || p.shadow != nil || len(p.defs) != 1 || p.defs[57].price != 1 {
			t.Fatal("missing exchange page must prevent service registration", err)
		}
	})
	xmlRoot, jsonRoot := filepath.Join(dir, "full"), filepath.Join(dir, "focused")
	if _, err := gamedata.VerifyDefinitions(jsonRoot); err == nil {
		t.Fatal("partial manifest passed production verification")
	}
	var xmlPack, jsonPack gamePack
	if err := xmlPack.loadShadowWeapons(xmlRoot); err != nil {
		t.Fatal(err)
	}
	if err := jsonPack.loadShadowWeapons(jsonRoot); err != nil {
		t.Fatal(err)
	}
	p := xmlPack.shadow
	if p == nil || len(p.pages) != 4 || len(p.lists) != 3 || len(p.minutes) != 19 || len(xmlPack.defs) != 21 {
		t.Fatal("incomplete exchange")
	}
	if !reflect.DeepEqual(p, jsonPack.shadow) || !reflect.DeepEqual(xmlPack.defs, jsonPack.defs) {
		t.Fatal("XML and JSON readers disagree on packets, rows or items")
	}
	d := []int32{8821, 8822, 8823, 8824, 8825, 8826, 8827, 8828, 8829}
	c := []int32{8937, 8934, 8932, 8928, 8931, 8929, 8926, 8933, 8927, 8930}
	both := []int32{8821, 8822, 8823, 8824, 8825, 8826, 8827, 8828, 8829, 8926, 8927, 8928, 8929, 8930, 8931, 8932, 8933, 8934, 8937}
	for i, items := range [][]int32{d, c, both} {
		list := int32(306893001 + i)
		f := p.lists[list]
		if f == nil || len(f.list) == 0 || len(f.entries) != len(items) {
			t.Fatal("missing exchange", list)
		}
		for j, item := range items {
			coupon, minutes := int32(8869), int32(90)
			if item >= 8926 {
				coupon, minutes = 8870, 120
			}
			row := f.entries[int32(j+1)]
			if len(row.Inputs) != 1 || len(row.Outputs) != 1 || row.Inputs[0] != (craftItem{ID: coupon, Count: 1}) ||
				row.Outputs[0] != (craftItem{ID: item, Count: 1}) || p.minutes[item] != minutes {
				t.Fatal("wrong coupon, order or duration", list, j+1, item)
			}
		}
	}
	for _, page := range []string{"no", "d", "c", "both"} {
		rejectShadowFile(t, xmlRoot, "data/scripts/custom/ShadowWeapons/exchange_"+page+".html", nil)
	}
	for i := 1; i <= 3; i++ {
		list := fmt.Sprintf("multisell/30689300%d.xml", i)
		rejectShadowFile(t, xmlRoot, "data/"+list, nil)
		// A stale XML file must not rescue a missing extra JSON definition.
		rejectShadowFile(t, jsonRoot, "extra/"+list+".json", func(root string, _ []byte) error {
			b, err := os.ReadFile(filepath.Join(xmlRoot, "data", list))
			if err != nil {
				return err
			}
			dst := filepath.Join(root, "data", list)
			if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return err
			}
			return os.WriteFile(dst, b, 0600)
		})
	}
	for _, name := range []string{"08800-08899", "08900-08999"} {
		rejectShadowFile(t, xmlRoot, "data/stats/items/"+name+".xml", nil)
	}
	for _, tc := range []struct{ path, from, to string }{
		{"data/scripts/custom/ShadowWeapons/exchange_both.html", "306893003", "306893001"},
		{"data/multisell/306893001.xml", `id="8869"`, `id="8870"`},
		{"data/multisell/306893003.xml", `id="8937"`, `id="8926"`},
	} {
		rejectShadowFile(t, xmlRoot, tc.path, func(root string, b []byte) error {
			bad := bytes.Replace(b, []byte(tc.from), []byte(tc.to), 1)
			if bytes.Equal(b, bad) {
				return fmt.Errorf("missing test marker %q", tc.from)
			}
			return os.WriteFile(filepath.Join(root, tc.path), bad, 0600)
		})
	}
}

// Each damaged copy starts from the same successful import. Failure at the
// very last list must leave the pre-existing item catalog untouched.
func rejectShadowFile(t *testing.T, source, name string, edit func(string, []byte) error) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(source)); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if edit != nil {
			if err = edit(root, b); err != nil {
				t.Fatal(err)
			}
		}
		p := gamePack{defs: itemDefs{57: {price: 1}}}
		err = p.loadShadowWeapons(root)
		if err == nil || p.shadow != nil || len(p.defs) != 1 || p.defs[57].price != 1 {
			t.Fatal("expected atomic refusal", err)
		}
	})
}
