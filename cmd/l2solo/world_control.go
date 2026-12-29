package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"l2solo/internal/storage"
)

type worldManager struct {
	processes    sync.Map // server ID -> WorkerInfo
	cfg          *pgx.ConnConfig
	loginAddr    string
	loginProcess atomic.Pointer[WorkerInfo]
	host         string
	primary      int32
	dir          workerDir
	preserve     atomic.Bool
	loading      chan struct{}
}

type worldTask struct {
	row      storage.InterludeServersRow
	cancel   context.CancelFunc
	done     chan struct{}
	ready    atomic.Bool
	revision int64
	stopping bool
	started  time.Time
	backoff  time.Duration
	retryAt  time.Time
}

var errManagerActive = errors.New("supervisor already active")

// Reserve one physical connection. Losing the session ends this manager.
// Discard it on exit so its session lock never returns to the pool.
func managerSession(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var acquired bool
	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(751006, 2106)").Scan(&acquired)
	if err != nil || !acquired {
		releaseManager(conn)
		if err != nil {
			return nil, err
		}
		return nil, errManagerActive
	}
	return conn, nil
}

func releaseManager(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

func (m *worldManager) start(ctx context.Context, row storage.InterludeServersRow, revision int64) *worldTask {
	run, cancel := context.WithCancel(ctx)
	task := &worldTask{started: time.Now(), row: row, cancel: cancel, done: make(chan struct{}), revision: revision}
	go func() {
		defer close(task.done)
		defer cancel()
		err := m.hostWorld(run, task)
		if run.Err() == nil {
			slog.Error("world failed", "server", row.ID, "error", err)
		} else {
			slog.Info("world stopped", "server", row.ID)
		}
	}()
	return task
}

// A stable run resets the failure streak. No timers can launch a world
// independently of the latest desired state read from PostgreSQL.
func restartDelay(previous, uptime time.Duration) time.Duration {
	if previous == 0 || uptime >= 5*time.Minute {
		return 3 * time.Second
	}
	return min(2*previous, time.Minute)
}

func (m *worldManager) online() []int32 {
	var ids []int32
	m.processes.Range(func(k, v any) bool { ids = append(ids, k.(int32)); return true })
	return ids
}

func (m *worldManager) manage(ctx context.Context, q *storage.Queries) error {
	tasks := make(map[int32]*worldTask)
	defer func() {
		if ctx.Err() == nil {
			m.preserve.Store(true)
		}
		for _, task := range tasks {
			task.cancel()
		}
		for _, task := range tasks {
			<-task.done
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		err := m.sync(probe, ctx, q, tasks)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func (m *worldManager) sync(probe, ctx context.Context, q *storage.Queries, tasks map[int32]*worldTask) error {
	rows, err := q.WorldCommands(probe)
	if err != nil {
		return err
	}
	seen := make(map[int32]bool, len(rows))
	for _, cmd := range rows {
		seen[cmd.ID] = true
		row := storage.InterludeServersRow{ID: cmd.ID, Port: cmd.Port, Address: cmd.Address}
		task := tasks[cmd.ID]
		if task != nil {
			if !cmd.Wanted || task.row != row {
				task.stopping = true
				task.cancel()
			}
			select {
			case <-task.done:
				switch {
				case task.stopping || task.revision != cmd.CommandRevision:
					delete(tasks, cmd.ID)
					task = nil
				case task.retryAt.IsZero():
					task.backoff = restartDelay(task.backoff, time.Since(task.started))
					task.retryAt = time.Now().Add(task.backoff)
					slog.Warn("world restart scheduled", "server", cmd.ID, "delay", task.backoff)
				case !time.Now().Before(task.retryAt):
					delay := task.backoff
					task = m.start(ctx, row, cmd.CommandRevision)
					task.backoff = delay
					tasks[cmd.ID] = task
				}
			default:
				if !task.stopping {
					task.revision = cmd.CommandRevision
				}
			}
		}
		state := "offline"
		if task == nil && !cmd.Wanted {
			if info, e := m.dir.inspect(cmd.ID); e == nil {
				// A stop may have been requested while the previous manager was down.
				var ack int
				_ = m.dir.call(cmd.ID, "Stop", info.Instance, &ack, time.Second)
				state = "stopping"
			}
		}
		if task == nil && cmd.Wanted {
			task = m.start(ctx, row, cmd.CommandRevision)
			tasks[cmd.ID] = task
		}
		if task != nil {
			switch {
			case task.stopping:
				state = "stopping"
			case task.ready.Load():
				state = "online"
			default:
				state = "starting"
			}
			select {
			case <-task.done:
				if !task.stopping {
					state = "failed"
				}
			default:
			}
		}
		err = q.ReportWorld(probe, storage.ReportWorldParams{ServerID: cmd.ID, State: state, Expected: cmd.CommandRevision})
		if err != nil {
			return err
		}
	}
	for id, task := range tasks {
		if !seen[id] {
			task.stopping = true
			task.cancel()
			select {
			case <-task.done:
				delete(tasks, id)
			default:
			}
		}
	}
	return nil
}
