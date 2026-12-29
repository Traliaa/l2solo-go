package main

import (
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHF5Input(t *testing.T) {
	h := siteData(nil, nil, &worldCatalog{})
	for _, raw := range []string{"kind=", "kind=items&kind=skills", "server_id=2", "kind=../npcs", "kind=items&q=%00", "kind=npcs&page=-1", "kind=raids&id=2147483648", "kind=pets&id=0&page=1", "kind=skills&q=" + strings.Repeat("a", 257), "id=0"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/hf5?"+raw, nil))
		if w.Code != 400 {
			t.Fatalf("%q: %d", raw, w.Code)
		}
	}
}

func testHF5Catalog(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	h := siteData(db, nil, &worldCatalog{})
	check := func(raw string, code int, contains string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/hf5?"+raw, nil))
		if w.Code != code || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s: %d %s", raw, w.Code, w.Body.String())
		}
	}
	check("", 503, "")
	if _, err := db.ExecContext(ctx, `INSERT INTO hf5_catalog.sources VALUES('sample.xml',repeat('a',40),repeat('0',64),'x');
 INSERT INTO hf5_catalog.entries VALUES
 ('classes',0,'Test class','class','sample.xml','{}','class'),
 ('items',57,'Test coin','EtcItem','sample.xml','{"weight":"0"}','item'),
 ('npcs',57,'Test boss','L2GrandBoss','sample.xml','{}','npc'),
 ('npcs',58,'Ordinary','L2Npc','sample.xml','{}','npc')`); err != nil {
		t.Fatal(err)
	}
	check("", 200, `"kind":"raids","total":1`)
	check("kind=items&q=CoIn", 200, `"name":"Test coin"`)
	check("kind=items&q=57", 200, `"code":57`)
	check("kind=classes&id=0", 200, "Test class")
	check("kind=items&id=57", 200, `"properties":{"weight":"0"}`)
	check("kind=raids&id=57", 200, "Test boss")
	check("kind=raids&id=58", 404, "")
	check("kind=items&q=%25", 200, "[]")
	check("kind=items&page=2", 404, "")
}
