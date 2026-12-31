package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type fakeWipeTx struct {
	digest                           string
	applyErr, commitErr, rollbackErr error
	calls, commits, rollbacks        int
}

func (tx *fakeWipeTx) apply(_ context.Context, id int32, port int, actor, expected string) (int64, string, error) {
	tx.calls++
	if id != 2 || port != 7778 || actor != "operator" {
		return 0, "", errUnsafeWipe
	}
	return 500, tx.digest, tx.applyErr
}
func (tx *fakeWipeTx) Commit() error   { tx.commits++; return tx.commitErr }
func (tx *fakeWipeTx) Rollback() error { tx.rollbacks++; return tx.rollbackErr }

func TestWipeTransaction(t *testing.T) {
	digest := strings.Repeat("a", 64)
	failure := errors.New("failure")
	for _, tc := range []struct {
		name, expected                  string
		tx                              fakeWipeTx
		lost, canceled, success, commit bool
	}{
		{name: "preview", tx: fakeWipeTx{digest: digest}, success: true},
		{name: "rollback failure", tx: fakeWipeTx{digest: digest, rollbackErr: failure}},
		{name: "execute", expected: digest, tx: fakeWipeTx{digest: digest}, success: true, commit: true},
		{name: "changed", expected: digest, tx: fakeWipeTx{digest: strings.Repeat("b", 64)}},
		{name: "worker appeared", expected: digest, tx: fakeWipeTx{digest: digest}, lost: true},
		{name: "verification failure", expected: digest, tx: fakeWipeTx{applyErr: failure}},
		{name: "canceled", expected: digest, tx: fakeWipeTx{digest: digest}, canceled: true},
		{name: "unknown commit", expected: digest, tx: fakeWipeTx{digest: digest, commitErr: failure}, commit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			n, fp, err := runWorldWipe(ctx, &tc.tx, func() bool { return !tc.lost }, 2, 7778, "operator", tc.expected)
			if tc.tx.calls != 1 || tc.tx.commits+tc.tx.rollbacks != 1 || (tc.tx.commits == 1) != tc.commit {
				t.Fatal(tc.tx)
			}
			if (err == nil) != tc.success || tc.success && (n != 500 || fp != digest) || !tc.success && (n != 0 || fp != "") {
				t.Fatalf("count=%d digest=%q err=%v", n, fp, err)
			}
		})
	}
}

// Catch schema drift without loading a world or connecting to PostgreSQL.
func TestWorldWipeManifest(t *testing.T) {
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		return strings.Split(string(b), "-- +goose Down")[0]
	}
	wipe := read("../../migrations/081_world_wipe.sql")
	names := regexp.MustCompile("(?s)names text\\[\\]:=ARRAY\\[(.*?)\\];").FindString(wipe)
	if strings.Contains(names, "gm_events") || strings.Contains(wipe, "TRUNCATE ") || strings.Contains(wipe, "RESTART IDENTITY") {
		t.Fatal("unsafe wipe scope")
	}
	create := regexp.MustCompile(`(?is)CREATE TABLE (?:IF NOT EXISTS )?(?:public\.)?interlude_([a-z_]+)\s*\((.*?)\n\);`)
	fk := regexp.MustCompile(`(?i)REFERENCES (?:public\.)?interlude_([a-z_]+)`)
	for _, file := range files {
		if filepath.Base(file) > "073_bot_aid_memory.sql" {
			continue
		}
		for _, m := range create.FindAllStringSubmatch(read(file), -1) {
			if m[1] == "gm_events" {
				continue
			}
			child := strings.Index(names, "'"+m[1]+"'")
			if child < 0 {
				t.Fatalf("missing %s", m[1])
			}
			for _, ref := range fk.FindAllStringSubmatch(m[2], -1) {
				parent := strings.Index(names, "'"+ref[1]+"'")
				if parent < 0 || parent >= child {
					t.Fatalf("restore %s before %s", ref[1], m[1])
				}
			}
		}
	}
	if strings.Count(names, "'") != 52 {
		t.Fatal("unexpected manifest", names)
	}
	for _, table := range []string{"bot_errands", "bot_clan_issues", "bot_aid_memory"} {
		if !strings.Contains(wipe, "'public."+table+"'") {
			t.Fatal("missing world 1 table", table)
		}
	}
}

func TestWipeRegistryBoundaries(t *testing.T) {
	b, err := os.ReadFile("../../migrations/081_world_wipe.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(b), "-- +goose Down")
	_, resume, found := strings.Cut(up, "CREATE FUNCTION public.world_wipe_resume_bots(")
	resume, _, _ = strings.Cut(resume, "REVOKE ALL ON FUNCTION public.world_wipe_resume_bots(integer)")
	if !found || strings.Contains(resume, "world_one_qa") || strings.Contains(resume, "world_wipe_rows") || strings.Contains(resume, "INSERT INTO public.player_accounts") {
		t.Fatal("resume crossed identity or backup boundary")
	}
	for _, required := range []string{"slot::integer AS slot", "WHERE actor IS NULL ORDER BY slot", "IF NOT paused_now THEN CONTINUE", "WHERE slot=$2 AND actor IS NULL", "IF NOT FOUND THEN RAISE EXCEPTION 'Missing population profile'", "OLD.paused AND NOT NEW.paused", "OLD.action=''resume'' AND NEW.action=''resume''"} {
		if !strings.Contains(up, required) {
			t.Errorf("missing resume guard %q", required)
		}
	}
	for _, required := range []string{"IF src='public.world_one_qa' THEN\n    CONTINUE", "k.confdeltype='n'", "IF n<>5 OR trusted<>5", "profile_revision,prior_pause,control_state,p_actor,summary", "ON CONFLICT(server_id) DO UPDATE SET paused=true", "REVOKE ALL ON FUNCTION public.world_wipe(integer,integer,text,text) FROM PUBLIC"} {
		if !strings.Contains(up, required) {
			t.Errorf("missing wipe guard %q", required)
		}
	}
}

func TestWipeControlGuards(t *testing.T) {
	b, err := os.ReadFile("../../migrations/081_world_wipe.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	if strings.Contains(sql, "AND NOT online") {
		t.Fatal("legacy online overrides current heartbeat")
	}
	for _, required := range []string{"AND NOT wanted AND runtime_state='offline'", "reported_at>clock_timestamp()-interval '15 seconds'", "reported_at<=clock_timestamp()", "c.status=''queued'' AND c.requested_at>clock_timestamp()-interval ''15 seconds''", "c.status=''saving'' AND c.requested_at>clock_timestamp()-interval ''2 minutes''", "WHERE c.server_id=$1 FOR UPDATE NOWAIT", "IF bad THEN RAISE EXCEPTION 'World control pending'", "THEN ''failed'' ELSE c.status END", "control_state,p_actor,summary"} {
		if !strings.Contains(sql, required) {
			t.Errorf("missing control guard %q", required)
		}
	}
	_, resume, _ := strings.Cut(sql, "CREATE FUNCTION public.world_wipe_resume_bots(")
	if strings.Contains(resume, "settings->>") || strings.Contains(resume, "UPDATE public.bot_profile") ||
		!strings.Contains(resume, "INSERT INTO %I.interlude_characters") {
		t.Fatal("resume must bind empty slots without reading or changing the enabled setting")
	}
}

func TestWipeRejectIncompleteRecovery(t *testing.T) {
	a := new(console)
	for _, id := range []int64{0, 1} {
		if err := a.restoreWorldWipe(t.Context(), 1, "operator", id, ""); !errors.Is(err, errUnsafeWipe) {
			t.Fatalf("restore %d without digest: %v", id, err)
		}
	}
}
