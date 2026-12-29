//go:build localdev

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/spf13/cobra"
	"l2solo"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

const localAddr = "127.0.0.1:18088"

func init() {
	localCommand = &cobra.Command{Use: "local", Short: "Run the isolated development panel and optionally Interlude", Args: cobra.NoArgs, RunE: runLocal}
}

// The session is private to this process. No session cookie is sent to the browser.
func localHandler(a *console) http.Handler {
	id := rand.Text()
	authn := &auth{origin: "http://" + localAddr, sessions: map[string]ticket{id: {subject: "local-developer", admin: true, expires: time.Now().AddDate(1, 0, 0)}}}
	h := a.handler(authn)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		if err != nil || host != "127.0.0.1" || r.Host != localAddr || origin != "" && origin != authn.origin || site != "" && site != "none" && site != "same-origin" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/auth/") || r.URL.Path == "/api/logout" || strings.HasPrefix(r.URL.Path, "/api/downloads/") {
			http.NotFound(w, r)
			return
		}
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: sessionName, Value: id})
		w.Header().Set("X-Solo-Local", "1")
		h.ServeHTTP(w, r)
	})
}

func runLocal(cmd *cobra.Command, _ []string) error {
	password := os.Getenv("SOLO_LOCAL_PASSWORD")
	if len(password) < 16 {
		return errors.New("set SOLO_LOCAL_PASSWORD for the local solo_dev cluster")
	}
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if strings.HasPrefix(strings.ToUpper(key), "PG") {
			if err := os.Unsetenv(key); err != nil {
				return err
			}
		}
	}
	cfg, err := pgx.ParseConfig("postgres://solo_dev@127.0.0.1:55432/solo_dev?sslmode=disable&connect_timeout=3")
	if err != nil {
		return err
	}
	cfg.Password = password
	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(12)
	ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt)
	defer cancel()
	goose.SetBaseFS(l2solo.Assets)
	if err = goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err = goose.UpContext(ctx, db, "migrations"); err != nil {
		return err
	}
	accounts, err := login.New(db)
	if err != nil {
		return err
	}
	a := &console{db: db, accounts: accounts, q: storage.New(db), start: time.Now()}
	current, err := a.q.Current(ctx)
	if err != nil {
		return err
	}
	a.settings.Store(&current)
	ln, err := net.Listen("tcp4", localAddr)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	game := os.Getenv("CT0_DATAPACK") != ""
	if game {
		rows, e := a.q.InterludeServers(ctx)
		if e != nil {
			return e
		}
		if len(rows) == 0 {
			if e = addServer(ctx, a.q, 1, "Local", "127.0.0.1:7777", "local-developer", "interlude"); e != nil {
				return e
			}
		} else {
			row, err := selectedWorld(rows, os.Getenv("GAME_SERVER_ID"))
			if err != nil || row.Address != "127.0.0.1" || row.Port != 7777 {
				return errors.New("expected selected server at 127.0.0.1:7777 in solo_dev")
			}
		}
		for k, v := range map[string]string{"LOGIN_LISTEN": "127.0.0.1:2106", "GAME_LISTEN": "127.0.0.1:7777", "LOGIN_STATUS_LISTEN": "", "GEODATA_DIR": ""} {
			if err = os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	server := http.Server{Handler: localHandler(a), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 130 * time.Second, IdleTimeout: 30 * time.Second}
	done := make(chan error, 2)
	go func() { done <- server.Serve(ln) }()
	workers := 1
	if game {
		workers++
		go func() { done <- runInterlude(ctx, db, cfg) }()
	}
	slog.Info("Local development only, all local users are admins", "panel", "http://"+localAddr, "game", game)
	var result error
	select {
	case <-ctx.Done():
	case result = <-done:
		workers--
	}
	cancel()
	stop, finish := context.WithTimeout(context.Background(), 5*time.Second)
	defer finish()
	if e := server.Shutdown(stop); e != nil {
		_ = server.Close()
		result = errors.Join(result, e)
	}
	for range workers {
		if e := <-done; e != nil && !errors.Is(e, http.ErrServerClosed) && !errors.Is(e, context.Canceled) {
			result = errors.Join(result, e)
		}
	}
	return result
}
