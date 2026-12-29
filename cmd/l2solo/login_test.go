package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"l2solo/internal/login"
)

func testPlayerLogin(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := t.Context()
	s, err := login.New(db)
	if err != nil {
		t.Fatal(err)
	}
	pw := []byte("only-for-tests")
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	authenticate := func() login.Session {
		t.Helper()
		session, err := s.Authenticate(ctx, "Alice", pw)
		if err != nil || session.Key == "" {
			t.Fatal("login", err)
		}
		return session
	}
	deny := func(want, got error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
	deny(login.ErrDenied, s.Register(ctx, "a b", pw))
	deny(login.ErrDenied, s.Register(ctx, "alice", nil))
	deny(login.ErrDenied, s.Register(ctx, "alice", []byte(strings.Repeat("x", 73))))
	stop, cancel := context.WithCancel(ctx)
	cancel()
	deny(context.Canceled, s.Register(stop, "alice", pw))
	_, err = s.Authenticate(ctx, "alice", pw)
	deny(login.ErrDenied, err)
	if err := s.Register(ctx, "ALICE", pw); err != nil {
		t.Fatal(err)
	}
	deny(login.ErrDuplicate, s.Register(ctx, "alice", pw))
	if got := authenticate(); got.Servers == nil || len(got.Servers) != 0 {
		t.Fatal("expected empty server list")
	}
	exec("INSERT INTO game_servers(id,name,address,port,online) VALUES (9,'B','192.0.2.9',7778,false),(3,'A','192.0.2.3',7777,true)")
	_, err = s.Authenticate(ctx, "Alice", []byte("wrong-password"))
	deny(login.ErrDenied, err)
	first := authenticate()
	if len(first.Servers) != 2 || first.Servers[0].ID != 3 || first.Servers[0].Address != "192.0.2.3" || !first.Servers[0].Online || first.Servers[1].Online {
		t.Fatal(first.Servers)
	}
	second := authenticate()
	_, err = s.Select(ctx, first.Key, 3)
	deny(login.ErrSession, err)
	for _, id := range []int32{0, 7, 9} {
		_, err = s.Select(ctx, second.Key, id)
		deny(login.ErrSession, err)
	}
	ticket, err := s.Select(ctx, second.Key, 3)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Select(ctx, second.Key, 3)
	deny(login.ErrSession, err)
	_, err = s.Redeem(ctx, ticket, 9)
	deny(login.ErrSession, err)
	exec("UPDATE player_accounts SET disabled=true")
	_, err = s.Redeem(ctx, ticket, 3)
	deny(login.ErrSession, err)
	_, err = s.Authenticate(ctx, "alice", pw)
	deny(login.ErrDenied, err)
	exec("UPDATE player_accounts SET disabled=false")
	results := make(chan error, 8)
	for range 8 {
		go func() {
			name, err := s.Redeem(ctx, ticket, 3)
			if err == nil && name != "alice" {
				err = errors.New("wrong principal")
			}
			results <- err
		}()
	}
	wins := 0
	for range 8 {
		if e := <-results; e == nil {
			wins++
		} else {
			deny(login.ErrSession, e)
		}
	}
	if wins != 1 {
		t.Fatalf("%d successful redemptions", wins)
	}
	last := authenticate()
	exec("UPDATE player_sessions SET expires_at=now()-interval '1 second'")
	_, err = s.Select(ctx, last.Key, 3)
	deny(login.ErrSession, err)
	_, err = s.Authenticate(ctx, "alice", pw)
	deny(login.ErrDenied, err)
	exec("UPDATE player_accounts SET window_start=now()-interval '61 seconds'")
	fresh := authenticate()
	expired, err := s.Select(ctx, fresh.Key, 3)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE player_sessions SET expires_at=now()-interval '1 second'")
	_, err = s.Redeem(ctx, expired, 3)
	deny(login.ErrSession, err)
}
