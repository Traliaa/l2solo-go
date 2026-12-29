package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbe(t *testing.T) {
	for _, tt := range []struct {
		game       bool
		code       int
		body, want string
	}{
		{true, 200, "Solo · Interlude\nLogin Server · TCP 2106\nGame Server · ONLINE · character preview\n", "online"},
		{true, 200, "Solo · Interlude\nLogin Server · TCP 2106\nGame Server · OFFLINE\n", "offline"},
		{true, 200, "<html>ONLINE</html>", ""}, {true, 200, strings.Repeat("x", 700), ""},
		{true, 503, "", "unavailable"}, {false, 204, "", "ok"}, {false, 302, "", "unavailable"}, {false, 200, "", "unavailable"},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/" {
				t.Error("unexpected request")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(tt.code)
			if tt.body != "" {
				_, _ = w.Write([]byte(tt.body))
			}
		}))
		target := target{url: s.URL, game: tt.game}
		got, err := probe(t.Context(), client(), target)
		if (err != nil) != (tt.want == "") || got.State != tt.want {
			t.Errorf("%+v => %+v %v", tt, got, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := probe(ctx, client(), target); err == nil {
			t.Error("cancellation ignored")
		}
		s.Close()
	}
}
