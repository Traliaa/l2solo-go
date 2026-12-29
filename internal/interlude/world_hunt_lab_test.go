package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Called only from TestWorldOneTrio after its empty loopback database check.
func testHunt500(t *testing.T, g *Game, duration string) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(query string, args ...any) {
		t.Helper()
		_, err := g.db.ExecContext(ctx, query, args...)
		must(err)
	}
	if os.Getenv("CT0_STARTER_ZONES") != "1" {
		t.Fatal("requires CT0_STARTER_ZONES=1")
	}
	dur, err := time.ParseDuration(duration)
	must(err)
	upgrade, err := os.ReadFile("../../scripts/world_one_population.sql")
	must(err)
	run(string(upgrade))
	run(`UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"500"}' WHERE server_id=1`)
	if path := os.Getenv("TEST_HUNT_START"); path != "" {
		for i := 4; i <= 500; i += 18 {
			run("SELECT ensure_world_one_starters($1,$2)", i, min(500, i+17))
		}
		f, e := os.Open(path)
		must(e)
		defer func() { must(f.Close()) }()
		for i := 1; i <= 500; i++ {
			var slot, x, y, z, xp, sp int
			_, e = fmt.Fscan(f, &slot, &x, &y, &z, &xp, &sp)
			must(e)
			if i != slot {
				t.Fatal("invalid slot", slot)
			}
			run("UPDATE interlude_characters c SET pos_x=$2,pos_y=$3,pos_z=$4,xp=$5,sp=$6 FROM world_one_population_ready r WHERE r.slot=$1 AND c.object_id=r.actor", slot, x, y, z, xp, sp)
		}
	}
	c, e := g.db.Conn(ctx)
	must(e)
	defer func() { must(c.Close()) }()
	w := worldTrio{g: g, conn: c}
	defer func() { must(w.close()) }()
	for len(w.members) < 500 {
		n := len(w.members)
		must(w.refresh(ctx))
		if n == len(w.members) {
			t.Fatal("admission stalled", n)
		}
	}
	type initial struct {
		p  point
		xp int64
	}
	start := map[*play]initial{}
	for _, s := range w.members {
		start[s] = initial{position(s.selected), s.selected.Xp}
	}
	progress := map[*play]bool{}
	learned := map[*play]bool{}
	returned := map[*play]bool{}
	begin := time.Now()
	next := begin
	poll := begin
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		now := time.Now()
		if !now.Before(poll) {
			must(w.refresh(ctx))
			poll = now.Add(2 * time.Second)
		}
		must(w.olympiad(ctx, now))
		must(w.market(now))
		w.beginHunts()
		for _, p := range w.parties {
			trip := p.trip
			must(w.hunt(p, now))
			if trip != nil && trip.step.lesson.ID != 0 && trip.back && p.trip == nil && distance3(position(trip.actor.selected), p.rendezvous(trip.actor)) < 240 {
				returned[trip.actor] = true
			}
			for _, s := range p.members {
				if distance3(start[s].p, position(s.selected)) > 50 || s.selected.Xp > start[s].xp {
					progress[s] = true
				}
				if len(s.learned) > 0 {
					learned[s] = true
				}
			}
		}
		if now.Before(next) && time.Since(begin) < dur {
			continue
		}
		next = now.Add(30 * time.Second)
		xp, moved, grouped, split, trips, back, activeTeams := 0, 0, 0, 0, 0, 0, 0
		for _, p := range w.parties {
			far, gain := false, false
			if p.trip != nil {
				trips++
				if p.trip.back {
					back++
				}
			}
			for _, s := range p.members {
				if s.selected.Xp > start[s].xp {
					xp++
					gain = true
				}
				if distance3(start[s].p, position(s.selected)) > 50 {
					moved++
				}
				if r := s.actor.roster(); r != nil && r == p.members[0].actor.roster() && len(r.members) == len(p.members) {
					grouped++
				}
				for _, a := range p.members {
					if distance3(position(s.selected), position(a.selected)) >= 3000 {
						far = true
					}
				}
			}
			if far {
				split++
			}
			if gain {
				activeTeams++
			}
		}
		t.Log("activity", len(progress), "learned roster", len(learned), "lesson returns", len(returned))
		t.Log("summary", time.Since(begin).Round(time.Second), "grouped", grouped, "xp", xp, "moved", moved, "teams", activeTeams, "split", split, "trips", trips, "back", back)
		if time.Since(begin) >= dur {
			for _, s := range w.members {
				if !progress[s] {
					t.Log("no progress", s.selected.Name, position(s.selected))
				}
			}
			if grouped != 500 || len(w.parties) != 168 || xp == 0 {
				t.Fatal("incomplete hunt")
			}
			return
		}
	}
}

func checkResumedHunters(t *testing.T, g *Game, player *play, want int) {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	total, near := 0, 0
	var roster *partyRoster
	for a := range g.chat {
		if a == player.actor {
			continue
		}
		total++
		view := a.view.Load()
		r := a.roster()
		if !a.mapBot || view == nil || r == nil || len(r.members) != want || roster != nil && r != roster {
			t.Fatal("missing restored hunter or group", a.name)
		}
		roster = r
		visible := nearCell(cellID(position(player.selected)), cellID(view.point))
		if visible {
			near++
		}
		if (player.peers[a.id].actor == a) != visible {
			t.Fatal("wrong visibility after resume", a.name, view.point)
		}
	}
	if total != want || len(player.peers) != near {
		t.Fatal("restored hunters", total, "near", near, "visible", len(player.peers))
	}
}
