package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"l2solo/internal/interlude"
	"l2solo/internal/login"
	"l2solo/internal/worlddb"
)

func (m *worldManager) hostWorld(ctx context.Context, task *worldTask) error {
	row := task.row
	config := workerConfig{Dir: m.dir, Row: row, Bind: net.JoinHostPort(m.host, strconv.Itoa(int(row.Port))), LoginAddress: m.loginAddr, Observer: row.ID == m.primary}
	// A world that is already running need not queue behind a cold start.
	loading := false
	if _, err := m.dir.inspect(row.ID); missingWorker(err) {
		select {
		case m.loading <- struct{}{}:
			loading = true
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	release := func() {
		if loading {
			<-m.loading
			loading = false
		}
	}
	defer release()
	return m.monitor(ctx, config, func(info WorkerInfo) func() {
		release()
		m.processes.Store(row.ID, info)
		task.ready.Store(true)
		slog.Info("world started", "server", row.ID, "port", row.Port, "pid", info.PID)
		return func() {
			m.processes.Delete(row.ID)
		}
	})
}

func runWorker(id string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var config workerConfig
	if json.NewDecoder(os.Stdin).Decode(&config) != nil || config.Row.ID < 0 || config.Row.ID > 255 || strconv.Itoa(int(config.Row.ID)) != id || config.Dir == "" {
		return errors.New("invalid worker configuration")
	}
	control := newControl(ctx, cancel, config)
	closeControl, err := control.serve(config.Dir.socket(config.Row.ID))
	if err != nil {
		return err
	}
	defer closeControl()
	cfg, err := pgx.ParseConfig(config.DSN)
	if err != nil {
		return errors.New("invalid worker database config")
	}
	cfg = worlddb.Writer(cfg)
	cfg.Password = config.Password
	cfg.ConnectTimeout = 3 * time.Second
	accounts := stdlib.OpenDB(*cfg)
	defer func() { _ = accounts.Close() }()
	if config.Row.ID == 0 {
		accounts.SetMaxOpenConns(8)
		service, err := login.New(accounts)
		if err != nil {
			return err
		}
		ln, err := net.Listen("tcp4", config.Bind)
		if err != nil {
			return err
		}
		control.ready(ln.Addr().String(), nil, accounts)
		return interlude.ServeLogin(ctx, ln, service, loginRoutes{dir: config.Dir})
	}
	accounts.SetMaxOpenConns(4)
	addr, err := net.ResolveTCPAddr("tcp4", config.LoginAddress)
	if err != nil {
		return err
	}
	db := openWorld(cfg, config.Row.ID)
	defer func() { _ = db.Close() }()
	game, err := interlude.ListenGame(ctx, config.Bind, db, config.Row, os.Getenv("GEODATA_DIR"), os.Getenv("CT0_DATAPACK"))
	if err != nil {
		return err
	}
	defer game.Close()
	if ctx.Err() != nil {
		return nil
	}
	game.SetSessionControl(accounts)
	game.WatchRates(ctx, accounts)
	if target, ok := workerTarget(config.Row.ID, config.Row.Port); ok {
		stop := startWorldSource(game, db, target)
		defer stop()
	}
	if config.Observer {
		stop := startWorldSource(game, nil, legacyTarget)
		defer stop()
	}
	return game.Host(ctx, addr, func() { control.ready(config.Bind, game, accounts) })
}
