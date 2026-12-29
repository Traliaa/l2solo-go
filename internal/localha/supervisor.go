//go:build localdev && unix

// Package localha supervises a foreground game process and a private,
// single-host PostgreSQL cascade. It does not elect remote leaders.
package localha

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

type node struct {
	dir  string
	pid  int
	port string
	dsn  string
}

func identify(dir string, base *url.URL) (node, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil || !filepath.IsAbs(dir) {
		return node{}, errors.New("absolute local data directory required")
	}
	data, err := os.ReadFile(filepath.Join(dir, "postmaster.pid"))
	if err != nil {
		return node{}, err
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) < 4 {
		return node{}, errors.New("short pid file")
	}
	pid, e := strconv.Atoi(lines[0])
	port, p := strconv.ParseUint(lines[3], 10, 16)
	if e != nil || p != nil || pid <= 1 || port == 0 || port == 5432 {
		return node{}, errors.New("invalid private node")
	}
	u := *base
	u.Host = "127.0.0.1:" + lines[3]
	return node{dir, pid, lines[3], u.String()}, nil
}

// A lost socket, a removed PID file alone or a reused PID never authorizes promotion.
func (n node) gone() bool {
	_, err := os.Stat(filepath.Join(n.dir, "postmaster.pid"))
	return os.IsNotExist(err) && errors.Is(syscall.Kill(n.pid, 0), syscall.ESRCH)
}

func (n node) same() bool {
	b, e := os.ReadFile(filepath.Join(n.dir, "postmaster.pid"))
	return e == nil && strings.HasPrefix(string(b), strconv.Itoa(n.pid)+"\n")
}

