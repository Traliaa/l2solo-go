package interlude

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/login"
)

func TestTraceRedactsErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{io.EOF, "peer_closed"}, {io.ErrUnexpectedEOF, "truncated"}, {os.ErrDeadlineExceeded, "timeout"}, {errPacket, "invalid_packet"}, {login.ErrDenied, "denied"}, {errors.New("private-string 192.0.2.1 password"), "error"}, {nil, "busy"},
	} {
		var buf bytes.Buffer
		trace := connectionTrace{log: slog.New(slog.NewTextHandler(&buf, nil)), start: time.Now(), stage: "credentials", result: "busy"}
		trace.finish(t.Context(), tc.err)
		got := buf.String()
		for _, secret := range []string{"private-string", "192.0.2.1", "password"} {
			if strings.Contains(got, secret) {
				t.Fatal("sensitive content logged")
			}
		}
		if !strings.Contains(got, "stage=credentials result="+tc.want) {
			t.Fatal(got)
		}
	}
}
