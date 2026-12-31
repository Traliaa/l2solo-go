package interlude

import (
	"slices"
	"testing"
	"time"
)

func testBartzStallTimeoutStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_STALL_TIMEOUT", "1")
	t.Setenv("TEST_TRIO_STALL_TIMEOUT", "1")
	t.Setenv("TEST_TRIO_RAID_TRAVEL", "1")
	for _, name := range []string{"TEST_TRIO_MASS", "TEST_TRIO_COALITION", "TEST_TRIO_ROUTE", "L2SOLO_BARTZ_MASS", "L2SOLO_BARTZ_CLAN"} {
		t.Setenv(name, "")
	}
	testBartzRaidStorage(t, g)
}

func checkRaidStallTimeout(t *testing.T, w *worldTrio, r *raidParty, now time.Time) time.Time {
	t.Helper()
	p := w.parties[0]
	if err := w.partyTick(now); err != nil || p.raid.travel == nil {
		t.Fatal("expected a registered march", err)
	}
	v := p.raid.travel
	medic := v.teams[0].raid.medic
	from := position(medic.selected)
	if len(v.progress) != 3*len(w.parties) || len(medic.move.path) == 0 || v.boss != r.boss {
		t.Fatal("missing initial walk")
	}
	// Advance everyone except the medic, then run only the raid monitor.
	// No movement or deadline is edited to simulate the delayed walker.
	for _, s := range w.members {
		if s != medic {
			s.advance(s.move.start.Add(500 * time.Millisecond))
		}
	}
	if err := w.bartzRaidTravel(now.Add(16 * time.Second)); err != nil || p.raid.travel != v {
		t.Fatal("lost waiting time", err, len(v.progress))
	}
	if !v.progress[v.teams[0].raid.tank].last.After(v.progress[medic].last) {
		t.Fatal("the leader did not advance independently")
	}
	now = now.Add(17 * time.Second)
	if err := w.bartzRaidTravel(now); err != nil {
		t.Fatal(err)
	}
	if position(medic.selected) != from || r.guards[0].hp != r.guards[0].maxHP || r.boss.hp != r.boss.maxHP {
		t.Fatal("moved the delayed walker or started combat")
	}
	for _, team := range w.parties {
		if team.raid.travel != nil || team.raid.boss != nil || !team.raid.retry.Equal(now.Add(time.Minute)) {
			t.Fatal("missing shared release")
		}
		for _, s := range team.members {
			if len(s.move.path) != 0 || s.actor.cc != nil || s.auto != nil {
				t.Fatal("early attack or unfinished command")
			}
		}
	}
	if err := w.bartzRaidTravel(now.Add(59 * time.Second)); err != nil || p.raid.travel != nil {
		t.Fatal("early retry", err)
	}
	t.Log("stalled medic released the march, waiting one minute before retry")
	return now.Add(time.Minute)
}

func TestBartzStallTimeoutPulse(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STALL_TIMEOUT", "1")
	for _, groups := range []int{1, 2} {
		w, r := raidTravelWorld(t, groups, 1300)
		now := checkRaidStallTimeout(t, w, r, time.Now())
		for i := 0; i < 200 && w.parties[0].raid.boss == nil; i++ {
			if err := w.partyTick(now); err != nil {
				t.Fatal(err)
			}
			now = now.Add(100 * time.Millisecond)
		}
		for _, p := range w.parties {
			if p.raid.boss != r.boss || p.raid.target != r.guards[0] {
				t.Fatal("lost raid after retry", groups)
			}
		}
	}
}

func TestBartzStallTimeoutBounds(t *testing.T) {
	for _, mode := range []string{"off", "foreign", "progress", "jitter", "hard", "replan"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_STALL_TIMEOUT", "1")
			t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "")
			if mode == "off" {
				t.Setenv("L2SOLO_BARTZ_STALL_TIMEOUT", "")
			}
			if mode == "replan" {
				t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "1")
			}
			w, _ := raidTravelWorld(t, 1, 1300)
			p := w.parties[0]
			now := time.Now()
			run := func(at time.Time, want bool) {
				t.Helper()
				if err := w.bartzRaidTravel(at); err != nil || (p.raid.travel != nil) != want {
					t.Fatal("unexpected journey state", at.Sub(now), want, err)
				}
			}
			run(now, true)
			v := p.raid.travel
			s := v.teams[0].raid.medic
			for _, other := range p.members {
				if other != s {
					other.advance(other.move.start.Add(10 * time.Second))
				}
			}
			switch mode {
			case "off":
				run(now.Add(17*time.Second), true)
				if v.progress != nil || v.trace != nil {
					t.Fatal("inactive tracking")
				}
			case "foreign":
				s.move.path = slices.Clone(s.move.path)
				run(now.Add(17*time.Second), false)
				if len(s.move.path) == 0 {
					t.Fatal("cancelled unrelated move")
				}
			case "progress":
				s.advance(s.move.start.Add(200 * time.Millisecond))
				run(now.Add(15*time.Second), true)
				run(now.Add(31*time.Second), true)
				run(now.Add(31*time.Second+time.Nanosecond), false)
			case "jitter":
				s.selected.PosX++
				run(now.Add(15*time.Second), true)
				s.selected.PosX--
				run(now.Add(17*time.Second), false)
			case "hard":
				s.advance(s.move.start.Add(200 * time.Millisecond))
				run(v.until, false)
			case "replan":
				s.stopMoving()
				now = now.Add(time.Second)
				run(now, true)
				if !v.rerouted || !v.progress[s].repaired {
					t.Fatal("missing recovery interval")
				}
				for _, other := range p.members {
					if other != s {
						other.advance(other.move.start.Add(10 * time.Second))
					}
				}
				run(now.Add(24*time.Second), true)
				run(now.Add(25*time.Second), false)
			}
		})
	}
}