func (n node) probe(ctx context.Context, upstream, mark string) (string, bool) {
	if !n.same() {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c, err := pgx.Connect(ctx, n.dsn)
	if err != nil {
		return "", false
	}
	defer func() { _ = c.Close(ctx) }()
	var system, dir string
	var ok bool
	err = c.QueryRow(ctx, `SELECT system_identifier::text,current_setting('data_directory'),
 inet_server_addr()='127.0.0.1' AND inet_server_port()::text=$1 AND
 CASE WHEN $2::text='' THEN
 NOT pg_is_in_recovery() AND current_setting('transaction_read_only')='off'
 AND current_setting('fsync')='on' AND current_setting('full_page_writes')='on'
 AND (SELECT count(*) FROM pg_stat_replication WHERE application_name='lootreplica')=1
 AND current_setting('synchronous_commit')='remote_apply'
 AND current_setting('synchronous_standby_names')='lootreplica'
 AND EXISTS(SELECT FROM pg_stat_replication WHERE application_name='lootreplica' AND state='streaming' AND sync_state='sync' AND replay_lsn IS NOT NULL)
 ELSE pg_is_in_recovery() AND NOT pg_is_wal_replay_paused() AND current_setting('transaction_read_only')='on'
 AND pg_last_wal_replay_lsn()>=$3::text::pg_lsn AND
 EXISTS(SELECT FROM pg_stat_wal_receiver WHERE sender_host='127.0.0.1' AND sender_port::text=$2 AND status='streaming')
 END FROM pg_control_system()`, n.port, upstream, mark).Scan(&system, &dir, &ok)
	if err != nil || !ok {
		return "", false
	}
	actual, err := filepath.EvalSymlinks(dir)
	return system, err == nil && actual == n.dir
}

var errWriterGone = errors.New("local writer stopped")

func ready(ctx context.Context, pair []node, system string) (string, error) {
	if len(pair) < 2 {
		return "", errors.New("no synchronous reserve left")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		if system != "" && pair[0].gone() {
			return system, errWriterGone
		}
		id, ok := pair[0].probe(ctx, "", "0/0")
		if ok && (system == "" || system == id) {
			if other, streaming := pair[1].probe(ctx, pair[0].port, "0/0"); streaming && id == other {
				return id, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("private synchronous pair not ready: %w", ctx.Err())
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func promote(ctx context.Context, nodes []node) error {
	if len(nodes) < 3 {
		return errors.New("promotion requires a downstream reserve")
	}
	old, next := nodes[0], nodes[1]
	if _, e := os.Stat(filepath.Join(next.dir, "standby.signal")); e != nil || !next.same() || !old.gone() {
		return errors.New("unconfirmed local takeover")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "pg_ctl", "-D", next.dir, "-w", "promote").Run(); err != nil {
		return fmt.Errorf("local promotion: %w", err)
	}
	slog.Info("promoted local standby", "from", old.port, "to", next.port)
	return nil
}

// Run owns one foreground process at a time. The caller must exclusively
// control these nodes and never restart an old primary behind Run's back.
func Run(ctx context.Context, dirs []string, dsn string, command func(context.Context) *exec.Cmd) error {
	base, err := url.Parse(dsn)
	if err != nil || base.Scheme != "postgres" || base.Hostname() != "127.0.0.1" || base.RawQuery != "sslmode=disable" || base.User == nil || base.Fragment != "" || len(dirs) < 3 {
		return errors.New("expected private loopback DSN and a cascade of at least three nodes")
	}
	var nodes []node
	seen := map[int]bool{}
	for _, dir := range dirs {
		n, e := identify(dir, base)
		if e != nil {
			return e
		}
		if seen[n.pid] {
			return errors.New("duplicate node")
		}
		seen[n.pid] = true
		nodes = append(nodes, n)
	}
	if base.Port() != nodes[0].port {
		return errors.New("wrong initial writer")
	}
	if !localRole.MatchString(base.User.Username()) {
		return errors.New("unsupported local database role")
	}
	locks := map[string]*os.File{}
	defer func() {
		for _, lock := range locks {
			_ = lock.Close()
		}
	}()
	for _, n := range nodes {
		lock, e := lockDir(n.dir)
		if e != nil {
			return e
		}
		locks[n.dir] = lock
	}
	var system string
	failures := 0
	for ctx.Err() == nil {
		var retired *node
		if system != "" && nodes[0].gone() {
			if err = promote(ctx, nodes); err != nil {
				return err
			}
			retired = &nodes[0]
			nodes = nodes[1:]
		}
		if system != "" {
			if _, e := restartStopped(ctx, nodes); e != nil {
				return e
			}
		}
		system, err = ready(ctx, nodes, system)
		if errors.Is(err, errWriterGone) {
			continue
		}
		if err != nil {
			return err
		}
		if retired != nil {
			repair, cancel := context.WithTimeout(ctx, 90*time.Second)
			lock, e := rebuild(repair, *retired, nodes[0], nodes[len(nodes)-1], base.User.Username())
			if e == nil {
				_ = locks[retired.dir].Close()
				locks[retired.dir] = lock
				e = restartReplica(repair, retired)
			}
			cancel()
			if e != nil {
				return fmt.Errorf("rejoin: %w", e)
			}
			nodes = append(nodes, *retired)
		}
		if err = awaitCascade(ctx, nodes, system); err != nil {
			return err
		}
		started := time.Now()
		err = serve(ctx, nodes[0], command, func() error {
			changed, e := restartStopped(ctx, nodes)
			if e != nil || !changed {
				return e
			}
			return awaitCascade(ctx, nodes, system)
		})
		if ctx.Err() != nil || err == nil {
			return nil
		}
		if time.Since(started) > 5*time.Minute {
			failures = 0
		}
		failures++
		if failures > 8 {
			return fmt.Errorf("restart limit: %w", err)
		}
		delay := time.Second << min(failures-1, 3)
		slog.Warn("local game exited", "attempt", failures, "delay", delay, "error", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}

func serve(ctx context.Context, n node, command func(context.Context) *exec.Cmd, maintain func() error) error {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := command(child)
	cmd.Env = append(cmd.Environ(), "DATABASE_URL="+n.dsn)
	if err := cmd.Start(); err != nil {
		return err
	}
	slog.Info("started local game", "pid", cmd.Process.Pid, "writer", n.port)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			cancel()
			return <-done
		case <-tick.C:
			if n.gone() {
				cancel()
				<-done
				return errWriterGone
			}
			if maintain != nil {
				if err := maintain(); err != nil {
					cancel()
					<-done
					return err
				}
			}
		}
	}
}
