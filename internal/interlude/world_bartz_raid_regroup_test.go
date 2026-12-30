package interlude

import (
	"testing"
	"time"
)

func marchingClans(t *testing.T) (*worldTrio, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "1")
	t.Setenv("L2SOLO_BARTZ_COALITION_TRAVEL", "1")
	w, b := coalitionWorld(t)
	dx := spawnX + 1300 - b.boss.x
	b.boss.x += dx
	b.guards[0].x += dx
	return w, b
}

func beginClanMarch(t *testing.T, w *worldTrio, now time.Time) *raidCoalition {
	t.Helper()
	if err := w.partyTick(now); err != nil {
		t.Fatal(err)
	}
	v := w.parties[0].raid.travel
	if v == nil || v.coalition == nil || v != w.parties[1].raid.travel || len(v.teams) != 2 || w.claims[v.boss] != v.teams[0].party {
		t.Fatal("missing reservation")
	}
	for _, s := range w.members {
		if len(s.move.path) == 0 || s.selected.PosX != spawnX || s.actor.looters.Load() != nil {
			t.Fatal("expected ordinary walk")
		}
	}
	return v.coalition
}

func finishClanMarch(t *testing.T, w *worldTrio, c *raidCoalition, now time.Time) time.Time {
	t.Helper()
	p, q := w.parties[0], w.parties[1]
	for i := 0; i < 200 && p.raid.travel != nil; i++ {
		now = now.Add(100 * time.Millisecond)
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		for _, s := range w.members {
			if s.actor.looters.Load() != nil || s.auto != nil || s.closingOn != nil || len(s.pending) > 0 {
				t.Fatal("premature engagement")
			}
		}
	}
	if p.raid.coalition != c || q.raid.coalition != c || c.confirmed || c.start.Before(now.Add(time.Second)) || p.raid.travel != nil || q.raid.travel != nil {
		t.Fatal("proposal did not preserve seats")
	}
	for _, s := range w.members {
		if distance3(position(s.selected), c.watch.boss.location()) > 500 {
			t.Fatal("missing member")
		}
	}
	if err := w.partyTick(now.Add(100 * time.Millisecond)); err != nil || !c.confirmed || p.raid.mass != nil {
		t.Fatal("second vote", err)
	}
	if err := w.partyTick(c.start); err != nil || p.raid.mass == nil || p.raid.mass != q.raid.mass || p.raid.mass.coalition != c || p.raid.tank.closingOn != c.watch.boss.raid.guards[0] {
		t.Fatal("channel and guard approach", err)
	}
	return c.start
}

