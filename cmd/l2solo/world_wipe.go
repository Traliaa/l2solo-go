package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"strings"
	"time"
)

func (a *console) previewWorldWipe(ctx context.Context, id int32, actor string) (int64, string, error) {
	return a.worldWipe(ctx, id, actor, "", 0)
}

func (a *console) executeWorldWipe(ctx context.Context, id int32, actor, fingerprint string) error {
	if len(fingerprint) != 64 {
		return errUnsafeWipe
	}
	if _, err := hex.DecodeString(fingerprint); err != nil {
		return errUnsafeWipe
	}
	_, _, err := a.worldWipe(ctx, id, actor, fingerprint, 0)
	return err
}

// Owner-only recovery path. No HTTP registration. Both the explicit archive
// number and the original digest must agree before the transaction can commit.
func (a *console) restoreWorldWipe(ctx context.Context, id int32, actor string, backupID int64, fingerprint string) error {
	if backupID <= 0 || len(fingerprint) != 64 {
		return errUnsafeWipe
	}
	_, _, err := a.worldWipe(ctx, id, actor, fingerprint, backupID)
	return err
}

// Only the API authorizes the operator and consumes a one-time challenge.
// The DB binds the content digest to the actor, world and command revision.
func (a *console) worldWipe(ctx context.Context, id int32, actor, expected string, backupID int64) (int64, string, error) {
	if a == nil || a.db == nil || id < 1 || id > 255 || strings.TrimSpace(actor) == "" || len(actor) > 256 {
		return 0, "", errUnsafeWipe
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var port int
	var database, role string
	err := a.db.QueryRowContext(ctx, `SELECT port,current_database(),current_user FROM public.game_servers WHERE id=$1 AND chronicle='interlude'
 AND NOT wanted AND runtime_state='offline'`, id).Scan(&port, &database, &role)
	if err != nil {
		return 0, "", err
	}
	// Hold the worker fence through COMMIT and through any attempted rollback.
	release, check, err := fenceWipeWorker(id, port, database, role, backupID > 0)
	if err != nil {
		return 0, "", err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = tx.Rollback() }()
	return runWorldWipe(ctx, wipeDB{Tx: tx, backupID: backupID}, check, id, port, actor, expected)
}
