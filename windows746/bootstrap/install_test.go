package bootstrap

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallation(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		corrupt, ok bool
	}{
		{"clean", "", false, true}, {"checksum", "", true, false}, {"parent", "../escape", false, false}, {"drive", "d:/escape", false, false}, {"windows", "..\\escape", false, false}, {"duplicate", "system/L2.exe", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for _, name := range []string{"system/L2.exe", "system/l2.ini", tc.extra} {
				if name == "" {
					continue
				}
				f, err := z.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write([]byte("test fixture")); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, ".sha256") {
					if tc.corrupt {
						fmt.Fprint(w, strings.Repeat("0", 64))
					} else {
						fmt.Fprintf(w, "%x", sha256.Sum256(buf.Bytes()))
					}
				} else {
					w.Write(buf.Bytes())
				}
			}))
			defer srv.Close()
			dir := t.TempDir()
			dest := filepath.Join(dir, "game")
			err := install(srv.Client(), srv.URL+"/client.zip", dest)
			if (err == nil) != tc.ok {
				t.Fatal(err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || (tc.ok && len(files) != 1) || (!tc.ok && len(files) != 0) {
				t.Fatal(files, err)
			}
			if tc.ok && install(srv.Client(), srv.URL+"/client.zip", dest) == nil {
				t.Fatal("overwrote installed game")
			}
		})
	}
}
