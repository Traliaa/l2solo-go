package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/login"
	"l2solo/internal/storage"
	"l2solo/internal/world"
)

func runWorld(ctx context.Context, db *sql.DB) error {
	probe, done := context.WithTimeout(ctx, 3*time.Second)
	q := storage.New(db)
	_, err := q.Avatars(probe, "")
	if err == nil {
		_, err = q.VisibleCreatures(probe, storage.VisibleCreaturesParams{})
	}
	done()
	if err != nil {
		return errors.New("world storage unavailable, check grants and run migrate")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:19090")
	if err != nil {
		return err
	}
	slog.Info("local world listening", "address", ln.Addr())
	return serveWorld(ctx, db, ln)
}

func serveWorld(parent context.Context, db *sql.DB, ln net.Listener) error {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	defer func() { _ = ln.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	auth, err := login.New(db)
	if err != nil {
		return err
	}
	slots := make(chan struct{}, 100)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case slots <- struct{}{}:
			wg.Go(func() {
				defer func() { <-slots; _ = c.Close() }()
				interrupt := context.AfterFunc(ctx, func() { _ = c.Close() })
				defer interrupt()
				play(ctx, db, auth, c)
			})
		default:
			_ = c.Close()
		}
	}
}

func play(ctx context.Context, db *sql.DB, auth *login.Service, c net.Conn) {
	in := bufio.NewScanner(c)
	in.Buffer(make([]byte, 512), 512)
	out := json.NewEncoder(c)
	if c.SetDeadline(time.Now().Add(15*time.Second)) != nil || !in.Scan() {
		return
	}
	user, password, ok := strings.Cut(in.Text(), " ")
	if !ok {
		return
	}
	timeout, done := context.WithTimeout(ctx, 5*time.Second)
	session, err := auth.Authenticate(timeout, user, []byte(password))
	done()
	if err != nil {
		if !errors.Is(err, login.ErrDenied) && !errors.Is(err, login.ErrBusy) {
			slog.Warn("world login unavailable")
		}
		_ = out.Encode(world.Reply{Error: "login_failed"})
		return
	}
	digest := sha256.Sum256([]byte(session.Key))
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		if storage.New(db).LeaveWorld(cleanup, digest[:]) != nil {
			slog.Warn("world session cleanup failed")
		}
	}()
	limit := rate.NewLimiter(5, 10)
	for line := "list"; line != "quit"; line = in.Text() {
		if err := limit.Wait(ctx); err != nil {
			return
		}
		action, finish := context.WithTimeout(ctx, 3*time.Second)
		reply, err := world.Act(action, db, digest[:], line)
		finish()
		if err != nil {
			slog.Warn("world command failed")
			_ = out.Encode(world.Reply{Error: "unavailable"})
			return
		}
		if c.SetWriteDeadline(time.Now().Add(3*time.Second)) != nil || out.Encode(reply) != nil || reply.Error == "expired" {
			return
		}
		if c.SetReadDeadline(time.Now().Add(90*time.Second)) != nil || !in.Scan() {
			return
		}
	}
}
