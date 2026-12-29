//go:build localdev

package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"l2solo/internal/localha"
)

func main() {
	if len(os.Args) < 2 {
		slog.Error("usage: localha executable [args...]")
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := localha.Run(ctx, filepath.SplitList(os.Getenv("L2SOLO_LOCAL_PGDATA")), os.Getenv("DATABASE_URL"), func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[1], os.Args[2:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd
	})
	cancel()
	if err != nil {
		slog.Error("local supervisor stopped", "error", err)
		os.Exit(1)
	}
}
