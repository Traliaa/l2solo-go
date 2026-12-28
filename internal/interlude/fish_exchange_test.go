package interlude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFishingRequiresPack(t *testing.T) {
	var p gamePack
	p.report.JSONFiles = 1
	root := t.TempDir()
	if p.loadFishing(root, root) == nil || p.fishing != nil {
		t.Fatal("missing data enabled fishing")
	}
	dir := filepath.Join(root, "extra", "multisell")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"{", `{"tag":"list","children":[]}`, `{"tag":"list","children":[{"tag":"item","children":[{"tag":"production","attrs":{"id":"7609","count":"1"}}]}]}`} {
		if err := os.WriteFile(filepath.Join(dir, "009.xml.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if p.loadFishing(root, root) == nil || p.fishing != nil {
			t.Fatal("invalid data enabled fishing")
		}
	}
}
