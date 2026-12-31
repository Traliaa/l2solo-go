package interlude

import (
	"context"
	"net"
	"testing"

	"l2solo/internal/login"
)

func TestWorldDisconnectBoundary(t *testing.T) {
	g := &Game{active: map[string]bool{"bot": true}, pending: map[string]pass{}}
	other := &Game{active: map[string]bool{}, pending: map[string]pass{}}
	dir := new(login.Directory)
	issue := func(game *Game, user string) []byte {
		key := make([]byte, 8)
		p := game.Issue(user, dir, key)
		if len(p) != 9 {
			t.Fatal("cannot issue", user)
		}
		return packet{}.bytes(p[5:]...).bytes(p[1:5]...).bytes(key...)
	}
	server, peer := net.Pipe()
	defer func() { _ = peer.Close() }()
	defer func() { _ = server.Close() }()
	c := &worldConnection{conn: server, done: make(chan struct{})}
	if g.redeem("alice", issue(g, "alice"), c) != dir {
		t.Fatal("redeem")
	}
	old := issue(g, "bob")
	intact := issue(other, "bob")
	clients := g.disconnectClients()
	if len(clients) != 1 || clients[0] != c || !g.active["bot"] || !g.active["alice"] {
		t.Fatal("snapshot")
	}
	if g.take("bob", old) != nil || other.take("bob", intact) != dir {
		t.Fatal("ticket scope")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if savedClients(ctx, clients) {
		t.Fatal("reported before saving")
	}
	g.releaseClient("alice", c)
	if !savedClients(context.Background(), clients) || g.take("alice", issue(g, "alice")) != dir {
		t.Fatal("login after save")
	}
	if len(g.connections) != 0 {
		t.Fatal("leaked client")
	}
}

func TestWorldSaveFailure(t *testing.T) {
	c := &worldConnection{done: make(chan struct{}), failed: true}
	close(c.done)
	if savedClients(context.Background(), []*worldConnection{c}) {
		t.Fatal("failed save reported as successful")
	}
}

func TestPopulationPauseAndExplicitResume(t *testing.T) {
	var p populationControl
	defer p.stop()
	// No game or bots. A fake runner records whether cleanup finished.
	runs := 0
	run := func(ctx context.Context) { <-ctx.Done(); runs++ }
	ctx := t.Context()
	p.reconcile(ctx, true, true, run)
	p.reconcile(ctx, false, false, run)
	if p.cancel != nil {
		t.Fatal("started paused or disabled population")
	}
	p.reconcile(ctx, false, true, run)
	p.reconcile(ctx, false, true, run)
	p.reconcile(ctx, true, true, run)
	if runs != 1 || p.cancel != nil {
		t.Fatal("pause did not join the only runner")
	}
	p.reconcile(ctx, true, true, run)
	p.reconcile(ctx, false, true, run)
	p.stop()
	if runs != 2 {
		t.Fatal("resume")
	}
}

func TestSessionSaveWaitIsBounded(t *testing.T) {
	finished := &worldConnection{done: make(chan struct{})}
	close(finished.done)
	stalled := &worldConnection{done: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if savedClients(ctx, []*worldConnection{finished, stalled}) {
		t.Fatal("unconfirmed save counted as successful")
	}
	close(stalled.done)
	if !savedClients(t.Context(), []*worldConnection{finished, stalled}) {
		t.Fatal("timeout prevented later cleanup")
	}
}
