package interlude

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

type LoginRouter interface {
	List([]storage.InterludeServersRow) ([]byte, error)
	Ticket([]storage.InterludeServersRow, byte, string, *login.Directory, []byte) []byte
}

type listener struct {
	key      *serverKey
	initial  blockCipher
	accounts *login.Service
	worlds   LoginRouter
}

// Worlds routes a login only to the live endpoint matching the database row.
// Each Game owns its own tickets. Removing it also invalidates pending tickets.
type Worlds struct {
	mu   sync.RWMutex
	live map[int32]*route
}

type route struct {
	row   storage.InterludeServersRow
	issue func(string, *login.Directory, []byte) []byte
}

// Attach publishes only a ready world. A stale detach cannot remove a new instance.
func (w *Worlds) Attach(row storage.InterludeServersRow, issue func(string, *login.Directory, []byte) []byte) (func(), error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.live == nil {
		w.live = make(map[int32]*route)
	}
	if w.live[row.ID] != nil || issue == nil {
		return nil, errors.New("invalid or duplicate world")
	}
	r := &route{row, issue}
	w.live[row.ID] = r
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.live[row.ID] == r {
			delete(w.live, row.ID)
		}
	}, nil
}

func (w *Worlds) Online() []int32 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	ids := make([]int32, 0, len(w.live))
	for id := range w.live {
		ids = append(ids, id)
	}
	return ids
}

func (w *Worlds) List(rows []storage.InterludeServersRow) ([]byte, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return encodeList(rows, w.live)
}

func (w *Worlds) Ticket(rows []storage.InterludeServersRow, id byte, user string, d *login.Directory, key []byte) []byte {
	w.mu.RLock()
	r := w.live[int32(id)]
	w.mu.RUnlock()
	// IPC for one world must never hold the directory lock.
	if r != nil {
		for _, row := range rows {
			if row == r.row {
				return r.issue(user, d, key)
			}
		}
	}
	return nil
}

func Serve(ctx context.Context, ln net.Listener, accounts *login.Service) error {
	return new(Worlds).Login(ctx, ln, accounts)
}

func (w *Worlds) Login(ctx context.Context, ln net.Listener, accounts *login.Service) error {
	return ServeLogin(ctx, ln, accounts, w)
}

func ServeLogin(ctx context.Context, ln net.Listener, accounts *login.Service, w LoginRouter) error {
	defer func() { _ = ln.Close() }()
	limit, err := connectionLimit("LOGIN_MAX_CONNECTIONS")
	if err != nil {
		return err
	}
	key, err := generateKey()
	if err != nil {
		return err
	}
	initial, err := legacyCipher(initKey[:])
	if err != nil {
		return err
	}
	srv := listener{key, initial, accounts, w}
	return accept(ctx, ln, "login", limit, srv.handle)
}

