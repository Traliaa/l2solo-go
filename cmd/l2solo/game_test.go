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
	for i := 1; i <= 9; i++ {
		r := a("move east", "")
		if r.Self == nil || int(r.Self.X) != i || (len(r.Nearby) == 1) != (i <= 8) {
			t.Fatal("movement", i)
		}
	}
	if len(b("look", "").Nearby) != 0 {
		t.Fatal("outside radius")
	}
	stop()
	address, stop = start()
	defer stop()
	a = connect()
	if r := a("summer fixture-only", ""); r.Characters == nil || len(*r.Characters) != 4 {
		t.Fatal("restart roster")
	}
	if r := a("enter ember", ""); r.Self == nil || r.Self.X != 9 {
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
