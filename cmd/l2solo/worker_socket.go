package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"l2solo/internal/interlude"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

// Each worker owns its control endpoint, independently of any supervisor.
// Paths contain no credentials and belong to one local database deployment.
type workerDir string

func runtimeDir(cfg *pgx.ConnConfig) (workerDir, error) {
	root := os.Getenv("L2_RUNTIME_DIR")
	if root == "" {
		root = os.TempDir()
	}
	id := sha256.Sum256([]byte(fmt.Sprintf("%s:%d/%s", cfg.Host, cfg.Port, cfg.Database)))
	path := filepath.Join(root, fmt.Sprintf("l2-%d-%x", os.Getuid(), id[:8]))
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || !privateDir(info) {
		return "", errors.New("worker directory must be private and owned by the service user")
	}
	return workerDir(path), nil
}

func (d workerDir) socket(id int32) string {
	return filepath.Join(string(d), strconv.Itoa(int(id))+".sock")
}

type workerConfig struct {
	Dir                               workerDir
	Row                               storage.InterludeServersRow
	DSN, Password, Bind, LoginAddress string
	Observer                          bool
}

type WorkerInfo struct {
	PID           int
	Instance      string
	Row           storage.InterludeServersRow
	Bind, Address string
	Ready         bool
}

type WorkerTicket struct {
	Row      storage.InterludeServersRow
	Identity storage.DirectoryAccessParams
	Key      []byte
}

type workerControl struct {
	mu     sync.RWMutex
	info   WorkerInfo
	game   *interlude.Game
	db     *sql.DB
	ctx    context.Context
	cancel context.CancelFunc
}

func (w *workerControl) ready(address string, game *interlude.Game, db *sql.DB) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.game, w.db = game, db
	w.info.Ready = true
	w.info.Address = address
}
func (w *workerControl) Info(_ int, out *WorkerInfo) error {
	w.mu.RLock()
	defer w.mu.RUnlock()
	*out = w.info
	out.Ready = out.Ready && w.ctx.Err() == nil
	return nil
}
func (w *workerControl) Stop(instance string, _ *int) error {
	if instance != w.info.Instance {
		return errors.New("worker changed")
	}
	w.cancel()
	return nil
}
func (w *workerControl) Ticket(req WorkerTicket, out *[]byte) error {
	w.mu.RLock()
	game, db := w.game, w.db
	w.mu.RUnlock()
	if game == nil || w.info.Row != req.Row || len(req.Key) != 8 {
		return login.ErrDenied
	}
	ctx, cancel := context.WithTimeout(w.ctx, 2*time.Second)
	defer cancel()
	dir, err := login.ResumeDirectory(ctx, db, req.Identity)
	if err != nil {
		return login.ErrDenied
	}
	*out = game.Issue(req.Identity.Username, dir, req.Key)
	return nil
}

// One request per connection. The socket directory is the access boundary.
func (w *workerControl) serve(path string) (func(), error) {
	srv := rpc.NewServer()
	if err := srv.RegisterName("Worker", w); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = conn.Close() }()
				_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
				_ = srv.ServeRequest(jsonrpc.NewServerCodec(conn))
			})
		}
	})
	return func() { _ = ln.Close(); wg.Wait() }, nil
}

func (d workerDir) call(id int32, method string, req, out any, timeout time.Duration) error {
	conn, err := net.DialTimeout("unix", d.socket(id), timeout)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	client := jsonrpc.NewClient(conn)
	defer func() { _ = client.Close() }()
	return client.Call("Worker."+method, req, out)
}
func (d workerDir) inspect(id int32) (WorkerInfo, error) {
	var info WorkerInfo
	err := d.call(id, "Info", 0, &info, 500*time.Millisecond)
	if err == nil && (info.Row.ID != id || info.Instance == "" || info.PID <= 0) {
		err = errors.New("invalid worker identity")
	}
	return info, err
}

func missingWorker(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func (m *worldManager) spawn(cfg workerConfig) (<-chan error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	args := []string{"login-worker"}
	if cfg.Row.ID != 0 {
		args = []string{"world-worker", strconv.Itoa(int(cfg.Row.ID))}
	}
	// Only the elected manager may remove a stale, refused socket.
	path := cfg.Dir.socket(cfg.Row.ID)
	if info, e := os.Lstat(path); e == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("unexpected file at worker endpoint")
		}
		if _, e = cfg.Dir.inspect(cfg.Row.ID); !errors.Is(e, syscall.ECONNREFUSED) {
			return nil, errors.New("worker endpoint in use")
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	cfg.DSN, cfg.Password = m.cfg.ConnString(), m.cfg.Password
	cmd := exec.Command(exe, args...)
	cmd.Env = workerEnv()
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = input.Close() }()
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if err = json.NewEncoder(input).Encode(cfg); err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	return done, nil
}

func workerEnv() []string {
	return append(os.Environ(), "DATABASE_URL=", "SOLO_LOCAL_PASSWORD=", "TEST_DATABASE_URL=")
}

func (d workerDir) stop(info WorkerInfo) {
	var ack int
	if err := d.call(info.Row.ID, "Stop", info.Instance, &ack, time.Second); err != nil && !missingWorker(err) {
		slog.Warn("worker stop not confirmed", "pid", info.PID, "error", err)
	}
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		next, err := d.inspect(info.Row.ID)
		if missingWorker(err) || err == nil && next.Instance != info.Instance {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	slog.Warn("worker still draining", "pid", info.PID)
}

// A fresh supervisor only starts workers whose endpoints are absent. An
// instance token prevents late cleanup from stopping a replacement process.
func (m *worldManager) monitor(ctx context.Context, cfg workerConfig, ready func(WorkerInfo) func()) error {
	id := cfg.Row.ID
	dir := cfg.Dir
	info, err := dir.inspect(id)
	var done <-chan error
	if missingWorker(err) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		done, err = m.spawn(cfg)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	adopted := done == nil
	deadline := time.Now().Add(2 * time.Minute)
	var detach func()
	defer func() {
		if detach != nil {
			detach()
		}
		if ctx.Err() != nil && !m.preserve.Load() && info.Instance != "" {
			dir.stop(info)
		}
	}()
	for {
		current, e := dir.inspect(id)
		if e == nil {
			if info.Instance != "" && current.Instance != info.Instance {
				return errors.New("worker replaced")
			}
			info = current
			if info.Row != cfg.Row || info.Bind != cfg.Bind {
				dir.stop(info)
				return errors.New("worker configuration changed")
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if info.Ready && detach == nil {
				detach = ready(info)
				slog.Info("worker attached", "server", id, "pid", info.PID, "adopted", adopted)
			}
		} else if info.Instance != "" || !missingWorker(e) {
			return e
		}
		if detach == nil && time.Now().After(deadline) {
			if info.Instance != "" {
				dir.stop(info)
			}
			return errors.New("worker readiness timeout")
		}
		interval := 500 * time.Millisecond
		if detach == nil {
			interval = 100 * time.Millisecond
		}
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			if info.Instance == "" && done != nil {
				// Do not leave an in-flight child running after a manual stop.
				for range 30 {
					if current, e := dir.inspect(id); e == nil {
						info = current
						break
					}
					select {
					case <-done:
						return ctx.Err()
					case <-time.After(100 * time.Millisecond):
					}
				}
			}
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

func newControl(ctx context.Context, cancel context.CancelFunc, cfg workerConfig) *workerControl {
	return &workerControl{ctx: ctx, cancel: cancel, info: WorkerInfo{PID: os.Getpid(), Instance: rand.Text(), Row: cfg.Row, Bind: cfg.Bind}}
}
