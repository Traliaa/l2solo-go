package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"l2solo/internal/interlude"
)

type observerTransport func(*http.Request) (*http.Response, error)

func (f observerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestObserverHTTP(t *testing.T) {
	source := worldSource(&interlude.Game{})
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
