package interlude

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/storage"
)

// For reads or writes protected by a durable receipt only.
func transientWorldDB(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "57P01", "57P02", "57P03", "25006", "08000", "08003", "08006", "08007":
			return true
		}
		return false
	}
	var network net.Error
	var connect *pgconn.ConnectError
	return pgconn.SafeToRetry(err) || errors.As(err, &network) || errors.As(err, &connect) || errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, errPartyCommit) || errors.Is(err, errSoloCommit)
}

func checkDirectory(ctx context.Context, inside bool, read func(context.Context) ([]storage.InterludeServersRow, error)) ([]storage.InterludeServersRow, error) {
	if !inside {
		return read(ctx)
	}
	return retryWorldOperation(ctx, read)
}

func retryWorldOperation[T any](ctx context.Context, run func(context.Context) (T, error)) (T, error) {
	var zero T
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		result, err := run(ctx)
		if err == nil || !transientWorldDB(err) {
			return result, err
		}
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-time.After(50 * time.Millisecond << min(attempt, 3)):
		}
	}
}
