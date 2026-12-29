package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"l2solo/internal/worlddb"
)

var errHandedOff = errors.New("management passed to standby")

type standbyConfig struct{ DSN, Password string }

// The write end is never inherited by workers. A clean shutdown sends an
// explicit marker. EOF without that marker means the owner disappeared.
func standbyLoop(ctx context.Context, cfg *pgx.ConnConfig, done chan<- struct{}) {
	defer close(done)
	for ctx.Err() == nil {
		err := watchStandby(ctx, cfg)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("replacing lost standby", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func watchStandby(ctx context.Context, cfg *pgx.ConnConfig) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "supervisor-standby")
	cmd.Env = workerEnv()
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	if err = cmd.Start(); err != nil {
		return err
	}
	enc := json.NewEncoder(input)
	if err = enc.Encode(standbyConfig{cfg.ConnString(), cfg.Password}); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	slog.Info("supervisor standby armed", "pid", cmd.Process.Pid)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return err
	case <-ctx.Done():
		if errors.Is(context.Cause(ctx), errHandedOff) {
			return nil
		}
		_ = enc.Encode("stop")
		_ = input.Close()
		select {
		case err := <-exited:
			return err
		case <-time.After(4 * time.Second):
			_ = cmd.Process.Kill()
			return <-exited
		}
	}
}

func runStandby() error {
	var config standbyConfig
	dec := json.NewDecoder(os.Stdin)
	if dec.Decode(&config) != nil {
		return errors.New("invalid standby configuration")
	}
	var marker string
	err := dec.Decode(&marker)
	if err == nil && marker == "stop" {
		return nil
	}
	if !errors.Is(err, io.EOF) {
		return errors.New("invalid supervisor shutdown marker")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cfg, err := pgx.ParseConfig(config.DSN)
	if err != nil {
		return errors.New("invalid standby database config")
	}
	cfg = worlddb.Writer(cfg)
	cfg.Password = config.Password
	cfg.ConnectTimeout = 3 * time.Second
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	defer func() { _ = db.Close() }()
	slog.Warn("supervisor lost, acquiring management lock", "pid", os.Getpid())
	retryTakeover(ctx, func() error { return runInterlude(ctx, db, cfg) })
	return nil
}

// The previous session's advisory lock can outlive the supervisor. Only
// PostgreSQL decides when this standby may adopt the running workers.
func retryTakeover(ctx context.Context, acquire func() error) {
	for attempt := 1; ctx.Err() == nil; attempt++ {
		err := acquire()
		if err == nil || errors.Is(err, errHandedOff) || ctx.Err() != nil {
			return
		}
		// Keep recovery fast but limit repeated warnings during long outages.
		if (attempt-1)%30 == 0 {
			slog.Warn("supervisor takeover delayed", "attempt", attempt, "lock_busy", errors.Is(err, errManagerActive), "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
