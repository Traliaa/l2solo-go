//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
)

type beforeStage struct {
	waiting atomic.Int32
	kills   atomic.Bool
	writers sync.Map
}

func (b *beforeStage) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if b.kills.Load() {
		if strings.Contains(d.SQL, "-- name: SaveVisibleLoot") {
			b.writers.Store(c, true)
		}
		if strings.EqualFold(d.SQL, "commit") {
			if _, ok := b.writers.LoadAndDelete(c); ok {
				return context.WithValue(ctx, commitKey{}, true)
			}
		}
		return ctx
	}
	if strings.Contains(d.SQL, "-- name: StageSoloPickup") {
		b.waiting.Add(1)
		<-ctx.Done()
	}
	return ctx
}
func (b *beforeStage) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err == nil && ctx.Value(commitKey{}) == true {
		b.waiting.Add(1)
		// Both handlers must still be blocked at the crash.
		<-ctx.Done()
		b.waiting.Add(-1)
	}
}

func TestVisibleCrash(t *testing.T) {
	players := os.Getenv("TEST_PLAYER_KILLS") == "1"
	boundary := "both TCP clients before StageSoloPickup"
	if players {
		boundary = "both TCP kills committed before publication"
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("TEST_VISIBLE_CHILD") == "1" {
		b := new(beforeStage)
		db := openBotWorldDB(t, journalDB, b)
		g := huntFixture(t, db, 0, false)()
		configureHunt(g, journalGroups)
		flat := g.geo
		g.geo = &region{lookup: func([2]int32) *region { return flat }}
		setupHuntDrops(g, true)
		w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups), writeTimeout: 10 * time.Second}
		must(w.enter(ctx))
		if len(w.owned) != 3000 {
			t.Fatal("bot count")
		}
		if players {
			for i := range 2 {
				m := &npc{id: 920000 + int32(i), point: point{int32(i*20 + 5), 0, spawnZ}, hp: 5, maxHP: 5, data: &npcData{Type: "Monster", Level: 1, ID: 21001}}
				m.data.Stats.Defence.Physical = 1
				m.data.Reward.XP = 100
				m.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 17, Max: 17, Chance: 100}}}}
				g.mobiles = append(g.mobiles, m)
			}
		}
		guests := joinGuests(t, ctx, g)
		now := time.Now()
		killed := false
		for i := 0; i < 200 && !killed; i++ {
			now = now.Add(100 * time.Millisecond)
			must(w.pulseWithContext(ctx, now))
			for _, n := range g.mobiles {
				if n.hp == 0 {
					killed = true
					break
				}
			}
		}
		if !killed {
			t.Fatal("no combat")
		}
		b.kills.Store(players)
		for i, c := range guests {
			if players {
				target := packet{4}.ints(920000+int32(i), 0, 0, spawnZ).bytes(0)
				must(c.send(target, target))
			} else {
				c.request(t, c.offer(t, g, 1))
			}
		}
		deadline := time.Now().Add(6 * time.Second)
		for b.waiting.Load() != 2 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if b.waiting.Load() != 2 {
			t.Fatal("missing boundary", boundary, b.waiting.Load())
		}
		fmt.Println("3000 active bots, combat,", boundary)
		proc, err := os.FindProcess(os.Getpid())
		must(err)
		must(proc.Kill())
		t.Fatal("process survived")
	}
	db := seedJournal(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVisibleCrash$", "-test.v")
	cmd.Env = append(os.Environ(), "TEST_VISIBLE_CHILD=1")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != -1 || !strings.Contains(string(out), boundary) || strings.Contains(string(out), "DATA RACE") {
		t.Fatalf("crash: %v %s", err, out[max(0, len(out)-1000):])
	}
	check := func(expected int) {
		var ground, done, requests, coins int
		must(db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM public.visible_loot WHERE amount=17),count(delivered_at),count(*),
 (SELECT coalesce(sum(quantity),0) FROM interlude_items i JOIN interlude_characters c ON c.object_id=i.character_id WHERE c.owner_name IN ('guestone','guesttwo') AND i.item_id=57) FROM public.solo_pickups`).Scan(&ground, &done, &requests, &coins))
		t.Logf("ground=%d receipts=%d requests=%d adena=%d", ground, done, requests, coins)
		if ground != 2-expected || done != expected || requests != expected || coins != 17*expected {
			t.Fatal("loot mismatch")
		}
	}
	t.Log("SIGKILL with 3000 hunting bots and 2 TCP players", boundary)
	if players {
		var rewarded int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_characters WHERE owner_name IN ('guestone','guesttwo') AND xp=100").Scan(&rewarded))
		if rewarded != 2 {
			t.Fatal("player XP", rewarded)
		}
	}
	check(0)
	must(goose.SetDialect("postgres"))
	must(goose.Down(db, "migrations"))
	if e := goose.Down(db, "migrations"); e == nil || !strings.Contains(e.Error(), "Recover visible") {
		t.Fatal("unsafe downgrade", e)
	}
	must(goose.Up(db, "migrations"))
	for pass := 0; pass < 2; pass++ {
		g := huntFixture(t, db, 0, false)()
		configureHunt(g, journalGroups)
		flat := g.geo
		g.geo = &region{lookup: func([2]int32) *region { return flat }}
		setupHuntDrops(g, true)
		w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups), writeTimeout: 10 * time.Second}
		must(w.enter(ctx))
		if len(w.owned) != 3000 {
			t.Fatal("missing bots")
		}
		guests := connectGuests(t, ctx, g, true, int32(pass)*17)
		must(w.pulseWithContext(ctx, time.Now()))
		for _, c := range guests {
			g.ground.Lock()
			var id int32
			for _, v := range g.ground.items {
				if v.owner == c.id {
					id = v.id
				}
			}
			g.ground.Unlock()
			if pass == 0 {
				if id == 0 {
					t.Fatal("missing restored pile")
				}
				c.request(t, packet{4}.ints(id, 0, 0, spawnZ).bytes(0))
				if players {
					for {
						msg := c.wait(t, 13)
						if len(msg) >= 9 && int32(le.Uint32(msg[5:])) == id {
							break
						}
					}
					c.probe(t)
				} else {
					c.received(t)
				}
			} else if id != 0 {
				t.Fatal("pile resurrected")
			}
			c.probe(t)
		}
		check(2)
		for _, c := range guests {
			must(c.Close())
		}
		guests[0].stop()
		t.Logf("restart=%d bots=%d players=2", pass+1, len(w.owned))
	}
}
