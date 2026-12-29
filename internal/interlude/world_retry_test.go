package interlude

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func TestSessionRecheck(t *testing.T) {
	for _, test := range []struct {
		name          string
		inside        bool
		first, second error
		want          int
	}{
		{"first login", false, io.EOF, nil, 1},
		{"revoked", true, login.ErrDenied, nil, 1},
		{"permission", true, &pgconn.PgError{Code: "42501"}, nil, 1},
		{"revoked after promotion", true, io.EOF, login.ErrDenied, 2},
		{"resumed", true, &pgconn.PgError{Code: "57P01"}, nil, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			n := 0
			_, err := checkDirectory(t.Context(), test.inside, func(context.Context) ([]storage.InterludeServersRow, error) {
				n++
				if n == 1 {
					return nil, test.first
				}
				return nil, test.second
			})
			expected := test.first
			if test.want == 2 {
				expected = test.second
			}
			if n != test.want || !errors.Is(err, expected) {
				t.Fatal(n, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	n := 0
	_, err := checkDirectory(ctx, true, func(context.Context) ([]storage.InterludeServersRow, error) {
		n++
		cancel()
		return nil, io.EOF
	})
	if n != 1 || !errors.Is(err, context.Canceled) {
		t.Fatal(n, err)
	}
}
