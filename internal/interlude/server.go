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
)

type listener struct {
	key      *serverKey
	initial  blockCipher
	accounts *login.Service
	game     *Game
}

// Serve owns ln and drains all active connections at shutdown.
func Serve(parent context.Context, ln net.Listener, accounts *login.Service) error {
	return Run(parent, ln, accounts, nil)
}

// Run serves both endpoints in one process so play tickets never leave memory.
func Run(parent context.Context, ln net.Listener, accounts *login.Service, game *Game) error {
	defer func() { _ = ln.Close() }()
	if game != nil {
		defer func() { _ = game.ln.Close() }()
	}
	key, err := generateKey()
	if err != nil {
		return err
	}
	initial, err := legacyCipher(initKey[:])
	if err != nil {
		return err
	}
	srv := listener{key, initial, accounts, game}
	if game == nil {
		return accept(parent, ln, "login", srv.handle)
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	groups, err := game.localGroups(ln)
	if err != nil {
		return err
	}
	done := make(chan error, 3)
	if groups != nil {
		go func() { done <- groups(ctx) }()
	}
	go func() { done <- accept(ctx, game.ln, "game", game.handle) }()
	go func() { done <- accept(ctx, ln, "login", srv.handle) }()
	first := <-done
	cancel()
	if groups != nil {
		return errors.Join(first, <-done, <-done)
	}
	return errors.Join(first, <-done)
}

func accept(parent context.Context, ln net.Listener, endpoint string, handle func(context.Context, net.Conn, *connectionTrace) error) error {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	defer func() { _ = ln.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	limit := rate.NewLimiter(20, 40)
	slots := make(chan struct{}, 100)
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
		if p[0] == 2 && s.game == nil {
			trace.result = "server_unavailable"
			return send(c, cipher, []byte{6, 0x10}, false)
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
			if len(p) < 10 || !s.game.available(rows, p[9]) {
				trace.result = "server_unavailable"
				return send(c, cipher, []byte{6, 0x10}, false)
			}
			trace.stage = "play_ticket"
			play := s.game.issue(strings.ToLower(user), directory, ok[1:9])
			return send(c, cipher, play, false)
		}
		list, err := encodeList(rows, s.game)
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
