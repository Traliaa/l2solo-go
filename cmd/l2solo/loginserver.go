package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"l2solo/internal/interlude"
	players "l2solo/internal/login"
	"l2solo/internal/storage"
)

func runInterlude(ctx context.Context, db *sql.DB) error {
	addr := os.Getenv("LOGIN_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:2106"
	}
	service, err := players.New(db)
	if err != nil {
		return err
	}
	probe, stop := context.WithTimeout(ctx, 3*time.Second)
	servers, err := storage.New(db).InterludeServers(probe)
	stop()
	if err != nil {
		return errors.New("login directory unavailable")
	}
	if len(servers) == 0 {
		slog.Warn("empty Interlude directory, add a server with ID 1-255")
	}
	var game *interlude.Game
	state := "OFFLINE"
	if bind := os.Getenv("GAME_LISTEN"); bind != "" {
		game, err = interlude.ListenGame(ctx, bind, db, servers, os.Getenv("GEODATA_DIR"), os.Getenv("CT0_DATAPACK"))
		if err != nil {
			return err
		}
		defer game.Close()
		ratesCtx, stopRates := context.WithCancel(ctx)
		defer stopRates()
		game.WatchRates(ratesCtx, db)
		stopWorld := startWorldSource(game)
		defer stopWorld()
		state = "ONLINE · character preview"
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	if status := os.Getenv("LOGIN_STATUS_LISTEN"); status != "" {
		web, err := net.Listen("tcp4", status)
		if err != nil {
			_ = ln.Close()
			return err
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			check, done := context.WithTimeout(r.Context(), 2*time.Second)
			defer done()
			if err := db.PingContext(check); err != nil {
				http.Error(w, "Login unavailable", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte("Solo · Interlude\nLogin Server · TCP 2106\nGame Server · " + state + "\n"))
		})
		server := http.Server{Handler: mux, ReadTimeout: 4 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := server.Serve(web); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("login status stopped")
				_ = ln.Close()
			}
		}()
		defer func() { _ = server.Close(); <-done }()
	}
	return interlude.Run(ctx, ln, service, game)
}
