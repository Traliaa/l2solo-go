package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDownload(t *testing.T) {
	dir := t.TempDir()
	const win = "Solo746-Windows.zip"
	const game = "Interlude-C6.zip"
	path := filepath.Join(dir, win)
	if err := os.WriteFile(path, []byte("PK1234"), 0600); err != nil {
		t.Fatal(err)
	}
	login := testAuth()
	for _, id := range []string{"owner", "reader"} {
		login.sessions[id] = ticket{subject: id, admin: id == "owner", expires: time.Now().Add(time.Hour)}
	}
	server := httptest.NewServer((&console{releaseDir: dir}).handler(login))
	defer server.Close()
	check := func(id, method, name, part string, want int, content string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+"/api/downloads/"+name, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "example.com"
		req.AddCookie(&http.Cookie{Name: sessionName, Value: id})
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
			t.Fatalf("%s %s %s %v %v %q", method, id, name, err, resp.StatusCode, body)
		}
	}
	check("guest", "GET", win, "", 401, "")
	check("reader", "GET", win, "", 403, "")
	check("reader", "HEAD", win, "", 403, "")
	check("owner", "GET", "other.zip", "", 404, "")
	check("owner", "HEAD", game, "", 404, "")
	check("owner", "HEAD", win, "", 200, "")
	check("owner", "GET", win, "", 200, "PK1234")
	check("owner", "GET", win, "bytes=2-", 206, "1234")
	check("owner", "GET", win, "bytes=10-", 416, "")
	check("owner", "GET", win, "bytes=0-1,2-3", 416, "")
	const mac = "Interlude-Mac.zip"
	if err := os.WriteFile(filepath.Join(dir, mac), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("owner", "GET", mac, "", 404, "")
	if err := os.WriteFile(filepath.Join(dir, mac), []byte("PKmac"), 0600); err != nil {
		t.Fatal(err)
	}
	check("owner", "GET", mac, "", 200, "PKmac")
	if err := os.Symlink(path, filepath.Join(dir, game)); err != nil {
		t.Fatal(err)
	}
	check("owner", "GET", game, "", 404, "")
}