// Host returns only after connections have drained and character saves finished.
func (g *Game) Host(parent context.Context, loginAddr net.Addr, ready func()) error {
	limit, err := connectionLimit("GAME_MAX_CONNECTIONS")
	if err != nil {
		return err
	}
	groups, err := g.localGroups(loginAddr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if groups != nil {
		if err := g.prepareLocalLoot(ctx); err != nil {
			return err
		}
	}
	if err := g.restoreVisible(ctx); err != nil {
		return err
	}
	if groups == nil && (g.controls != nil || g.populationEnabled()) {
		if g.trioEnabled() {
			g.dialogue = make(chan botQuestion, 3)
			stopped := make(chan struct{})
			go func() { defer close(stopped); g.serveDialogue(ctx) }()
			defer func() { cancel(); <-stopped }()
		}
		done := make(chan struct{})
		go func() { defer close(done); g.manageSessions(ctx) }()
		defer func() { cancel(); <-done }()
	}
	ready()
	if groups == nil {
		return accept(ctx, g.ln, "game", limit, g.handle)
	}
	done := make(chan error, 2)
	go func() { done <- groups(ctx) }()
	go func() { done <- accept(ctx, g.ln, "game", limit, g.handle) }()
	first := <-done
	cancel()
	return errors.Join(first, <-done)
}

// Run preserves the single-world entry point for local simulations.
func Run(parent context.Context, ln net.Listener, accounts *login.Service, game *Game) error {
	if game == nil {
		return Serve(parent, ln, accounts)
	}
	defer func() { _ = game.ln.Close() }()
	defer func() { _ = ln.Close() }()
	for _, key := range []string{"LOGIN_MAX_CONNECTIONS", "GAME_MAX_CONNECTIONS"} {
		if _, err := connectionLimit(key); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var worlds Worlds
	done := make(chan error, 2)
	detach, err := worlds.Attach(game.server, game.Issue)
	if err != nil {
		return err
	}
	defer detach()
	go func() { done <- game.Host(ctx, ln.Addr(), func() {}) }()
	go func() { done <- worlds.Login(ctx, ln, accounts) }()
	first := <-done
	cancel()
	return errors.Join(first, <-done)
}

func accept(parent context.Context, ln net.Listener, endpoint string, maxConnections int, handle func(context.Context, net.Conn, *connectionTrace) error) error {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	defer func() { _ = ln.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	limit := rate.NewLimiter(20, 40)
	slots := make(chan struct{}, maxConnections)
	slog.Info("Interlude endpoint ready", "address", ln.Addr())
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if !limit.Allow() {
			_ = conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			wg.Go(func() {
				defer func() { <-slots; _ = conn.Close() }()
				closeOnStop := context.AfterFunc(ctx, func() { _ = conn.Close() })
				defer closeOnStop()
				trace := startTrace(endpoint)
				err := handle(ctx, conn, trace)
				trace.finish(ctx, err)
			})
		default:
			_ = conn.Close()
		}
	}
}

func (s *listener) handle(ctx context.Context, c net.Conn, trace *connectionTrace) error {
	var secret [16]byte
	var nonce [4]byte
	rand.Read(secret[:])
	rand.Read(nonce[:])
	cipher, err := legacyCipher(secret[:])
	if err != nil {
		return err
	}
	if err := c.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	if err := send(c, s.initial, s.key.initPacket(le.Uint32(nonce[:]), secret), true); err != nil {
		return err
	}
	fail := func(reason byte, result string) error {
		trace.result = result
		return send(c, cipher, []byte{1, reason}, false)
	}
	trace.stage = "gameguard"
	p, err := readPacket(c, cipher)
	if err != nil {
		return err
	}
	if len(p) < 21 || p[0] != 7 || subtle.ConstantTimeCompare(p[1:5], nonce[:]) != 1 {
		return fail(0x15, "invalid_request")
	}
	gg := make([]byte, 21)
	gg[0] = 11
	copy(gg[1:], nonce[:])
	if err := send(c, cipher, gg, false); err != nil {
		return err
	}
	if err := c.SetDeadline(time.Now().Add(2 * time.Minute)); err != nil {
		return err
	}
	trace.stage = "credentials"
	p, err = readPacket(c, cipher)
	if err != nil {
		return err
	}
	user, pw, err := s.key.credentials(p)
	if err != nil {
		return fail(2, "invalid_packet")
	}
	trace.stage = "authentication"
	auth, stop := context.WithTimeout(ctx, 5*time.Second)
	directory, err := s.accounts.OpenDirectory(auth, user, pw)
	clear(pw)
	stop()
	if errors.Is(err, login.ErrDenied) {
		return fail(2, "denied")
	}
	if errors.Is(err, login.ErrBusy) {
		return fail(15, "busy")
	}
	if err != nil {
		trace.log.Warn("Interlude authentication unavailable")
		return fail(1, "unavailable")
	}
	ok := make([]byte, 49)
	ok[0] = 3
	rand.Read(ok[1:9])
	le.PutUint32(ok[17:], 0x3ea)
	if err := c.SetDeadline(time.Now().Add(2 * time.Minute)); err != nil {
		return err
	}
	if err := send(c, cipher, ok, false); err != nil {
		return err
	}
	trace.stage = "directory"
	trace.log.Info("Interlude authenticated")
	for range 8 {
		p, err = readPacket(c, cipher)
		if err != nil {
			return err
		}
		if len(p) < 9 || subtle.ConstantTimeCompare(ok[1:9], p[1:9]) != 1 {
			return fail(0x15, "invalid_request")
		}
		if p[0] != 5 && p[0] != 2 {
			return fail(0x15, "invalid_request")
		}
		query, done := context.WithTimeout(ctx, 3*time.Second)
		rows, err := directory.Servers(query)
		done()
		if errors.Is(err, login.ErrDenied) {
			return fail(0x15, "invalid_request")
		}
		if err != nil {
			trace.log.Warn("Interlude directory unavailable")
			return fail(1, "unavailable")
		}
		if p[0] == 2 {
			var play []byte
			if len(p) >= 10 {
				play = s.worlds.Ticket(rows, p[9], strings.ToLower(user), directory, ok[1:9])
			}
			if play == nil {
				trace.result = "server_unavailable"
				return send(c, cipher, []byte{6, 0x10}, false)
			}
			trace.stage = "play_ticket"

			return send(c, cipher, play, false)
		}
		list, err := s.worlds.List(rows)
		if err != nil {
			return fail(1, "unavailable")
		}
		if err := send(c, cipher, list, false); err != nil {
			return err
		}
		trace.log.Info("Interlude directory sent", "count", len(rows))
	}
	trace.result = "request_limit"
	return nil
}
