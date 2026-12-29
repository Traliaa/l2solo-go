//go:build localdev && botworldtest && !unix

package interlude

import (
	"context"
	"errors"
)

// Never infer fencing from a missing PID file on unsupported platforms.
func followLocalPrimary(context.Context, string, string) error { return errors.ErrUnsupported }
