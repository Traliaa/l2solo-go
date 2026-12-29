//go:build localdev && botworldtest

package interlude

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCombinedFailover(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_COMBINED") != "1" {
		t.Skip("use scripts/check_solo_world.sh combined")
	}
	if phase := os.Getenv("TEST_COMBINED_PHASE"); phase != "" {
		runSpoilPhase(t, phase, true)
		return
	}
	testJournalPostgres(t, combinedMode)
}

func combinedPhase(t *testing.T, ctx context.Context, phase, data string) bool {
	t.Helper()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCombinedFailover$", "-test.v")
	cmd.Env = append(os.Environ(), "TEST_COMBINED_PHASE="+phase)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	scanner := bufio.NewScanner(pipe)
	var stop *exec.Cmd
	for scanner.Scan() {
		line := scanner.Text()
		out.WriteString(line + "\n")
		if line == "kill boundary "+phase && stop == nil {
			stop = exec.CommandContext(ctx, "pg_ctl", "-D", data, "-m", "immediate", "-w", "stop")
			if err = stop.Start(); err != nil {
				t.Error(err)
			}
			if err = cmd.Process.Kill(); err != nil {
				t.Error(err)
			}
		}
	}
	err = cmd.Wait()
	if stop != nil && stop.Process != nil {
		if e := stop.Wait(); e != nil {
			t.Fatal(e)
		}
	}
	var exit *exec.ExitError
	crash := phase != "finish" && phase != "again"
	killed := errors.As(err, &exit) && exit.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL
	if scanner.Err() != nil || crash != (stop != nil) || crash != killed || !crash && err != nil || strings.Contains(out.String(), "DATA RACE") {
		t.Fatalf("%s %v %v %s", phase, err, scanner.Err(), out.String())
	}
	t.Logf("phase=%s bots=3000 TCP=2 SIGKILL=%t primary_immediate=%t", phase, killed, stop != nil)
	return crash
}

func combinedPickup(t *testing.T, w *localWorld, clients []*guest, now time.Time) {
	g := w.game
	g.ground.Lock()
	var piles []*pile
	for _, v := range g.ground.items {
		piles = append(piles, v)
	}
	g.ground.Unlock()
	if len(piles) != 3002 {
		t.Fatal("ground", len(piles))
	}
	for _, c := range clients {
		for _, v := range piles {
			if v.owner != c.id {
				continue
			}
			c.request(t, packet{4}.ints(v.id, 0, 0, spawnZ).bytes(0))
			for {
				msg := c.wait(t, 13)
				if len(msg) >= 9 && int32(le.Uint32(msg[5:])) == v.id {
					break
				}
			}
			c.probe(t)
		}
		if c.coins != 17 {
			t.Fatal("guest loot")
		}
	}
	for _, v := range piles {
		s := w.owners[v.owner]
		if s == nil {
			continue
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = v.x, v.y, v.z
		s.writes = &w.writes
		for range 2 {
			if err := s.pick(v.id, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(w.writes.pickups) != 3000 {
		t.Fatal("missing claims")
	}
	if err := w.writes.flush(t.Context(), g, 30*time.Second); err != nil {
		t.Fatal(err)
	}
}

func checkCombined(t *testing.T, db *sql.DB, phase string) {
	t.Helper()
	type balance struct{ bodies, swept, ground, coins, mats, swords, unique, solo, openSolo, pending, done, rewarded int }
	var got balance
	err := db.QueryRowContext(t.Context(), `SELECT count(*),count(*) FILTER(WHERE swept),
 (SELECT count(*) FROM public.visible_loot),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=57),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=1870),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=1),
 (SELECT count(distinct object_id) FROM interlude_items WHERE item_id=1 AND quantity=1),
 (SELECT count(delivered_at) FROM public.solo_pickups),
 (SELECT count(*) FROM public.solo_pickups WHERE delivered_at IS NULL),
 (SELECT count(*) FROM public.local_loot_journal WHERE delivered_at IS NULL),
 (SELECT count(delivered_at) FROM public.local_loot_journal),
 (SELECT count(*) FROM interlude_characters WHERE xp>0)
 FROM public.spoil_corpses`).Scan(&got.bodies, &got.swept, &got.ground, &got.coins, &got.mats, &got.swords, &got.unique, &got.solo, &got.openSolo, &got.pending, &got.done, &got.rewarded)
	if err != nil {
		t.Fatal(err)
	}
	want := balance{bodies: 1002, rewarded: 3002}
	switch phase {
	case "death":
		want.ground = 3002
	case "pickup":
		// Deleting ground rows and crediting the batch roll back together.
		want.ground = 3000
		want.solo = 2
		want.pending = 1
		want.coins = 34
	default:
		want.solo = 2
		want.done = 1
		want.coins = 30034
		want.swept = map[string]int{"paid": 1, "finish": 1002, "again": 1002}[phase]
		want.swords = 1000 + want.swept
		want.unique = want.swords
		want.mats = 3 * want.swords
	}
	t.Logf("phase=%s %+v", phase, got)
	if got != want {
		t.Fatalf("expected %+v", want)
	}
}
