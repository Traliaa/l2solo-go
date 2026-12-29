//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"l2solo/internal/botconfig"
)

func managedGroups(v botconfig.Values) int {
	if !v.On("BotPopulation.enabled") {
		return 0
	}
	limit, _ := strconv.Atoi(v["BotPopulation.maxPlayingPopulation"])
	return min(limit/3, 4)
}

// Changes run between completed pulses. Host already recovered the world
// before accepting clients. A resize must never replay loot or reset NPCs.
func (g *Game) runManagedBots(parent context.Context) (err error) {
	// Finish the current pulse before leaving. Cancelling an in-flight
	// social-memory write can hide its commit from the revision tracker.
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	defer cancel()
	stopGrace := context.AfterFunc(parent, func() {
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			cancel()
		}
	})
	defer stopGrace()
	var local bool
	if err = g.db.QueryRowContext(ctx, `SELECT inet_server_addr()='127.0.0.1'::inet AND inet_server_port()<>5432 AND current_schema()='public'`).Scan(&local); err != nil {
		return err
	}
	if !local {
		return errors.New("managed bots require an isolated loopback world")
	}
	_, err = g.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS public.local_bot_runtime(world integer PRIMARY KEY,revision bigint NOT NULL,active integer NOT NULL,state text NOT NULL,seen timestamptz NOT NULL)`)
	if err != nil {
		return err
	}
	var w *localWorld
	behavior := &managedBehavior{kills: map[int32]int{}, half: learningCurve(g)}
	for _, cell := range g.npcs {
		for _, n := range cell {
			if n.raid != nil && n.raid.boss == n {
				behavior.bosses = append(behavior.bosses, n)
			}
		}
	}
	stop := func() error {
		if w == nil {
			return nil
		}
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		e := w.close(drain)
		clear(behavior.scenes)
		w = nil
		return e
	}
	defer func() {
		err = errors.Join(err, stop())
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = g.db.ExecContext(cleanup, "DELETE FROM public.local_bot_runtime WHERE world=$1", g.server.ID)
	}()
	stopSweep := startLootSweeper(ctx, g.db, time.Minute)
	defer stopSweep()
	var retry time.Time
	var previous int64
	refresh := func() error {
		read, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var rev int64
		var raw []byte
		if e := g.db.QueryRowContext(read, "SELECT revision,settings FROM public.bot_profile WHERE server_id=$1", g.server.ID).Scan(&rev, &raw); e != nil {
			slog.Warn("bot profile unavailable", "world", g.server.ID, "error", e)
			return nil
		}
		v, e := botconfig.Decode(raw)
		if e != nil {
			slog.Warn("invalid bot profile", "revision", rev)
			return nil
		}
		behavior.apply(v)
		want := managedGroups(v)
		if w != nil && len(w.parties) != want {
			if e = stop(); e != nil {
				return e
			}
		}
		state, active := "off", 0
		if want > 0 {
			if w != nil {
				w.beginScan(time.Now())
				if e = w.replaceMembers(ctx, time.Now()); e != nil {
					return e
				}
			}
			if w == nil && (rev != previous || time.Now().After(retry)) {
				w = &localWorld{game: g, behavior: behavior, population: &localPopulation{}, squad: make(map[*play]*localPartner), parties: make([]botParty, want)}
				w.beginScan(time.Now())
				if e = w.joinBots(ctx, true); e != nil {
					slog.Warn("managed bot group unavailable", "world", g.server.ID, "error", e)
					if e = stop(); e != nil {
						return e
					}
					retry = time.Now().Add(15 * time.Second)
				}
			}
			state = "waiting"
			if w != nil {
				for _, s := range w.owned {
					if s.inside && s.actor != nil {
						active++
					}
				}
			}
		}
		if active > 0 {
			state = "running"
		}
		previous = rev
		report, finish := context.WithTimeout(ctx, time.Second)
		defer finish()
		_, e = g.db.ExecContext(report, `INSERT INTO public.local_bot_runtime(world,revision,active,state,seen) VALUES($1,$2,$3,$4,now())
 ON CONFLICT(world) DO UPDATE SET revision=excluded.revision,active=excluded.active,state=excluded.state,seen=excluded.seen`, g.server.ID, rev, active, state)
		if e != nil {
			slog.Warn("bot status unavailable", "world", g.server.ID, "error", e)
		}
		return nil
	}
	poll := time.NewTicker(2 * time.Second)
	pulse := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	defer pulse.Stop()
	if err = refresh(); err != nil {
		return err
	}
	for parent.Err() == nil {
		select {
		case <-parent.Done():
			return nil
		case <-poll.C:
			if err = refresh(); err != nil {
				return err
			}
		case now := <-pulse.C:
			if w != nil {
				if err = w.pulseWithContext(ctx, now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
