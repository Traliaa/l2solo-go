//go:build localdev && botworldtest && unix

package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Private, single-host clusters only. The caller exclusively controls
// startup. No promotion on a socket timeout or an unreachable remote host.
func followLocalPrimary(ctx context.Context, primary, standby string) error {
	pidfile := filepath.Join(primary, "postmaster.pid")
	data, err := os.ReadFile(pidfile)
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.SplitN(string(data), "\n", 2)[0])
	if err != nil || pid <= 1 {
		return errors.New("invalid private postmaster pid")
	}
	if _, err = os.Stat(filepath.Join(standby, "standby.signal")); err != nil {
		return err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if _, err = os.Stat(pidfile); !os.IsNotExist(err) {
				continue
			}
			if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
				continue
			}
			// Both independent checks must agree that the old writer has exited.
			promote, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			output, e := exec.CommandContext(promote, "pg_ctl", "-D", standby, "-w", "promote").CombinedOutput()
			if e != nil {
				return fmt.Errorf("private promotion: %w %s", e, output)
			}
			return nil
		}
	}
}
