//go:build localdev

package main

import (
	"net/http/httptest"
	"testing"
)

func TestLocalPanelBoundary(t *testing.T) {
	handler := localHandler(&console{})
	for _, tc := range []struct {
		name, method, path, host, peer, header, value string
		code                                          int
	}{
		{"admin", "GET", "/metrics", localAddr, "127.0.0.1:3100", "", "", 200},
		{"oidc", "GET", "/auth/login", localAddr, "127.0.0.1:3100", "", "", 404},
		{"network", "GET", "/metrics", localAddr, "192.0.2.1:3000", "", "", 403},
		{"rebind", "GET", "/metrics", "other.test", "127.0.0.1:3100", "", "", 403},
		{"cross", "GET", "/metrics", localAddr, "127.0.0.1:3100", "Sec-Fetch-Site", "cross-site", 403},
		{"proxy", "GET", "/metrics", localAddr, "127.0.0.1:3100", "X-Forwarded-For", "192.0.2.1", 403},
		{"missing origin", "PUT", "/api/settings", localAddr, "127.0.0.1:3100", "", "", 403},
		{"bad origin", "PUT", "/api/settings", localAddr, "127.0.0.1:3100", "Origin", "http://127.0.0.1:3000", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
			r.RemoteAddr = tc.peer
			if tc.header != "" {
				r.Header.Set(tc.header, tc.value)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.code || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("status %d or unexpected session cookie", w.Code)
			}
		})
	}
}
