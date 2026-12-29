//go:build localdev && !unix

package localha

import (
	"context"
	"errors"
	"os/exec"
)

// The supervisor requires directory flock and POSIX process checks.
// Fail before touching a cluster if those guarantees are unavailable.
func Run(context.Context, []string, string, func(context.Context) *exec.Cmd) error {
	return errors.ErrUnsupported
}
