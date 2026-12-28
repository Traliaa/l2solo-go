package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"l2solo/internal/gamedata"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWorldSiteBoundary(t *testing.T) {
	h := (&console{}).handler(testAuth())
	for path, want := range map[string]int{"/world/": 200, "/world/api/catalog": 401, "/world/api/heroes": 401, "/world/api/snapshot": 401, "/world/api/meta": 401} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://example.com"+path, nil))
		if w.Code != want || want == 200 && !strings.Contains(w.Body.String(), "World Observer") {
			t.Fatal(path, w.Code)
		}
	}
}

func TestWorldSiteCatalog(t *testing.T) {
	dsn := os.Getenv("TEST_OBSERVER_CATALOG")
	if dsn == "" {
		t.Skip("requires temporary catalog")
	}
	db, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	baseline := c4Index(os.Getenv("TEST_C4_INDEX"))
	var items *gamedata.Catalog
	if path := os.Getenv("TEST_ITEMS_JSON"); path != "" {
		items, e = gamedata.Load(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = verifyItemIndex(t.Context(), db, items); e != nil {
			t.Fatal(e)
		}
	}
	if items != nil {
		page, err := itemPage(json.RawMessage(`{"total":2,"items":[{"code":"6579","source":"stats/items/06500-06599.xml","props":{"price":"wrong"}},{"code":"6579","source":"stats/items/custom/test.xml","name":"custom","props":{"price":"custom"}}]}`), items)
		if err != nil || !strings.Contains(string(page), "Arcana Mace") || strings.Contains(string(page), "wrong") || !strings.Contains(string(page), `"price":"custom"`) {
			t.Fatal(err, string(page))
		}
		var result struct {
			Items []struct{ Stats map[string]string }
		}
		if json.Unmarshal(page, &result) != nil || len(result.Items) != 2 ||
			result.Items[0].Stats["pAtk"] == "" || result.Items[1].Stats != nil {
			t.Fatal("standard stats must not leak into a custom row with the same ID")
		}
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/item6579.json", []byte(`{"stats":{"pAtk":"wrong"},"sources":[{"id":123}]}`), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		atlasMedia(dir, items)(w, httptest.NewRequest("GET", "/world/api/media?file=item6579.json", nil))
		var got struct {
			Stats   map[string]string
			Sources []struct{ ID int }
		}
		i, _ := items.Lookup(6579)
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Stats["pAtk"] == "" || got.Stats["pAtk"] != i.StatsMap()["pAtk"] || len(got.Sources) != 1 || got.Sources[0].ID != 123 {
			t.Fatal(w.Body.String())
		}
	}
	h := siteData(db, baseline, items, nil)
	for _, suffix := range []string{"", "&compare=c4"} {
		if suffix != "" && baseline == "" {
			continue
		}
		type response struct {
			Total  int
			Groups map[string]map[string]int
			Items  []struct{ Code string }
		}
		query := func(category string) response {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/catalog?kind=items&page=1&category="+category+suffix, nil))
			var r response
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil {
				t.Fatalf("%s %d", category, w.Code)
			}
			return r
		}
		overview := query("groups")
		if len(overview.Groups) != 8 || len(overview.Items) != 0 {
			t.Fatal(overview)
		}
		sum := 0
		for key, grades := range overview.Groups {
			n := 0
			for grade, count := range grades {
				n += count
				if validCatalogFilter("items", key, grade) && query(key+"&grade="+grade).Total != count {
					t.Fatal(key, grade)
				}
			}
			if query(key).Total != n {
				t.Fatal(key, n)
			}
			sum += n
		}
		if sum != overview.Total || sum != query("").Total {
			t.Fatal(sum)
		}
		if suffix == "" {
			for filter, code := range map[string]string{"weapons&grade=S&q=6579": "6579", "recipes&q=Recipe": "", "jewelry&grade=NG": "", "materials": "", "quest": "", "consumables": ""} {
				r := query(filter)
				if r.Total == 0 || len(r.Items) == 0 || (code != "" && r.Items[0].Code != code) {
					t.Fatal(filter)
				}
			}
		}
	}
	if os.Getenv("TEST_C4_INDEX") != "" {
		for query, want := range map[string]int{"": 3134, "&q=Short%20Sword": 0, "&q=9208": 1, "&q=50000": 0, "&q=6579": 0} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/catalog?kind=items&page=1&compare=c4"+query, nil))
			var result struct {
				Total int
				Items []struct{ Code string }
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != want || (query == "" && len(result.Items) != 30) {
				t.Fatalf("%s %d %d", query, w.Code, result.Total)
			}
		}
	}
	for path, want := range map[string]string{"meta": "items", "catalog?kind=items&page=1&q=Short%20Sword": "Short Sword", "catalog?kind=raids&page=1&q=29001": "Queen Ant", "heroes": "[", "catalog?kind=classes&page=1&q=HumanFighter": "HumanFighter", "catalog?kind=items&page=1&q=%27%3B": "\"total\":0", "catalog?kind=items&page=0": "", "catalog?kind=items&page=-1": ""} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/world/api/"+path, nil))
		if want == "" {
			if w.Code != 400 {
				t.Fatal(path, w.Code)
			}
			continue
		}
		var compact bytes.Buffer
		if w.Code != 200 || json.Compact(&compact, w.Body.Bytes()) != nil || !strings.Contains(compact.String(), want) {
			t.Errorf("%s %d %.100s", path, w.Code, w.Body.String())
		}
	}
}

