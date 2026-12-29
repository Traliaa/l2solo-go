//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type killBoundary struct {
	phase        string
	simultaneous bool
	writer       atomic.Pointer[pgx.Conn]
	spoilArmed   atomic.Bool
}

func (b *killBoundary) stop() {
	fmt.Println("kill boundary", b.phase)
	if b.simultaneous {
		// The parent stops both processes at this exact transaction boundary.
		time.Sleep(45 * time.Second)
		panic("missed simultaneous crash")
	}
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		panic(err)
	}
	if err := p.Kill(); err != nil {
		panic(err)
	}
}
func (b *killBoundary) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if b.spoilArmed.Load() && ((b.phase == "death" && strings.HasPrefix(d.SQL, "-- name: SaveSpoilCorpses")) || (b.phase != "death" && strings.HasPrefix(d.SQL, "-- name: TakeSpoil"))) {
		b.writer.Store(c)
	}
	if strings.HasPrefix(d.SQL, "-- name: SaveVisibleLoot") {
		if b.phase == "before" {
			b.stop()
		}
		if b.phase == "after" {
			b.writer.Store(c)
		}
	}
	if b.phase == "pickup" && strings.Contains(d.SQL, "UPDATE public.local_loot_journal SET delivered_at") {
		b.writer.Store(c)
	}
	if b.writer.Load() == c && strings.EqualFold(d.SQL, "commit") {
		if b.phase == "pickup" || b.phase == "rollback" {
			b.stop()
		}
		return context.WithValue(ctx, commitKey{}, true)
	}
	return ctx
}
func (b *killBoundary) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err == nil && ctx.Value(commitKey{}) == true {
		b.stop()
	}
}

func TestKillCrash(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if phase := os.Getenv("TEST_KILL_PHASE"); phase != "" {
		db := openBotWorldDB(t, journalDB, &killBoundary{phase: phase})
		g := huntFixture(t, db, 0, false)()
		configureHunt(g, journalGroups)
		flat := g.geo
		g.geo = &region{lookup: func([2]int32) *region { return flat }}
		setupHuntDrops(g, true)
		w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups)}
		must(w.enter(ctx))
		if len(w.owned) != 3000 {
			t.Fatal("missing bots")
		}
		clients := connectGuests(t, ctx, g, phase != "before", 0)
		for _, c := range clients {
			c.probe(t)
		}
		now := time.Now()
		switch phase {
		case "before", "after":
			for i, p := range w.parties {
				n := g.mobiles[2*i]
				for j, b := range p.roster {
					s := p.members[b.ID]
					s.writes = &w.writes
					damage := n.maxHP / 3
					if j == 2 {
						damage = n.hp
					}
					must(s.land(n, now, damage))
				}
			}
			if len(w.writes.kills) != 1000 || len(g.ground.items) != 0 {
				t.Fatal("premature publication", len(w.writes.kills))
			}
			for _, k := range w.writes.kills {
				if len(k.drops) != 3 || len(k.shares) != 3 || !k.target.resolving || k.target.hp == 0 {
					t.Fatal("incomplete kill")
				}
			}
		case "pickup":
			g.ground.Lock()
			var piles []*pile
			for _, v := range g.ground.items {
				piles = append(piles, v)
			}
			g.ground.Unlock()
			if len(piles) != 3000 {
				t.Fatal("missing piles", len(piles))
			}
			for _, v := range piles {
				s := w.owners[v.owner]
				if s == nil {
					t.Fatal("bad owner")
				}
				// Put the fixture at the recovered location to isolate pickup from pathfinding.
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = v.x, v.y, v.z
				s.writes = &w.writes
				must(s.pick(v.id, now))
				must(s.pick(v.id, now))
			}
			if len(w.writes.pickups) != 3000 {
				t.Fatal("claim count", len(w.writes.pickups))
			}
		case "recover", "again":
			g.ground.Lock()
			n := len(g.ground.items)
			g.ground.Unlock()
			if n != 0 {
				t.Fatal("ground resurrected", n)
			}
			for _, p := range w.parties {
				var mats, swords int32
				for _, b := range p.roster {
					s := p.members[b.ID]
					if s.count(57) != 10 {
						t.Fatal("coins", s.user, s.count(57))
					}
					for _, h := range s.bag() {
						switch h.ItemID {
						case 1:
							swords += h.Quantity
						case 1870:
							mats += h.Quantity
						}
					}
				}
				if mats != 3 || swords != 1 {
					t.Fatal("wrong party goods", mats, swords)
				}
			}
			for _, c := range clients {
				must(c.Close())
			}
			clients[0].stop()
			return
		default:
			t.Fatal("unknown phase")
		}
		must(w.writes.flush(ctx, g, 30*time.Second))
		t.Fatal("missed crash")
	}
	db := seedJournal(t)
	var xp int64
	for _, phase := range []string{"before", "after", "pickup", "recover", "again"} {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKillCrash$", "-test.v")
		cmd.Env = append(os.Environ(), "TEST_KILL_PHASE="+phase)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		killed := errors.As(err, &exit) && exit.ExitCode() == -1 && strings.Contains(string(out), "kill boundary "+phase)
		expectCrash := phase != "recover" && phase != "again"
		if killed != expectCrash || (!expectCrash && err != nil) || strings.Contains(string(out), "DATA RACE") {
			t.Fatalf("%s %v %s", phase, err, out[max(0, len(out)-1000):])
		}
		var sum int64
		var rewarded, ground, coins, materials, swords, open, done int
		must(db.QueryRowContext(ctx, `SELECT sum(xp),count(*) FILTER(WHERE xp>0), (SELECT count(*) FROM public.visible_loot),
   (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=57),
   (SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE item_id=1870),
   (SELECT count(distinct object_id) FROM interlude_items WHERE item_id=1 AND quantity=1),
   (SELECT count(*) FROM public.local_loot_journal WHERE delivered_at IS NULL),
   (SELECT count(delivered_at) FROM public.local_loot_journal)
   FROM interlude_characters WHERE owner_name LIKE 'localbot%'`).Scan(&sum, &rewarded, &ground, &coins, &materials, &swords, &open, &done))
		t.Logf("phase=%s bots=3000 TCP=2 xp=%d rewarded=%d ground=%d coins=%d materials=%d swords=%d pending=%d done=%d", phase, sum, rewarded, ground, coins, materials, swords, open, done)
		if phase == "after" {
			xp = sum
		}
		if phase == "before" {
			if sum != 0 || ground+coins+materials+swords+open+done != 0 {
				t.Fatal("partial kill")
			}
		} else if sum != xp || xp == 0 || rewarded != 3000 {
			t.Fatal("lost or duplicated XP")
		}
		if phase == "after" || phase == "pickup" {
			if ground != 3000 || coins+materials+swords+done != 0 || (phase == "pickup" && open != 1) || (phase == "after" && open != 0) {
				t.Fatal("wrong ground state")
			}
		} else if phase != "before" && (ground != 0 || coins != 30000 || materials != 3000 || swords != 1000 || open != 0 || done != 1) {
			t.Fatal("wrong delivery")
		}
	}
}
