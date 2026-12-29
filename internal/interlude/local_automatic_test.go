//go:build localdev && botworldtest

package interlude

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"l2solo/internal/localha"
)

func TestAutomaticRecovery(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_AUTOMATIC") != "1" {
		t.Skip("use scripts/check_solo_world.sh automatic")
	}
	if phase := os.Getenv("TEST_AUTO_PHASE"); phase != "" {
		t.Setenv(journalDB, os.Getenv("DATABASE_URL"))
		runSpoilPhase(t, phase, true)
		if phase == "finish" {
			(&killBoundary{phase: phase, simultaneous: true}).stop()
		}
		return
	}
	testJournalPostgres(t, autoMode)
}

// The fault injector can only stop a temporary node and its game process.
// It has no role in selecting, promoting or starting their replacements.
type autoFault struct {
	cmd                 *exec.Cmd
	phase, dir, replica string
	log                 strings.Builder
	at, ready, since    time.Time
	err                 error
}

func (f *autoFault) Write(p []byte) (int, error) {
	n, err := f.log.Write(p)
	recent := f.log.String()[max(0, f.log.Len()-n-64):]
	if f.ready.IsZero() && strings.Contains(recent, "sessions ready "+f.phase+"\n") {
		f.ready = time.Now()
		if f.replica != "" {
			// Lose just the synchronous standby while both clients are in game.
			f.err = exec.Command("pg_ctl", "-D", f.replica, "-m", "immediate", "-w", "stop").Run()
		}
	}
	if f.at.IsZero() && strings.Contains(recent, "kill boundary "+f.phase+"\n") {
		f.at = time.Now()
		var stop *exec.Cmd
		if f.dir != "" {
			stop = exec.Command("pg_ctl", "-D", f.dir, "-m", "immediate", "-w", "stop")
			f.err = stop.Start()
		}
		if e := f.cmd.Process.Kill(); e != nil {
			f.err = e
		}
		if stop != nil && stop.Process != nil {
			if e := stop.Wait(); e != nil {
				f.err = e
			}
		}
	}
	return n, err
}

func autoHunt(t *testing.T, ctx context.Context, dirs []string, ports []int, password, timeline string) {
	phases := []string{"death", "pickup", "rollback", "paid", "finish", "again"}
	var last *autoFault
	var final replicaSnapshot
	attempts := 0
	inspect := func(index int) {
		if last != nil && (last.ready.IsZero() || last.err != nil || strings.Contains(last.log.String(), "DATA RACE") || (last.phase != "again" && last.at.IsZero())) {
			t.Fatalf("fault %s %v %s", last.phase, last.err, last.log.String()[max(0, last.log.Len()-1200):])
		}
		writer := min(index, 4) % len(ports)
		read := func(i int) replicaSnapshot {
			t.Setenv("TEST_OBSERVE_DB", fmt.Sprintf("postgres://solo:%s@127.0.0.1:%d/postgres?sslmode=disable", password, ports[i]))
			db := openBotWorldDB(t, "TEST_OBSERVE_DB", nil)
			defer func() { _ = db.Close() }()
			if i == writer {
				next := checkSync(t, db, ports[i])
				if index > 0 && (next != timeline) != (index <= 4) {
					t.Fatal("unexpected timeline", timeline, next)
				}
				timeline = next
			}
			if last != nil {
				checkCombined(t, db, last.phase)
			}
			return readReplica(t, db, i != writer, ports[i])
		}
		if index == 0 {
			return
		}
		if !last.since.IsZero() {
			t.Logf("sessions restored phase=%s elapsed=%s", last.phase, last.ready.Sub(last.since))
		}
		current := read(writer)
		for j := 1; j < len(ports); j++ {
			replica := (writer + j) % len(ports)
			if !current.equal(read(replica)) {
				t.Fatal("replica diverged", replica)
			}
		}
		if last.phase == "finish" {
			final = current
		}
		if last.phase == "again" && !final.equal(current) {
			t.Fatal("replay changed inventory or journal")
		}
		t.Logf("phase=%s bots=3000 TCP=2 writer=%d timeline=%s identical_rows=%d", last.phase, writer, timeline, len(current.items))
	}
	// The factory only supplies the workload. Run decides if and when to
	// spawn it and overrides DATABASE_URL independently of the observer.
	err := localha.Run(ctx, dirs, os.Getenv(journalDB), func(child context.Context) *exec.Cmd {
		if attempts >= len(phases) {
			t.Fatalf("unexpected restart %s", last.log.String()[max(0, last.log.Len()-1100):])
		}
		inspect(attempts)
		if last != nil {
			t.Logf("automatic relaunch after %s in %s", last.phase, time.Since(last.at))
		}
		phase := phases[attempts]
		cmd := exec.CommandContext(child, os.Args[0], "-test.run=^TestAutomaticRecovery$", "-test.v")
		cmd.Env = append(os.Environ(), "TEST_AUTO_PHASE="+phase, journalDB+"=")
		var since time.Time
		if last != nil {
			since = last.at
		}
		last = &autoFault{cmd: cmd, phase: phase, since: since}
		if phase == "finish" {
			last.replica = dirs[(attempts+1)%len(dirs)]
		}
		if attempts < 4 {
			last.dir = dirs[attempts%len(dirs)]
		}
		cmd.Stdout, cmd.Stderr = last, last
		attempts++
		return cmd
	})
	if err != nil || attempts != len(phases) {
		t.Fatalf("automatic recovery: starts=%d error=%v", attempts, err)
	}
	inspect(attempts)
}
