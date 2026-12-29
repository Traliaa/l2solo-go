package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"l2solo/internal/storage"
)

func runInterlude(ctx context.Context, db *sql.DB, cfg *pgx.ConnConfig) error {
	addr := os.Getenv("LOGIN_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:2106"
	}
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	conn, err := managerSession(probe, db)
	if err != nil {
		return err
	}
	defer releaseManager(conn)
	q := storage.New(conn)
	manager := &worldManager{cfg: cfg, host: "127.0.0.1", primary: 1, loading: make(chan struct{}, 1)}
	if bind := os.Getenv("GAME_LISTEN"); bind != "" {
		servers, err := q.InterludeServers(probe)
		if err != nil {
			return err
		}
		row, err := selectedWorld(servers, os.Getenv("GAME_SERVER_ID"))
		if err != nil {
			return err
		}
		host, port, err := net.SplitHostPort(bind)
		if err != nil || port != strconv.Itoa(int(row.Port)) {
			return errors.New("GAME_LISTEN port does not match primary server")
		}
		manager.host = host
		manager.primary = row.ID
		if err = q.BootstrapWorld(probe, row.ID); err != nil {
			return err
		}
	}
	stop()
	manager.loginAddr = addr
	manager.dir, err = runtimeDir(cfg)
	if err != nil {
		return err
	}
	if status := os.Getenv("LOGIN_STATUS_LISTEN"); status != "" {
		web, err := net.Listen("tcp4", status)
		if err != nil {
			return err
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			check, done := context.WithTimeout(r.Context(), 2*time.Second)
			defer done()
			instance := manager.loginProcess.Load()
			if instance == nil || db.PingContext(check) != nil {
				http.Error(w, "Login unavailable", http.StatusServiceUnavailable)
				return
			}
			_, loginPort, _ := net.SplitHostPort(instance.Address)
			_, _ = w.Write([]byte(loginStatus(loginPort, manager.online())))
		})
		server := http.Server{Handler: mux, ReadTimeout: 4 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := server.Serve(web); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("login status stopped", "error", err)
			}
		}()
		defer func() { _ = server.Close(); <-done }()
	}
	slog.Info("supervisor active", "pid", os.Getpid())
	standby, disarm := context.WithCancelCause(context.Background())
	standbyDone := make(chan struct{})
	go standbyLoop(standby, cfg, standbyDone)
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); manager.superviseLogin(run) }()
	err = manager.manage(run, q)
	cancel()
	<-done
	if ctx.Err() != nil || err == nil {
		disarm(nil)
		<-standbyDone
	} else {
		// End this ownership generation. The armed process retries acquisition.
		disarm(errHandedOff)
		<-standbyDone
		return errors.Join(errHandedOff, err)
	}
	return err
}

// The status monitor matches the entire response. Per-world details belong
// to the directory API, even when several worlds are available.
func loginStatus(port string, worlds []int32) string {
	state := "OFFLINE"
	if len(worlds) > 0 {
		state = "ONLINE · character preview"
	}
	return "Solo · Interlude\nLogin Server · TCP " + port + "\nGame Server · " + state + "\n"
}

func selectedWorld(rows []storage.InterludeServersRow, raw string) (storage.InterludeServersRow, error) {
	if raw == "" {
		raw = "1"
	}
	id, err := strconv.ParseUint(raw, 10, 8)
	if err == nil && id > 0 {
		for _, row := range rows {
			if row.ID == int32(id) {
				return row, nil
			}
		}
	}
	return storage.InterludeServersRow{}, errors.New("GAME_SERVER_ID must identify an Interlude server (1-255)")
}

// Pin every connection, including reconnects. Never fall back to public
// for missing world tables. Account and directory queries use the login pool.
func openWorld(base *pgx.ConnConfig, id int32) *sql.DB {
	cfg := base.Copy()
	schema := "public"
	if id != 1 {
		schema = "world_" + strconv.Itoa(int(id))
	}
	cfg.RuntimeParams["search_path"] = schema
	cfg.ConnectTimeout = 3 * time.Second
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	return db
}
