package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/spf13/cobra"
	"go.uber.org/fx"
	"l2solo"
	players "l2solo/internal/login"
	"l2solo/internal/storage"
	"l2solo/internal/worlddb"
)

// Set only in a localdev build.
var localCommand *cobra.Command

func main() {
	if len(os.Args) == 2 && os.Args[1] == "supervisor-standby" {
		if err := runStandby(); err != nil {
			slog.Error("standby failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "login-worker" {
		if err := runWorker("0"); err != nil {
			slog.Error("login worker failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "world-worker" {
		if err := runWorker(os.Args[2]); err != nil {
			slog.Error("world worker failed", "server", os.Args[2], "error", err)
			os.Exit(1)
		}
		return
	}
	root := &cobra.Command{Use: "l2solo", SilenceUsage: true, SilenceErrors: true}
	if localCommand != nil {
		root.AddCommand(localCommand)
	}
	root.AddCommand(&cobra.Command{Use: "supervisor", Aliases: []string{"login-server"}, Short: "Supervise the login and game processes", Args: cobra.NoArgs, RunE: execute})
	root.AddCommand(loginCommands(), &cobra.Command{Use: "game", Short: "Run the local sandbox world", Args: cobra.NoArgs, RunE: execute})
	root.AddCommand(&cobra.Command{Use: "benchmark", Args: cobra.NoArgs, Run: benchmark})
	for _, name := range []string{"admin", "all", "migrate", "bot-gateway", "observer", "portal"} {
		root.AddCommand(&cobra.Command{Use: name, Args: cobra.NoArgs, RunE: execute})
	}
	if err := root.Execute(); err != nil {
		slog.Error("command failed", "error", err)
		os.Exit(1)
	}
}
func execute(cmd *cobra.Command, args []string) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" && cmd.Name() == "observer" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return runWorldSite(ctx, nil)
	}
	if dsn == "" {
		return errors.New("DATABASE_URL required")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	if cmd.Name() == "observer" {
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
	}
	if cmd.Name() == "supervisor" {
		cfg = worlddb.Writer(cfg)
	}
	cfg.ConnectTimeout = 3 * time.Second
	db := stdlib.OpenDB(*cfg)
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("database close failed")
		}
	}()
	db.SetMaxOpenConns(8)
	if cmd.Parent().Name() == "login" {
		return runLogin(cmd, args, db)
	}
	if cmd.Name() == "migrate" {
		goose.SetBaseFS(l2solo.Assets)
		if err := goose.SetDialect("postgres"); err != nil {
			return err
		}
		return goose.Up(db, "migrations")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if cmd.Name() == "observer" {
		return runWorldSite(ctx, db)
	}
	if cmd.Name() == "portal" {
		return runPortal(ctx, db)
	}
	if cmd.Name() == "supervisor" {
		return runInterlude(ctx, db, cfg)
	}
	if cmd.Name() == "bot-gateway" {
		return runBots(ctx, db)
	}
	if cmd.Name() == "game" {
		return runWorld(ctx, db)
	}
	app := fx.New(fx.NopLogger, fx.Supply(db, mode(cmd.Name())), fx.Invoke(register))
	if err := app.Start(ctx); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
	case <-app.Done():
	}
	stop, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	return app.Stop(stop)
}

type mode string

func register(lc fx.Lifecycle, db *sql.DB, m mode, shutdown fx.Shutdowner) error {
	login, err := newAuth()
	if err != nil {
		return err
	}
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:18088"
	}
	accounts, err := players.New(db)
	if err != nil {
		return err
	}
	a := &console{db: db, releaseDir: os.Getenv("SOLO_RELEASE_DIR"), accounts: accounts, q: storage.New(db), start: time.Now(), enabled: m == "all"}
	server := http.Server{Handler: a.handler(login), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{OnStart: func(start context.Context) error {
		initial, err := a.q.Current(start)
		if err != nil {
			cancel()
			return errors.New("cannot load settings, check database and run migrate")
		}
		a.settings.Store(&initial)
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			cancel()
			return err
		}
		slog.Info("console started", "address", ln.Addr(), "mode", m)
		go func() { defer close(done); a.run(ctx) }()
		go func() {
			if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("serve failed", "error", err)
				if shutdown.Shutdown() != nil {
					slog.Error("shutdown failed")
				}
			}
		}()
		return nil
	}, OnStop: func(stop context.Context) error {
		cancel()
		err := server.Shutdown(stop)
		select {
		case <-done:
			return err
		case <-stop.Done():
			return stop.Err()
		}
	}})
	return nil
}
