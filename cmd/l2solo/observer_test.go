package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"l2solo/internal/interlude"
	"l2solo/internal/storage"
)

type observerTransport func(*http.Request) (*http.Response, error)

func (f observerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestObserverHTTP(t *testing.T) {
	source := legacyTarget.source(&interlude.Game{}, nil)
	for host, want := range map[string]int{worldAddr: 200, "untrusted.example": 403} {
		w := httptest.NewRecorder()
		source.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/snapshot", nil))
		if w.Code != want {
			t.Fatal(host, w.Code)
		}
	}
	login := testAuth()
	login.sessions["reader"] = ticket{subject: "reader", expires: time.Now().Add(time.Minute)}
	handler := (&console{}).handler(login)
	original := worldClient
	defer func() { worldClient = original }()
	body := fmt.Sprintf(`{"at":%q,"server":1,"cells":[],"secret":"omit"}`, time.Now().UTC().Format(time.RFC3339Nano))
	calls := 0
	worldClient = &http.Client{Transport: observerTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "http://"+worldAddr+"/snapshot" || r.Header.Get("Cookie") != "" {
			t.Error("wrong upstream request")
		}
		w := httptest.NewRecorder()
		_, _ = w.WriteString(body)
		return w.Result(), nil
	})}
	check := func(path string, session bool, want int) {
		t.Helper()
		r := httptest.NewRequest("GET", login.origin+path, nil)
		if session {
			r.AddCookie(&http.Cookie{Name: sessionName, Value: "reader"})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "secret") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	check("/observer/", false, 302)
	check("/observer/api/snapshot", false, 401)
	if calls != 0 {
		t.Fatal("anonymous request reached game")
	}
	check("/observer/api/snapshot?url=ignored", true, 200)
	for _, bad := range []string{"{", `{"at":"2000-01-01T00:00:00Z","server":1,"cells":[]}`, strings.Repeat("x", 2<<20+1)} {
		body = bad
		check("/observer/api/snapshot", true, 503)
	}
}

func TestAtlasHTTP(t *testing.T) {
	source := legacyTarget.source(&interlude.Game{}, nil)
	for _, tc := range []struct {
		host, origin string
		want         int
	}{{worldAddr, "", 200}, {"example.com", "", 403}, {worldAddr, "https://example.com", 403}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://"+tc.host+"/actors", nil)
		r.Header.Set("Origin", tc.origin)
		source.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
	old := worldClient
	defer func() { worldClient = old }()
	for _, tc := range []struct {
		at   time.Time
		want int
	}{{time.Now(), 200}, {time.Now().Add(-time.Minute), 503}} {
		worldClient = &http.Client{Transport: observerTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "http://"+worldAddr+"/actors" || r.Header.Get("Cookie") != "" {
				t.Error("wrong boundary")
			}
			w := httptest.NewRecorder()
			_, _ = fmt.Fprintf(w, `{"at":%q,"actors":[{"id":7,"kind":"player","name":"Character","owner":"secret"}]}`, tc.at.UTC().Format(time.RFC3339Nano))
			return w.Result(), nil
		})}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/world/api/actors", nil)
		r.Header.Set("Cookie", "secret")
		legacyTarget.liveAtlas(w, r)
		if w.Code != tc.want || strings.Contains(w.Body.String(), "secret") || tc.want == 200 && !strings.Contains(w.Body.String(), "Character") {
			t.Fatal(w.Code)
		}
	}
}

func TestObserverSelection(t *testing.T) {
	h := siteData(nil, nil, &worldCatalog{})
	for _, path := range []string{"heroes", "snapshot", "actors"} {
		for _, raw := range []string{"", "0", "256", "-1", "1&server_id=2", "1;2", "%ZZ"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/"+path+"?server_id="+raw, nil))
			if w.Code != 400 {
				t.Fatalf("%s %q: %d", path, raw, w.Code)
			}
		}
	}
	for _, port := range []int32{7776, 7782, 73313} {
		if _, ok := workerTarget(1, port); ok {
			t.Fatal(port)
		}
	}
	target, ok := workerTarget(22, 7778)
	if !ok || target.addr != "127.0.0.1:18101" {
		t.Fatal(target)
	}
	old := worldClient
	defer func() { worldClient = old }()
	for _, id := range []int{1, 22} {
		worldClient = &http.Client{Transport: observerTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != target.addr || r.Header.Get("Cookie") != "" {
				t.Fatal(r.URL)
			}
			w := httptest.NewRecorder()
			_, _ = fmt.Fprintf(w, `{"server":%d,"at":%q,"cells":[],"actors":[],"heroes":[]}`, id, time.Now().UTC().Format(time.RFC3339Nano))
			return w.Result(), nil
		})}
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", "secret")
		a, b := httptest.NewRecorder(), httptest.NewRecorder()
		target.snapshot(a, r, worldClient)
		target.liveAtlas(b, r)
		_, valid := target.heroes(r, "a&b")
		want := 503
		if id == 22 {
			want = 200
		}
		if a.Code != want || b.Code != want || valid != (id == 22) {
			t.Fatal(id, a.Code, b.Code, valid)
		}
	}
}

func TestDirectoryPresence(t *testing.T) {
	old := worldClient
	defer func() { worldClient = old }()
	worldClient = &http.Client{Transport: observerTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/presence" || r.URL.Host == "127.0.0.1:18103" {
			t.Error(r.URL)
		}
		now := time.Now()
		if r.URL.Host == "127.0.0.1:18102" {
			now = now.Add(-time.Minute)
		}
		w := httptest.NewRecorder()
		_, _ = fmt.Fprintf(w, `{"server":2,"at":%q,"ids":[123]}`, now.UTC().Format(time.RFC3339Nano))
		return w.Result(), nil
	})}
	servers := []storage.ListServersRow{
		{ID: 1, Port: 7777, Online: true, Chronicle: "interlude"},
		{ID: 2, Port: 7778, Online: true, Chronicle: "interlude"},
		{ID: 2, Port: 7779, Online: true, Chronicle: "interlude"},
		{ID: 3, Port: 7780, Online: false, Chronicle: "interlude"},
	}
	got := withPresence(t.Context(), servers)
	if got[0].Present != nil || len(got[1].Present) != 1 || got[1].Present[0] != 123 || got[2].Present != nil || got[3].Present != nil {
		t.Fatal(got)
	}
}
