package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownload(t *testing.T) {
	dir := t.TempDir()
	const win = "Solo746-Windows.zip"
	const game = "Interlude-C6.zip"
	path := filepath.Join(dir, win)
	if err := os.WriteFile(path, []byte("PK1234"), 0600); err != nil {
		t.Fatal(err)
	}
	p := testSite()
	p.dir = dir
	server := httptest.NewServer(p.handler())
	defer server.Close()
	check := func(method, name, part string, want int, content string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+"/download/"+name, nil)
		if err != nil {
			t.Fatal(err)
		}
		if part != "" {
			req.Header.Set("Range", part)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				t.Error(err)
			}
		}()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want || (want < 300 && (string(body) != content || resp.Header.Get("Content-Disposition") != "attachment; filename="+name || resp.Header.Get("Cache-Control") != "no-store")) {
			t.Fatalf("%s %s %v %v %q", method, name, err, resp.StatusCode, body)
		}
	}
	check("GET", "other.zip", "", 404, "")
	check("HEAD", game, "", 404, "")
	check("HEAD", win, "", 200, "")
	check("GET", win, "", 200, "PK1234")
	check("GET", win, "bytes=2-", 206, "1234")
	check("GET", win, "bytes=10-", 416, "")
	check("GET", win, "bytes=0-1,2-3", 416, "")
	const mac = "Interlude-Mac.zip"
	if err := os.WriteFile(filepath.Join(dir, mac), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("GET", mac, "", 404, "")
	if err := os.WriteFile(filepath.Join(dir, mac), []byte("PKmac"), 0600); err != nil {
		t.Fatal(err)
	}
	check("GET", mac, "", 200, "PKmac")
	if err := os.Symlink(path, filepath.Join(dir, game)); err != nil {
		t.Fatal(err)
	}
	check("GET", game, "", 404, "")
}

func TestConsoleHasNoDownloads(t *testing.T) {
	h := (&console{}).handler(testAuth())
	for _, method := range []string{"GET", "HEAD"} {
		req := httptest.NewRequest(method, "https://example.com/api/downloads/Interlude-C6.zip", nil)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", method, res.Code)
		}
	}
}