func TestBartzRaidCoalitionTravel(t *testing.T) {
	w, b := marchingClans(t)
	now := time.Now()
	c := beginClanMarch(t, w, now)
	medic, tank := c.seats[1].raid.medic, c.seats[0].raid.tank
	medic.move.start = now.Add(4 * time.Second)
	if err := w.partyTick(now.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	at := position(tank.selected)
	now = now.Add(5 * time.Second)
	if err := w.partyTick(now); err != nil || len(tank.move.path) != 0 || at != position(tank.selected) || at.x <= spawnX || at.x >= spawnX+500 {
		t.Fatal("did not wait", err)
	}
	now = finishClanMarch(t, w, c, now)
	c.seats[1].raid.damage.health = 0
	w.beginHunts()
	if err := w.bartzMass(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, p := range w.parties {
		if p.raid.mass != nil || p.raid.regroup != c || p.raid.plan == nil || p.raid.plan.boss != b.boss {
			t.Fatal("channel not closed")
		}
		for _, s := range p.members {
			if s.actor.looters.Load() != nil {
				t.Fatal("member retained CC")
			}
		}
	}
}

func TestBartzRaidCoalitionTravelAdmission(t *testing.T) {
	for _, mode := range []string{"off", "no coalition", "wrong clan", "ordinary account", "guest", "guide", "one team", "other world", "floor", "colour"} {
		t.Run(mode, func(t *testing.T) {
			w, b := marchingClans(t)
			s := w.members[4]
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_COALITION_TRAVEL", "")
			case "no coalition":
				t.Setenv("L2SOLO_BARTZ_COALITION", "")
			case "wrong clan":
				s.actor.clan = clanRecord{}
			case "ordinary account":
				s.user = "Player"
				s.actor.owner = s.user
				s.selected.OwnerName = s.user
			case "guest":
				s.actor.mapBot = false
			case "guide":
				w.members[0].bags = nil
			case "one team":
				w.parties = w.parties[:1]
			case "other world":
				w.g.server.ID = 2
			case "floor":
				b.boss.z += 300
			case "colour":
				b.boss.data.Level = 22
			}
			if err := w.bartzRaidTravel(time.Now()); err != nil {
				t.Fatal(err)
			}
			v := w.parties[0].raid.travel
			if (v != nil) != (mode == "off" || mode == "no coalition") || v != nil && v.coalition != nil {
				t.Fatal("unexpected fallback")
			}
		})
	}
}

func TestBartzRaidCoalitionTravelAbort(t *testing.T) {
	for _, mode := range []string{"roster", "clan", "gone", "guide", "claim", "damage", "rights", "timeout", "disabled", "offline", "guard"} {
		t.Run(mode, func(t *testing.T) {
			w, b := marchingClans(t)
			now := time.Now()
			c := beginClanMarch(t, w, now)
			w.beginHunts()
			switch mode {
			case "roster":
				w.members[4].actor.party.Store(nil)
			case "clan":
				w.members[4].actor.clan = clanRecord{}
			case "gone":
				w.g.mobiles = nil
			case "guide":
				c.seats[0].leader.bags = nil
			case "claim":
				w.claims[b.boss] = &huntingParty{}
			case "damage":
				b.boss.damage = map[*participant]int64{{id: 99}: 1}
			case "rights":
				b.boss.rights.channel = &commandChannel{}
			case "timeout":
				now = now.Add(90 * time.Second)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_COALITION_TRAVEL", "")
			case "offline":
				w.members[4].actor.here.Store(nil)
			case "guard":
				b.guards[0].damage = map[*participant]int64{{id: 99}: 1}
			}
			if err := w.bartzRaidTravel(now); err != nil {
				t.Fatal(err)
			}
			for _, p := range w.parties {
				if p.raid.travel != nil || p.raid.regroup != nil || p.raid.mass != nil || !p.raid.retry.After(now) {
					t.Fatal("failed to abort")
				}
				for _, s := range p.members {
					if len(s.move.path) > 0 {
						t.Fatal("left mover behind")
					}
				}
			}
		})
	}
}

func TestBartzRaidRegroup(t *testing.T) {
	for _, mode := range []string{"retry", "timeout", "boss gone", "different clan", "foreign", "disabled", "different party"} {
		t.Run(mode, func(t *testing.T) {
			w, b := marchingClans(t)
			now := time.Now()
			c := beginClanMarch(t, w, now)
			dead := w.members[4]
			dead.health = 0
			step := func(at time.Time) {
				t.Helper()
				w.beginHunts()
				w.bartzRaidPlan(at)
				if err := w.bartzRaidTravel(at); err != nil {
					t.Fatal(err)
				}
			}
			step(now)
			step(now.Add(59 * time.Second))
			for _, p := range w.parties {
				if p.raid.regroup != c || p.raid.travel != nil || dead.health > 0 || p.raid.plan.boss != b.boss {
					t.Fatal("lost original roster or free revival")
				}
			}
			now = now.Add(time.Minute)
			step(now)
			if dead.health > 0 || w.parties[0].raid.travel != nil {
				t.Fatal("free revival")
			}
			switch mode {
			case "retry": // simulate the state after CT0 completed recovery
				dead.health = 100
				step(now)
				if v := w.parties[0].raid.travel; v == nil || v.coalition != c || v.boss != b.boss {
					t.Fatal("no retry")
				}
				now = finishClanMarch(t, w, c, now)
				dead.health = 0
				if err := w.parties[0].raid.mass.close(now); err != nil {
					t.Fatal(err)
				}
			case "timeout":
				now = c.watch.until
			case "boss gone":
				b.boss.health(now, b.boss.hp)
			case "different clan":
				dead.actor.clan = clanRecord{}
			case "foreign":
				b.guards[0].damage = map[*participant]int64{{id: 77}: 1}
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_COALITION_TRAVEL", "")
			case "different party":
				dead.actor.party.Store(nil)
			}
			step(now)
			for _, p := range w.parties {
				if p.raid.regroup != nil || p.raid.plan != nil || p.raid.mass != nil || p.raid.travel != nil {
					t.Fatal("retained stale seats")
				}
			}
		})
	}
}
