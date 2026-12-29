//go:build localdev && unix

package localha

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestNoPromotionOnAmbiguousFailure(t *testing.T) {
	dir := t.TempDir()
	n := node{pid: os.Getpid(), dir: dir}
	if n.gone() {
		t.Fatal("missing PID file authorized promotion with live PID")
	}
	if err := os.WriteFile(filepath.Join(dir, "postmaster.pid"), []byte(fmt.Sprintln(os.Getpid())), 0600); err != nil {
		t.Fatal(err)
	}
	if !n.same() {
		t.Fatal("live PID not recognized")
	}
	n.pid = 2147483647
	if n.same() || n.gone() {
		t.Fatal("changed PID authorized takeover")
	}
	if err := promote(t.Context(), []node{n, n}); err == nil {
		t.Fatal("no downstream reserve")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ready(ctx, []node{n, n}, "test"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRefuseRemoteAndDuplicateNodes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "postmaster.pid"), []byte("123\nunused\n0\n33333\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dsn := range []string{"postgres://u@remote:33333/db?sslmode=disable", "postgres://u@127.0.0.1:33333/db?sslmode=disable&host=remote", "postgres://u@127.0.0.1:33333/db?sslmode=disable"} {
		if err := Run(t.Context(), []string{dir, dir, dir}, dsn, nil); err == nil {
			t.Fatal("accepted unsafe configuration")
		}
	}
}

func TestForegroundLifecycle(t *testing.T) {
	n := node{pid: os.Getpid(), dir: t.TempDir(), dsn: "local-writer"}
	t.Setenv("DATABASE_URL", "old")
	if err := serve(t.Context(), n, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `test "$DATABASE_URL" = local-writer`)
	}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	var cmd *exec.Cmd
	err := serve(ctx, n, func(ctx context.Context) *exec.Cmd { cmd = exec.CommandContext(ctx, "sleep", "30"); return cmd }, nil)
	if err == nil || ctx.Err() == nil || cmd.ProcessState == nil {
		t.Fatal("cancelled game not reaped", err)
	}
}

func TestRebuildVerificationFailurePreservesOldData(t *testing.T) {
	root := t.TempDir()
	old := node{dir: filepath.Join(root, "old"), pid: 2147483647}
	active := node{dir: filepath.Join(root, "source"), pid: os.Getpid()}
	for _, dir := range []string{old.dir, filepath.Join(active.dir, "pg_tblspc")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(active.dir, "postmaster.pid"), fmt.Sprintln(active.pid))
	original := filepath.Join(old.dir, "PG_VERSION")
	write(original, "17")
	write(filepath.Join(root, "pg_basebackup"), "#!/bin/sh\nexit 0\n")
	write(filepath.Join(root, "pg_verifybackup"), "#!/bin/sh\nexit 42\n")
	t.Setenv("PATH", root)
	if _, err := rebuild(t.Context(), old, active, active, "solo"); err == nil || err.Error() != "pg_verifybackup failed: exit status 42" {
		t.Fatal("unexpected verification result", err)
	}
	if err := restartReplica(t.Context(), &old); !os.IsNotExist(err) {
		t.Fatal("unguarded restart", err)
	}
	data, err := os.ReadFile(original)
	if err != nil || string(data) != "17" {
		t.Fatal("original lost", err)
	}
}

func TestRefuseReactivatedWriter(t *testing.T) {
	old := node{dir: t.TempDir(), pid: os.Getpid()}
	stage := t.TempDir()
	if e := os.WriteFile(filepath.Join(stage, "standby.signal"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if err := replace(old, stage, filepath.Join(t.TempDir(), "archive")); err == nil {
		t.Fatal("live directory replaced")
	}
}
