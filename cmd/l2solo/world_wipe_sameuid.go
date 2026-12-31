//go:build unix && !linux

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
)

func wipeProbe(id int32, _, _ string, _ bool) func() bool {
	deny := func() bool { return false }
	cfg, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || os.Getenv("DATABASE_URL") == "" {
		return deny
	}
	root := os.Getenv("L2_RUNTIME_DIR")
	if root == "" {
		root = os.TempDir()
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d/%s", cfg.Host, cfg.Port, cfg.Database)))
	d := workerDir(filepath.Join(root, fmt.Sprintf("l2-%d-%x", os.Getuid(), hash[:8])))
	info, err := os.Lstat(string(d))
	if err != nil || !info.IsDir() || !privateDir(info) {
		return deny
	}
	login, err := d.inspect(0)
	if err != nil || !login.Ready || !wipeWorkerAbsent(d, id) {
		return deny
	}
	return func() bool {
		current, e := d.inspect(0)
		return e == nil && current.Ready && current.Instance == login.Instance && wipeWorkerAbsent(d, id)
	}
}

func wipeWorkerAbsent(d workerDir, id int32) bool {
	_, err := os.Lstat(d.socket(id))
	return errors.Is(err, os.ErrNotExist)
}
