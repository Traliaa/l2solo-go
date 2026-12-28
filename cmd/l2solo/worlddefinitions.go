package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"l2solo/internal/gamedata"
)

// Pinned to the canonical CT0 0.1.27 projection on PostgreSQL 17 (UTF-8).
// Checking the source alone cannot detect an obsolete or partially edited index.
const catalogFingerprint = `SELECT encode(sha256(convert_to(string_agg(
 encode(sha256(convert_to(to_jsonb(c)::text,'UTF8')),'hex'),'' ORDER BY path COLLATE "C",seq),'UTF8')),'hex')
 FROM world_observer.catalog c`

// Only expose the Observer socket after matching the read-only index to the
// same verified pack the game reads. XML installations keep the old path.
func verifyWorldDefinitions(ctx context.Context, db *sql.DB, root string) error {
	expected, err := gamedata.DefinitionHashes(root)
	if err != nil || len(expected) == 0 {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT path,digest,actual FROM world_observer.definition_hashes")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := len(expected)
	for rows.Next() {
		var path, digest, actual string
		if err = rows.Scan(&path, &digest, &actual); err != nil {
			return err
		}
		if hash, ok := expected[path]; !ok || hash != digest || hash != actual {
			return errors.New("observer definition checksum mismatch")
		}
		delete(expected, path)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return errors.New("incomplete observer definitions")
	}
	var digest string
	if err = db.QueryRowContext(ctx, catalogFingerprint).Scan(&digest); err != nil {
		return err
	}
	if digest != "1d170451bc5be5352c829d00d99c15b34255c5d2f3846ed6da63b75dc0f1f042" {
		return errors.New("observer catalog checksum mismatch")
	}
	slog.Info("Observer JSON definitions verified", "count", count)
	return nil
}
