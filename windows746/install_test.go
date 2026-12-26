package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetup(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"animations", "maps", "music", "sounds", "staticmeshes", "systextures", "textures", "system"} {
		if e := os.Mkdir(filepath.Join(root, d), 0755); e != nil {
			t.Fatal(e)
		}
	}
	original := filepath.Join(root, "system", "l2.ini")
	if e := os.WriteFile(original, []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	if install(root, []byte("bad")) == nil {
		t.Fatal("unverified archive")
	}
	if err := run(root); err == nil {
		t.Fatal("missing map")
	}
	if os.Getenv("TEST_PACKAGE") == "" {
		t.Skip("set TEST_PACKAGE to check installation")
	}
	b, err := os.ReadFile(os.Getenv("TEST_PACKAGE"))
	if err != nil {
		t.Fatal(err)
	}
	if err = install(root, b); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "Solo746")
	if err = check(dir); err != nil {
		t.Fatal(err)
	}
	if install(root, b) == nil {
		t.Fatal("overwrote installation")
	}
	extra := filepath.Join(dir, "system", "extra.dll")
	if err := os.WriteFile(extra, []byte("extra"), 0600); err != nil {
		t.Fatal(err)
	}
	if check(dir) == nil {
		t.Fatal("accepted unknown DLL")
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	dll := filepath.Join(dir, "system", "ALAudio.dll")
	saved, err := os.ReadFile(dll)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dll, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if check(dir) == nil {
		t.Fatal("accepted modified DLL")
	}
	if err := os.WriteFile(dll, saved, 0600); err != nil {
		t.Fatal(err)
	}
	if err := check(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "system", "l2.ini"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if check(dir) == nil {
		t.Fatal("accepted modified INI")
	}
	if old, err := os.ReadFile(original); err != nil || string(old) != "original" {
		t.Fatal("original modified")
	}
}
func TestRemotePatch(t *testing.T) {
	if os.Getenv("CHECK_SOURCE") == "" {
		t.Skip("live test")
	}
	b, e := archive(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if hash(b) != patchSHA {
		t.Fatal("source changed")
	}
}
