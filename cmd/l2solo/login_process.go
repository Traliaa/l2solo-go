package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"l2solo/internal/interlude"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func (m *worldManager) superviseLogin(ctx context.Context) {
	var delay time.Duration
	for ctx.Err() == nil {
		start := time.Now()
		err := m.monitor(ctx, workerConfig{Dir: m.dir, Bind: m.loginAddr}, func(info WorkerInfo) func() {
			m.loginProcess.Store(&info)
			slog.Info("login started", "pid", info.PID, "address", info.Address)
			return func() {
				m.loginProcess.Store(nil)
			}
		})
		if ctx.Err() != nil {
			return
		}
		delay = restartDelay(delay, time.Since(start))
		slog.Warn("login restart scheduled", "delay", delay, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// Login discovers live worlds directly, even while the manager is recovering.
type loginRoutes struct{ dir workerDir }

func (r loginRoutes) List(rows []storage.InterludeServersRow) ([]byte, error) {
	live := make(map[int32]bool)
	var wg sync.WaitGroup
	var mu sync.Mutex
	slots := make(chan struct{}, 16)
	deadline := time.Now().Add(time.Second)
	for _, row := range rows {
		slots <- struct{}{}
		if time.Now().After(deadline) {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if info, err := r.dir.inspect(row.ID); err == nil && info.Ready && info.Row == row {
				mu.Lock()
				live[row.ID] = true
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return interlude.EncodeDirectory(rows, live)
}

func (r loginRoutes) Ticket(rows []storage.InterludeServersRow, id byte, user string, dir *login.Directory, key []byte) []byte {
	for _, row := range rows {
		if row.ID != int32(id) || dir.Identity().Username != user {
			continue
		}
		var result []byte
		if r.dir.call(row.ID, "Ticket", WorkerTicket{row, dir.Identity(), key}, &result, 3*time.Second) != nil {
			return nil
		}
		return result
	}
	return nil
}
