package main

import (
	"context"
	"database/sql"
	"errors"
)

var errUnsafeWipe = errors.New("world wipe unavailable or preview expired")

type wipeTransaction interface {
	apply(context.Context, int32, int, string, string) (int64, string, error)
	Commit() error
	Rollback() error
}
type wipeDB struct {
	*sql.Tx
	backupID int64
}

func (tx wipeDB) apply(ctx context.Context, id int32, port int, actor, expected string) (int64, string, error) {
	if _, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout='2500ms'"); err != nil {
		return 0, "", err
	}
	var count int64
	var digest string
	if tx.backupID > 0 {
		if expected == "" {
			return 0, "", errUnsafeWipe
		}
		err := tx.QueryRowContext(ctx, `SELECT characters,fingerprint FROM public.world_wipe_locked($1,$2,$3,NULL,$4)`, id, port, actor, tx.backupID).Scan(&count, &digest)
		return count, digest, err
	}
	err := tx.QueryRowContext(ctx, `SELECT characters,fingerprint FROM public.world_wipe($1,$2,$3,NULLIF($4::text,''))`, id, port, actor, expected).Scan(&count, &digest)
	return count, digest, err
}

func runWorldWipe(ctx context.Context, tx wipeTransaction, check func() bool, id int32, port int, actor, expected string) (int64, string, error) {
	count, digest, err := tx.apply(ctx, id, port, actor, expected)
	if err == nil && (count < 0 || len(digest) != 64 || expected != "" && digest != expected || !check()) {
		err = errUnsafeWipe
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return 0, "", errors.Join(err, tx.Rollback())
	}
	if expected == "" {
		err = tx.Rollback()
	} else {
		err = tx.Commit()
	}
	// A network failure during COMMIT has an unknown outcome. Never retry.
	if err != nil {
		return 0, "", err
	}
	return count, digest, nil
}
