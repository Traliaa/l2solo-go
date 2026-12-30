package interlude

import (
	"context"
	"l2solo/internal/storage"
	"maps"
	"os"
	"testing"
	"time"
)

// testJointHunt runs only in an empty disposable database. Use the same
// game connection for the check after a simulated scheduler restart.
func jointMemory(t *testing.T, w *worldTrio, now time.Time) func(time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_MEMORY", "1")
	ctx := t.Context()
	conn, err := w.g.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	w.conn = conn
	fallback := worldTrio{g: w.g, conn: conn}
	fallback.syncBartzMemory(ctx, now)
	if fallback.notebook == nil || fallback.notebook.persistent {
		t.Fatal("missing storage must allow in-memory play")
	}
	script, err := os.ReadFile("../../scripts/world_one_bartz_memory.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.ExecContext(ctx, string(script)); err != nil {
		t.Fatal(err)
	}
	// This fixture creates the game role after migrations. Mirror only the
	// existing character lookup permission; the script grants memory access.
	if _, err = conn.ExecContext(ctx, "GRANT SELECT(object_id) ON public.interlude_characters TO l2solo_game; SET ROLE l2solo_game"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, e := conn.ExecContext(context.Background(), "RESET ROLE"); e != nil {
			t.Error(e)
		}
	})
	w.syncBartzMemory(ctx, now)
	if w.notebook == nil || !w.notebook.persistent || len(w.memory) != 0 {
		t.Fatal("expected empty storage")
	}
	return func(end time.Time) {
		t.Helper()
		if len(w.memory) != 18 {
			t.Fatalf("expected 3 groups x 6 bot pairs, got %d", len(w.memory))
		}
		for _, p := range w.parties {
			for _, a := range p.members {
				for _, b := range p.members {
					if a == b {
						continue
					}
					key := bartzPair{a.selected.ObjectID, b.selected.ObjectID}
					if w.memory[key].n != 10 {
						t.Fatalf("expected 10 fights for %v, got %+v", key, w.memory[key])
					}
				}
			}
		}
		w.syncBartzMemory(ctx, end.Add(time.Minute))
		if len(w.notebook.dirty) != 0 {
			t.Fatal("pending observations after checkpoint")
		}
		fresh := worldTrio{g: w.g, conn: conn}
		fresh.syncBartzMemory(ctx, end)
		if !maps.Equal(fresh.memory, w.memory) {
			t.Fatal("partner history lost on restart")
		}
		for key := range fresh.memory {
			fresh.rememberPartner(key, bartzOutcome{died: true})
			break
		}
		fresh.flushBartzMemory(ctx)
		again := worldTrio{g: w.g, conn: conn}
		again.syncBartzMemory(ctx, end)
		if !maps.Equal(again.memory, fresh.memory) || maps.Equal(again.memory, w.memory) {
			t.Fatal("update not persisted")
		}
	}
}

func TestBartzNotebookLimit(t *testing.T) {
	var w worldTrio
	w.initNotebook()
	o := bartzOutcome{kills: 1, shared: 1}
	for i := range int32(bartzMemoryLimit) {
		w.rememberPartner(bartzPair{1, i + 2}, o)
	}
	w.rememberPartner(bartzPair{1, 2}, o)
	w.rememberPartner(bartzPair{1, bartzMemoryLimit + 2}, o)
	if len(w.memory) != bartzMemoryLimit || w.memory[bartzPair{1, 2}].n != 2 || w.memory[bartzPair{1, 3}].n != 0 || len(w.notebook.dirty) != 0 {
		t.Fatal("wrong LRU eviction")
	}
}

func TestBartzObservations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		expected float64
	}{
		{"timeout", -.78}, {"death", -1}, {"unrewarded", 0}, {"abandoned", 0}, {"guest", 0}, {"changed", 0}, {"reward", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, lead, mate := spacingPair(t)
			var w worldTrio
			w.initNotebook()
			now := time.Now()
			n := &npc{data: &npcData{Type: "Monster"}, hp: 100}
			n.data.Reward.XP = 100
			p.focus = n
			w.observeBartzPull(p, now)
			if p.observation == nil {
				t.Fatal("fight not observed")
			}
			switch tc.name {
			case "death":
				mate.health = 0
			case "unrewarded":
				n.hp = 0
			case "abandoned":
				p.focus = nil
			case "guest":
				mate.worldBot = false
				mate.health = 0
			case "changed":
				p.members[0], p.members[1] = mate, lead
				mate.health = 0
			case "reward":
				n.hp = 0
				for _, s := range p.members {
					s.actor.publishAward(storage.AwardInterludeRow{Xp: 20})
				}
			case "timeout":
				now = now.Add(90 * time.Second)
			}
			w.observeBartzPull(p, now.Add(time.Second))
			w.observeBartzPull(p, now.Add(2*time.Second))
			w.observeBartzPull(p, now.Add(95*time.Second))
			if tc.expected == 0 && len(w.memory) != 0 {
				t.Fatal("unexpected observation", w.memory)
			}
			if tc.expected != 0 {
				stat := w.memory[bartzPair{1, 2}]
				if stat.n != 1 || stat.avg != tc.expected {
					t.Fatalf("expected one result of %f, got %+v", tc.expected, stat)
				}
			}
		})
	}
}
