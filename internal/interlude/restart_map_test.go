package interlude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTownScrollRegionCoordinates(t *testing.T) {
	for _, suffix := range []string{"", ".json"} {
		root := t.TempDir()
		write := func(name, body string) {
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		region := "data/mapregion/oren.xml" + suffix
		zones := "data/zones/respawn.xml" + suffix
		if suffix == "" {
			write(region, `<list enabled="true"><region name="oren"><map X="22" Y="18"/><respawnPoint X="81119" Y="56315" Z="-1552"/></region></list>`)
			write(zones, `<list/>`)
		} else {
			write("definitions.json", "{}")
			write(region, `{"tag":"list","attrs":{"enabled":"true"},"children":[{"tag":"region","attrs":{"name":"oren"},"children":[{"tag":"map","attrs":{"X":"22","Y":"18"}},{"tag":"respawnPoint","attrs":{"X":"81119","Y":"56315","Z":"-1552"}}]}]}`)
			write(zones, `{"tag":"list"}`)
		}
		var m restartMap
		if err := m.load(root); err != nil {
			t.Fatal(err)
		}
		at := point{84584, 21992, -5288}
		if m.townName(at, 0) != "oren" || m.grid[xy{}] != "" {
			t.Fatalf("suffix %q: grid %v", suffix, m.grid)
		}
		if got := m.town(at, 0); len(got) != 1 || got[0] != (point{81119, 56315, -1552}) {
			t.Fatalf("%q %v", suffix, got)
		}
	}
}
