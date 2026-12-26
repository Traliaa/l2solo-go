package interlude

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"l2solo/internal/login"
)

var connectionNumber atomic.Uint64

// A trace belongs to one connection goroutine. Only server-defined labels
// enter the log. Never attach a peer address, raw error, credential or ticket.
type connectionTrace struct {
	log    *slog.Logger
	start  time.Time
	stage  string
	result string
}

func startTrace(endpoint string) *connectionTrace {
	log := slog.Default().With("endpoint", endpoint, "connection", connectionNumber.Add(1))
	log.Info("Interlude connected")
	return &connectionTrace{log: log, start: time.Now(), stage: "init", result: "complete"}
}

func (t *connectionTrace) finish(ctx context.Context, err error) {
	result := t.result
	var network net.Error
	switch {
	case ctx.Err() != nil:
		result = "shutdown"
	case errors.Is(err, io.EOF):
		result = "peer_closed"
	case errors.Is(err, io.ErrUnexpectedEOF):
		result = "truncated"
	case errors.Is(err, errPacket):
		result = "invalid_packet"
	case errors.Is(err, login.ErrDenied):
		result = "denied"
	case errors.As(err, &network) && network.Timeout():
		result = "timeout"
	case err != nil:
		result = "error"
	}
	t.log.Info("Interlude disconnected", "stage", t.stage, "result", result, "elapsed_ms", time.Since(t.start).Milliseconds())
}
