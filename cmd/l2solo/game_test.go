package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"l2solo/internal/login"
	"l2solo/internal/world"
)

func testWorld(t *testing.T, db *sql.DB) {
	t.Helper()
	auth, err := login.New(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"summer", "winter"} {
		if err := auth.Register(t.Context(), user, []byte("fixture-only")); err != nil {
			t.Fatal(err)
		}
	}
	start := func() (string, func()) {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- serveWorld(ctx, db, ln) }()
		return ln.Addr().String(), func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("shutdown timeout")
			}
		}
	}
	address, stop := start()
	connect := func() func(string, string) world.Reply {
		c, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		dec := json.NewDecoder(c)
		return func(line, want string) world.Reply {
			t.Helper()
			if err := c.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintln(c, line); err != nil {
				t.Fatal(err)
			}
			var r world.Reply
			if err := dec.Decode(&r); err != nil {
				t.Fatal(err)
			}
			if r.Error != want {
				t.Fatalf("got error %q want %q", r.Error, want)
			}
			return r
		}
	}
	connect()("summer wrong-password", "login_failed")
	a, b := connect(), connect()
	if r := a("summer fixture-only", ""); r.Characters == nil || len(*r.Characters) != 0 {
		t.Fatal("initial roster")
	}
	b("winter fixture-only", "")
	a("move east", "invalid_move")
	a("attack flint 1", "not_entered")
	a("create !", "name")
	a("create ember", "")
	b("create ember", "taken_or_full")
	b("enter ember", "not_owned")
	b("create snow", "")
	b("enter snow", "")
	for _, name := range []string{"moss", "oak", "rain"} {
		a("create "+name, "")
	}
	a("create extra", "taken_or_full")
	if r := a("enter ember", ""); r.Self == nil || len(r.Nearby) != 1 || r.Nearby[0].Name != "snow" {
		t.Fatal("visibility")
	}
	a("enter oak", "already_entered")
	a("move 999", "invalid_move")
	a("attack flint -1", "invalid_attack")
	a("attack mire 1", "target_unavailable")
	if r := a("attack flint 1", ""); r.Self == nil || r.Self.Hp != 3 || len(r.Creatures) != 2 || r.Creatures[0].Hp != 2 || r.Creatures[0].Revision != 2 {
		t.Fatal("counterattack", r)
	}
	a("attack flint 1", "target_unavailable")
	b("attack flint 2", "")
	if r := a("attack flint 3", ""); r.Self == nil || r.Self.Xp != 5 || r.Self.Shards != 1 || r.Defeated != "flint" || len(r.Creatures) != 1 {
		t.Fatal("reward", r)
	}
	b("attack flint 4", "target_unavailable")
	if r := a("rest", ""); r.Self == nil || r.Self.Hp != 4 {
		t.Fatal("rest")
	}
	testFinalHit(t, db)
	a("move north", "")
	a("rest", "not_at_camp")
	a("move south", "")
	for i := 1; i <= 9; i++ {
		r := a("move east", "")
		if r.Self == nil || int(r.Self.X) != i || (len(r.Nearby) == 1) != (i <= 8) {
			t.Fatal("movement", i)
		}
	}
	if len(b("look", "").Nearby) != 0 {
		t.Fatal("outside radius")
	}
	saved := a("look", "").Self
	if saved == nil {
		t.Fatal("missing player")
	}
	stop()
	address, stop = start()
	defer stop()
	a = connect()
	if r := a("summer fixture-only", ""); r.Characters == nil || len(*r.Characters) != 4 {
		t.Fatal("restart roster")
	}
	if r := a("enter ember", ""); r.Self == nil || r.Self.X != 9 || r.Self.Xp != saved.Xp || r.Self.Shards != saved.Shards {
		t.Fatal("lost position")
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE avatars SET x=64 WHERE name='ember'"); err != nil {
		t.Fatal(err)
	}
	a("move east", "boundary")
	newer := connect()
	newer("summer fixture-only", "")
	a("move west", "expired")
	if r := newer("enter ember", ""); r.Self == nil || r.Self.X != 64 {
		t.Fatal("stale move")
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE player_accounts SET disabled=true,revision=revision+1 WHERE username='summer'"); err != nil {
		t.Fatal(err)
	}
	newer("look", "expired")
}

// Advance the spawn clock on the disposable database, then race two
// independent, already authenticated sessions for the last hit.
func testFinalHit(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, "UPDATE creatures SET available_at=now() WHERE name='flint'"); err != nil {
		t.Fatal(err)
	}
	var keys [2][]byte
	for i, name := range []string{"ember", "snow"} {
		if err := db.QueryRowContext(ctx, "SELECT digest FROM player_sessions WHERE avatar=$1", name).Scan(&keys[i]); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 2 {
		r, err := world.Act(ctx, db, keys[i], fmt.Sprintf("attack flint %d", 4+i))
		if err != nil || r.Error != "" {
			t.Fatal(r, err)
		}
	}
	type result struct {
		reply world.Reply
		err   error
	}
	start := make(chan struct{})
	done := make(chan result, 2)
	for _, key := range keys {
		go func() {
			<-start
			r, err := world.Act(ctx, db, key, "attack flint 6")
			done <- result{r, err}
		}()
	}
	close(start)
	wins, misses := 0, 0
	for range 2 {
		res := <-done
		if res.err != nil {
			t.Error(res.err)
		}
		if res.reply.Defeated == "flint" {
			wins++
		}
		if res.reply.Error == "target_unavailable" {
			misses++
		}
	}
	var xp, shards int
	if err := db.QueryRowContext(ctx, "SELECT sum(xp),sum(shards) FROM avatars WHERE name IN ('ember','snow')").Scan(&xp, &shards); err != nil {
		t.Fatal(err)
	}
	if wins != 1 || misses != 1 || xp != 10 || shards != 2 {
		t.Fatal(wins, misses, xp, shards)
	}
}