func TestWorldHost(t *testing.T) {
	a := testAuth()
	a.origin = panelOrigin
	h := (&console{}).handler(a)
	for _, tc := range []struct {
		url, origin string
		status      int
		allowed     bool
	}{
		{worldOrigin + "/", "", 200, false},
		{worldOrigin + "/api/settings", "", 404, false},
		{worldOrigin + "/auth/login", "", 404, false},
		{panelOrigin + "/world/api/meta", worldOrigin, 401, true},
		{panelOrigin + "/world/api/meta", worldOrigin + ".invalid", 401, false},
		{panelOrigin + "/api/status", worldOrigin, 401, false},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", tc.url, nil)
		r.Header.Set("Origin", tc.origin)
		h.ServeHTTP(w, r)
		if w.Code != tc.status || (w.Header().Get("Access-Control-Allow-Origin") != "") != tc.allowed {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestAtlasEndpoints(t *testing.T) {
	h := (&console{}).handler(testAuth())
	for _, name := range []string{"media?file=atlas.png", "actors"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://example.com/world/api/"+name, nil))
		if w.Code != 401 {
			t.Fatal(name, w.Code)
		}
	}
	dir := t.TempDir()
	if e := os.WriteFile(dir+"/tiles.json", []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	for path, status := range map[string]int{"tiles.json": 200, "missing.png": 400, "../tiles.json": 400, "item6579.json": 404, "/etc/passwd": 400, "": 400} {
		w := httptest.NewRecorder()
		atlasMedia(dir, nil)(w, httptest.NewRequest("GET", "/world/api/media?file="+path, nil))
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
	}
}

func TestWorldSiteComparison(t *testing.T) {
	f := t.TempDir() + "/index"
	if err := os.WriteFile(f, []byte("[1]"), 0600); err != nil {
		t.Fatal(err)
	}
	h := siteData(nil, c4Index(f), nil, nil)
	for query, status := range map[string]int{"items&compare=c4": 503, "items&compare=c5": 400, "skills&compare=c4": 400, "items&grade=S": 400, "skills&category=groups": 400, "skills&category=service&grade=A": 400, "skills&category=bad": 400, "items&category=all": 400, "items&category=recipes&grade=S": 400, "items&category=weapons&grade=X": 400, "items&category=bad": 400} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/catalog?page=1&kind="+query, nil))
		if w.Code != status {
			t.Fatal(query, w.Code)
		}
	}
}
