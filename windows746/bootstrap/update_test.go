package bootstrap

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hashText(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func putFile(t *testing.T, root, name, value string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func expectFile(t *testing.T, root, name, value string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, name))
	if err != nil || string(got) != value {
		t.Fatalf("%s = %s (%v)", name, got, err)
	}
}

func TestUpdates(t *testing.T) {
	for _, edition := range []string{"Interlude", "HighFive"} {
		t.Run(edition, func(t *testing.T) {
			key, priv, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			markers := map[string]string{"maps/one.unr": hashText("map"), "animations/a.ukx": hashText("a")}
			putFile(t, root, "maps/one.unr", "map")
			putFile(t, root, "animations/a.ukx", "a")
			putFile(t, root, "system/L2.exe", "exe")
			putFile(t, root, "system/l2.ini", "old")
			putFile(t, root, "system/Option.ini", "mine")
			var data bytes.Buffer
			writer := zip.NewWriter(&data)
			files := map[string]string{}
			for name, value := range map[string]string{"system/L2.exe": "exe", "system/l2.ini": "new", "system/new.dat": "extra"} {
				f, e := writer.Create(name)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = f.Write([]byte(value)); e != nil {
					t.Fatal(e)
				}
				files[name] = hashText(value)
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			m := manifest{edition, markers, files, hashText(data.String())}
			signed := func() []byte {
				body, e := json.Marshal(m)
				if e != nil {
					t.Fatal(e)
				}
				raw, e := json.Marshal(signature{body, ed25519.Sign(priv, body)})
				if e != nil {
					t.Fatal(e)
				}
				return raw
			}
			raw := signed()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, ".json") {
					w.Write(raw)
					return
				}
				w.Write(data.Bytes())
			}))
			defer srv.Close()
			if _, err = check(srv.Client(), srv.URL+"/update", root, edition, key); err != nil {
				t.Fatal(err)
			}
			other := "HighFive"
			if edition == other {
				other = "Interlude"
			}
			if _, err = parse(raw, other, key); err == nil {
				t.Fatal("cross edition accepted")
			}
			badKey := append(ed25519.PublicKey(nil), key...)
			badKey[0] ^= 1
			if _, err = parse(raw, edition, badKey); err == nil {
				t.Fatal("signature not checked")
			}
			for _, path := range []string{"system/../lost", "system/Option.ini", "system/L2.INI", "maps/no", "system/dir\\file", "system/a:b"} {
				files[path] = hashText("bad")
				if _, err = parse(signed(), edition, key); err == nil {
					t.Fatal(path)
				}
				delete(files, path)
			}
			putFile(t, root, "maps/one.unr", "other")
			if _, err = check(srv.Client(), srv.URL+"/update", root, edition, key); err == nil {
				t.Fatal("wrong client")
			}
			putFile(t, root, "maps/one.unr", "map")
			p, err := check(srv.Client(), srv.URL+"/update", root, edition, key)
			if err != nil || p.Count() != 2 {
				t.Fatal(err)
			}
			p.spec.Archive = hashText("bad")
			if _, err = p.Apply(); err == nil {
				t.Fatal("damaged patch")
			}
			expectFile(t, root, "system/l2.ini", "old")
			p.spec.Archive = m.Archive
			backup, err := p.Apply()
			if err != nil {
				t.Fatal(err)
			}
			expectFile(t, backup, "system/l2.ini", "old")
			expectFile(t, root, "system/l2.ini", "new")
			expectFile(t, root, "system/Option.ini", "mine")
			expectFile(t, root, "system/new.dat", "extra")
			expectFile(t, backup, "added.txt", "system/new.dat")
			if _, err = os.Stat(filepath.Join(backup, "system/L2.exe")); !os.IsNotExist(err) {
				t.Fatal("replaced identical file")
			}
			p, err = check(srv.Client(), srv.URL+"/update", root, edition, key)
			if err != nil || p.Count() != 0 {
				t.Fatal("not idempotent", err)
			}
		})
	}
}

func TestRollback(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	p := Plan{root: root, changes: []string{"system/a", "system/b", "system/c"}}
	for _, name := range p.changes {
		putFile(t, stage, name, "new")
	}
	putFile(t, root, "system/a", "old")
	putFile(t, root, "system/c", "current")
	_, err := p.commit(stage, func(src, dst string) error {
		if src == filepath.Join(stage, "system/c") {
			return errors.New("locked")
		}
		return os.Rename(src, dst)
	})
	if err == nil {
		t.Fatal("expected failure")
	}
	expectFile(t, root, "system/a", "old")
	expectFile(t, root, "system/c", "current")
	if _, err = os.Stat(filepath.Join(root, "system/b")); !os.IsNotExist(err) {
		t.Fatal("new file remains")
	}
}
