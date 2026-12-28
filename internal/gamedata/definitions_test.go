package gamedata

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
)

func TestDefinitionEvents(t *testing.T) {
	raw := []byte(`{"tag":"list","text":"a","children":[{"tag":"row","attrs":{"id":"3"},"text":"1.20","tail":"b"},{"comment":true,"text":"level","tail":"c"},{"tag":"row","attrs":{"id":"4"},"text":"5"}]}`)
	var doc struct {
		XMLName xml.Name `xml:"list"`
		Text    string   `xml:",chardata"`
		Comment string   `xml:",comment"`
		Rows    []struct {
			ID    int    `xml:"id,attr"`
			Value string `xml:",chardata"`
		} `xml:"row"`
	}
	if err := DecodeDefinition(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Rows) != 2 || doc.Rows[0].ID != 3 || doc.Rows[0].Value != "1.20" || doc.Rows[1].ID != 4 || doc.Text != "abc" || doc.Comment != "level" {
		t.Fatal(doc)
	}
	for _, bad := range []string{"", "{}", `{"tag":"list","children":[{}]}`, `{"tag":"other"}`, `{"comment":true}`} {
		if DecodeDefinition([]byte(bad), &doc) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
func TestDefinitionManifest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CT0_REQUIRE_JSON", "1")
	t.Setenv("CT0_ITEMS_JSON", "")
	if _, err := VerifyDefinitions(dir); err == nil {
		t.Fatal("missing required manifest accepted")
	}
	if _, err := VerifyDefinitions(""); err == nil {
		t.Fatal("empty pack path accepted")
	}
	if c, err := Optional(dir); err != nil || c != nil {
		t.Fatal("picked up machine default catalog")
	}
	t.Setenv("CT0_REQUIRE_JSON", "")
	if n, err := VerifyDefinitions(dir); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDefinitions(dir); err == nil {
		t.Fatal("unverified manifest accepted")
	}
}
