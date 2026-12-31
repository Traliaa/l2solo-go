package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"l2solo/internal/gamedata"
)

func TestWorldSiteBoundary(t *testing.T) {
	h := (&console{}).handler(testAuth())
	for path, want := range map[string]int{"/world/": 200, "/world/api/hf5": 401, "/world/api/servers": 401, "/world/api/catalog": 401, "/world/api/heroes": 401, "/world/api/snapshot": 401, "/world/api/meta": 401} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://example.com"+path, nil))
		if w.Code != want || want == 200 && !strings.Contains(w.Body.String(), "World Observer") {
			t.Fatal(path, w.Code)
		}
	}
}

func TestWorldSiteCatalog(t *testing.T) {
	root := os.Getenv("TEST_OBSERVER_JSON")
	if root == "" {
		t.Skip("requires private JSON pack")
	}
	data, e := loadWorldCatalog(t.Context(), root, os.Getenv("TEST_ITEMS_JSON"))
	if e != nil {
		t.Fatal(e)
	}
	baseline := c4Index(os.Getenv("TEST_C4_INDEX"))
	items := data.items
	sample := worldCatalog{items: items, rows: map[string][]catalogRow{}}
	for _, file := range []string{"stats/items/06500-06599.xml", "stats/items/custom/test.xml"} {
		if err := sample.addRow(file, "items", 1, gamedata.Element{Attrs: map[string]string{"id": "6579", "name": "custom", "price": "custom"}}); err != nil {
			t.Fatal(err)
		}
	}
	result := sample.rows["items"]
	if result[0].Name != "Arcana Mace" || result[0].Stats["pAtk"] == "" || result[1].Stats != nil || result[1].Name != "custom" {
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
	h := siteData(nil, baseline, data)
	for _, suffix := range []string{"", "&compare=c4"} {
		if suffix != "" && baseline == nil {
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
	for path, want := range map[string]string{"meta": "items", "catalog?kind=items&page=1&q=Short%20Sword": "Short Sword", "catalog?kind=raids&page=1&q=29001": "Queen Ant", "catalog?kind=classes&page=1&q=HumanFighter": "HumanFighter", "catalog?kind=items&page=1&q=%27%3B": "\"total\":0", "catalog?kind=items&page=0": "", "catalog?kind=items&page=-1": ""} {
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
		{panelOrigin + "/world/api/meta", worldOrigin, 401, false},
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
	for _, filename := range []string{"tiles.json", "text-items-1.json", "text-skills-15.json"} {
		if e := os.WriteFile(dir+"/"+filename, []byte("{}"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for path, status := range map[string]int{
		"tiles.json": 200, "text-items-1.json": 200, "text-skills-15.json": 200,
		"text-items-../1.json": 400, "text-other-1.json": 400, "text-items-2.json": 404,
		"missing.png": 400, "../tiles.json": 400, "item6579.json": 404, "/etc/passwd": 400, "": 400,
	} {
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
	h := siteData(nil, c4Index(f), &worldCatalog{})
	for query, status := range map[string]int{"items&compare=c4": 503, "items&compare=c5": 400, "skills&compare=c4": 400, "items&grade=S": 400, "skills&category=groups": 400, "skills&category=service&grade=A": 400, "skills&category=bad": 400, "items&category=all": 400, "items&category=recipes&grade=S": 400, "items&category=weapons&grade=X": 400, "items&category=bad": 400} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/catalog?page=1&kind="+query, nil))
		if w.Code != status {
			t.Fatal(query, w.Code)
		}
	}
}

func TestGuestObserverIsolation(t *testing.T) {
	login := testAuth()
	login.origin = panelOrigin
	h := (&console{}).handler(login)
	original, images := siteClient, mediaClient
	t.Cleanup(func() { siteClient, mediaClient = original, images })
	calls := 0
	siteClient = &http.Client{Transport: observerTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.Host != "observer" || len(req.Header) != 0 || req.Body != nil {
			t.Fatalf("unexpected upstream %s %s headers=%v", req.Method, req.URL, req.Header)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("[]"))}, nil
	})}
	mediaClient = siteClient
	check := func(method, path string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, worldOrigin+path, nil)
		req.Header.Set("Authorization", "Bearer fixture")
		req.Header.Set("Cookie", "test=secret")
		req.Header.Set("Origin", panelOrigin)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want || res.Header().Get("Set-Cookie") != "" || res.Header().Get("Access-Control-Allow-Credentials") != "" || strings.Contains(res.Header().Get("Content-Security-Policy"), panelOrigin) {
			t.Fatalf("%s %s status=%d headers=%v", method, path, res.Code, res.Header())
		}
	}
	for _, path := range []string{"servers", "snapshot?server_id=2", "actors?server_id=1", "heroes?server_id=2", "meta", "catalog?kind=npcs&page=1", "media?file=atlas.png", "hf5"} {
		check("GET", "/world/api/"+path, 200)
		check("POST", "/world/api/"+path, 405)
	}
	for _, path := range []string{"/api/directory", "/api/directory/control", "/api/status", "/api/settings", "/api/bots", "/metrics", "/auth/login", "/world/api/control", "/world/api/presence", "/assets/index-test.js", "/assets/", "/observer/api/snapshot"} {
		check("GET", path, 404)
	}
	for _, name := range []string{"actors", "snapshot", "heroes"} {
		check("GET", "/world/api/"+name, 400)
	}
	if calls != 8 {
		t.Fatal(calls)
	}
}
