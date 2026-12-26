package interlude

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Run with scripts/compare-ct0.py. The expected decisions are produced
// by the pinned Java source, not by the Go code under test.
func TestLivingWorldsGeo(t *testing.T) {
	dir := os.Getenv("CT0_REFERENCE")
	if dir == "" {
		t.Skip("use scripts/compare-ct0.py")
	}
	file := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	r, err := parseRegion(file("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "expected"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	scan := bufio.NewScanner(f)
	count := 0
	for scan.Scan() {
		var a, b, want point
		var pass bool
		var avoid, enabled int
		if _, err := fmt.Sscan(scan.Text(), &a.x, &a.y, &a.z, &b.x, &b.y, &b.z, &avoid, &enabled, &pass, &want.x, &want.y, &want.z); err != nil {
			t.Fatal(err)
		}
		cfg := geoPolicy{avoid == 1, enabled == 1}
		actual := r.canMoveToTarget(a, b, cfg)
		got := r.getValidLocation(a, b, cfg)
		if actual != pass || got != want {
			t.Fatalf("case %d: %s; Go %t %+v", count, scan.Text(), actual, got)
		}
		count++
	}
	if scan.Err() != nil || count != 12000 {
		t.Fatal(count, scan.Err())
	}
	paths := bytes.NewReader(file("paths"))
	for i := range 600 {
		var a, b point
		var playable, unused, n int
		if _, err := fmt.Fscan(paths, &a.x, &a.y, &a.z, &b.x, &b.y, &b.z, &playable, &unused, &n); err != nil {
			t.Fatal(err)
		}
		got := r.findPath(a, b, playable == 1)
		if (got == nil) != (n == -1) || len(got) != max(0, n) {
			t.Fatalf("path %d: %v -> %v, Java count %d Go %v", i, a, b, n, got)
		}
		for j, v := range got {
			var expected point
			if _, err := fmt.Fscan(paths, &expected.x, &expected.y, &expected.z); err != nil {
				t.Fatal(err)
			}
			if expected != v {
				t.Fatalf("path %d node %d: %v -> %v Java %v Go %v", i, j, a, b, expected, v)
			}
		}
	}
	t.Log("600 Java and Go paths matched")
	t.Logf("%d Java and Go terrain cases matched", count)
}
