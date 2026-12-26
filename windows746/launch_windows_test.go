package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func TestElevation(t *testing.T) {
	if !needsElevation(&os.PathError{Op: "fork/exec", Path: "L2.exe", Err: syscall.Errno(740)}) || needsElevation(nil) || needsElevation(syscall.Errno(5)) {
		t.Fatal("unexpected fallback")
	}
	if unsafe.Sizeof(shellInfo{}) != 112 || unsafe.Offsetof(shellInfo{}.Process) != 104 {
		t.Fatal("Windows x64 shell ABI mismatch")
	}
}
func TestShellLaunch(t *testing.T) {
	exe := os.Getenv("TEST_HELPER")
	if exe == "" {
		t.Skip("requires local test helper")
	}
	d := t.TempDir()
	if err := shellExecute(exe, d, "open"); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(filepath.Join(d, "done.txt")); e != nil || string(b) != "-windowed" {
		t.Fatal(e, string(b))
	}
}
