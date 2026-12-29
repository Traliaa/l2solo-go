//go:build localdev && unix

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
	"regexp"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// A replacement gets a new directory inode. Keep its lock as long as
// the supervisor owns the cluster, including during the directory swap.
func lockDir(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

var localRole = regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]*$")

func runTool(ctx context.Context, tool string, args ...string) error {
	cmd := exec.CommandContext(ctx, tool, args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", tool, err)
	}
	return nil
}

// Never run a former primary in place. The archive is outside the live
// PGDATA and is not removed even when startup fails.
func replace(old node, stage, archive string) error {
	if !old.gone() {
		return errors.New("former writer no longer fenced")
	}
	if _, err := os.Stat(filepath.Join(stage, "standby.signal")); err != nil {
		return err
	}
	if err := os.Rename(old.dir, archive); err != nil {
		return err
	}
	if err := os.Rename(stage, old.dir); err != nil {
		return errors.Join(err, os.Rename(archive, old.dir))
	}
	return nil
}

func rebuild(ctx context.Context, old, source, upstream node, user string) (*os.File, error) {
	if !old.gone() || !source.same() || !upstream.same() || !localRole.MatchString(user) {
		return nil, errors.New("unsafe rebuild")
	}
	if entries, err := os.ReadDir(filepath.Join(source.dir, "pg_tblspc")); err != nil || len(entries) != 0 {
		return nil, errors.New("only default tablespaces supported")
	}
	root, err := os.MkdirTemp(filepath.Dir(old.dir), ".localha-")
	if err != nil {
		return nil, err
	}
	stage := filepath.Join(root, "new")
	archive := filepath.Join(root, "previous")
	if err = runTool(ctx, "pg_basebackup", "-w", "-h", "127.0.0.1", "-p", source.port, "-U", user, "-D", stage, "-c", "fast", "-X", "stream"); err != nil {
		return nil, err
	}
	if err = runTool(ctx, "pg_verifybackup", stage); err != nil {
		return nil, err
	}
	// Override the upstream inherited from the source, without persisting credentials.
	conf := fmt.Sprintf("\nprimary_slot_name = ''\nprimary_conninfo = 'host=127.0.0.1 port=%s user=%s application_name=lootreplica sslmode=disable'\n", upstream.port, user)
	f, err := os.OpenFile(filepath.Join(stage, "postgresql.auto.conf"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(conf)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(stage, "standby.signal"), nil, 0600); err != nil {
		return nil, err
	}
	lock, err := lockDir(stage)
	if err != nil {
		return nil, err
	}
	if err = replace(old, stage, archive); err != nil {
		_ = lock.Close()
		return nil, err
	}
	slog.Info("verified new standby copy", "port", old.port, "archive", archive)
	return lock, nil
}

func restartReplica(ctx context.Context, n *node) error {
	if !n.gone() {
		return errors.New("standby still active")
	}
	if _, err := os.Stat(filepath.Join(n.dir, "standby.signal")); err != nil {
		return err
	}
	opts := "-h 127.0.0.1 -p " + n.port + " -c unix_socket_directories= -c fsync=on -c full_page_writes=on -c synchronous_commit=remote_apply -c synchronous_standby_names=lootreplica"
	if err := runTool(ctx, "pg_ctl", "-D", n.dir, "-o", opts, "-l", n.dir+".localha.log", "-w", "start"); err != nil {
		return err
	}
	base, err := url.Parse(n.dsn)
	if err != nil {
		return err
	}
	updated, err := identify(n.dir, base)
	if err != nil {
		return err
	}
	if updated.port != n.port {
		return errors.New("standby port changed")
	}
	*n = updated
	slog.Info("started local standby", "port", n.port, "pid", n.pid)
	return nil
}

func flushPosition(ctx context.Context, n node) (string, error) {
	c, err := pgx.Connect(ctx, n.dsn)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close(ctx) }()
	var lsn string
	err = c.QueryRow(ctx, "SELECT pg_current_wal_flush_lsn()::text WHERE NOT pg_is_in_recovery()").Scan(&lsn)
	return lsn, err
}

func awaitCascade(ctx context.Context, nodes []node, system string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	mark, err := flushPosition(ctx, nodes[0])
	if err != nil {
		return err
	}
	for i := 1; i < len(nodes); i++ {
		n := nodes[i]
		for {
			if id, ok := n.probe(ctx, nodes[i-1].port, mark); ok && id == system {
				break
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("standby %s did not replay %s: %w", n.port, mark, ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	slog.Info("cascade caught up", "writer", nodes[0].port, "replicas", len(nodes)-1, "lsn", mark)
	return nil
}

func restartStopped(ctx context.Context, nodes []node) (bool, error) {
	changed := false
	for i := 1; i < len(nodes); i++ {
		if nodes[i].gone() {
			if err := restartReplica(ctx, &nodes[i]); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}
