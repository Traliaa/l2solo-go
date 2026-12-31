package interlude

import (
	"testing"
	"time"
)

func testBartzRaidModelStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_RAID_MODEL", "1")
	t.Setenv("L2SOLO_BARTZ_RAID_MODEL", "1")
	for _, name := range []string{"TEST_TRIO_MASS", "TEST_TRIO_RAID_TRAVEL", "TEST_TRIO_RAID_BUY", "TEST_TRIO_COALITION", "L2SOLO_BARTZ_MASS", "L2SOLO_BARTZ_CLAN"} {
		t.Setenv(name, "")
	}
	testBartzRaidStorage(t, g)
}

func checkRaidModelStorage(t *testing.T, w *worldTrio, p *huntingParty, now time.Time) {
	t.Helper()
	for i := 1; i <= 2; i++ {
		if err := w.partyTick(now.Add(time.Duration(i) * 100 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		m := p.raid.model
		if p.raid.boss != nil || m == nil || m.rows[raidAction(0, 50)].n != 1 {
			t.Fatal("expected one confirmed sample", i, m)
		}
		for key, row := range m.rows {
			if key != raidAction(0, 50) && row.n != 0 {
				t.Fatal("unexpected second action", key)
			}
		}
	}
	t.Log("one local raid result after the persisted boss reward")
}

func TestBartzRaidModelFormula(t *testing.T) {
	for _, tc := range []struct {
		delta    int32
		distance float64
		key      int
	}{
		{-10, 500, 0}, {-3, 501, 1}, {0, 950, 10}, {0, 951, 11}, {4, 951, 20},
	} {
		if got := raidAction(tc.delta, tc.distance); got != tc.key {
			t.Fatal("action", tc, got)
		}
	}
	if raidReward(true, 0, 0, 0, 1) != -1 || raidReward(false, 0, 0, 0, 2) != 1 || raidReward(false, 100, 1, 1, 0) != -.85 ||
		raidReward(false, 16, 0, 0, 1) != .5 {
		t.Fatal("reward bounds")
	}
	var e raidEstimate
	if e.cost(500) != 500 {
		t.Fatal("cold start")
	}
	e.update(1)
	if e.cost(500) != 500-620./float64(e.n+6) {
		t.Fatal("smoothing", e)
	}
	for range 40 {
		e.update(1)
	}
	if e.n != 32 || e.cost(500) != 70 {
		t.Fatal("cap", e)
	}
	e.update(-1)
	if e.n != 32 || e.mean != .9375 {
		t.Fatal("discount", e)
	}
}

func TestBartzRaidModelOutcomes(t *testing.T) {
	for _, mode := range []string{"win", "loss", "cancel", "no reward", "foreign", "no damage", "changed", "guest", "timeout", "guard only"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_RAID_MODEL", "1")
			p, tank, medic, dps, b := raidHunters(t, mode == "guard only")
			now := time.Now()
			if !p.startBartzRaid(now) || p.raid.model == nil {
				t.Fatal("missing model")
			}
			m := p.raid.model
			if mode == "guard only" {
				dps.selected.Xp++
				b.guards[0].health(now, b.guards[0].hp)
				if _, err := p.bartzRaidPulse(now); err != nil || p.raid.target != b.boss {
					t.Fatal("expected guard handoff", err)
				}
			}
			b.boss.damage = map[*participant]int64{tank.actor: 100}
			now = now.Add(4 * time.Second)
			switch mode {
			case "loss":
				medic.health = 0
			case "cancel":
				p.focus = nil
			case "timeout":
				now = p.raid.deadline
			default:
				b.boss.health(now, b.boss.hp)
				if mode != "no reward" && mode != "guard only" {
					dps.selected.Xp++
				}
				switch mode {
				case "foreign":
					b.boss.damage[&participant{id: 50}] = 1
				case "no damage":
					b.boss.damage = nil
				case "changed":
					medic.actor.party.Store(nil)
				case "guest":
					medic.actor.mapBot = false
				}
			}
			if _, err := p.bartzRaidPulse(now); err != nil || p.raid.boss != nil {
				t.Fatal("expected release", err)
			}
			if err := p.leaveBartzRaid(now); err != nil {
				t.Fatal(err)
			}
			e := m.rows[raidAction(0, 36)]
			switch mode {
			case "win":
				if e.n != 1 || e.mean <= 0 || p.raid.model != m {
					t.Fatal("win", e)
				}
			case "loss":
				if e.n != 1 || e.mean != -1 {
					t.Fatal("loss", e)
				}
			case "guest", "changed":
				if e.n != 0 || p.raid.model != nil {
					t.Fatal("stale roster", e)
				}
			default:
				if e.n != 0 {
					t.Fatal("unconfirmed result", e)
				}
			}
		})
	}
}

func TestBartzRaidModelSelection(t *testing.T) {
	for _, mode := range []string{"cold", "learned", "off", "assigned", "local", "geo", "far", "claimed", "roles", "foreign", "tie"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_RAID_MODEL", "1")
			p, tank, medic, dps, b := raidHunters(t, false)
			now := time.Now()
			if !p.startBartzRaid(now) {
				t.Fatal("first start")
			}
			b.boss.damage = map[*participant]int64{tank.actor: 10}
			medic.health = 0
			if err := p.leaveBartzRaid(now); err != nil {
				t.Fatal(err)
			}
			medic.health = 100
			now = now.Add(time.Minute)
			d := *b.boss.data
			d.ID++
			d.Level++
			alt, err := tank.game.addRaid(raidSpawn{id: d.ID, x: spawnX + 80, y: spawnY, z: spawnZ, hp: 10000, delay: 1800}, map[int32]*npcData{d.ID: &d}, func(int32) int32 { return 0 })
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range p.members {
				s.visible[alt.boss.id] = alt.boss
			}
			want := b.boss
			switch mode {
			case "cold":
				p.raid.model = nil
			case "learned":
				want = alt.boss
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID_MODEL", "")
			case "assigned":
				p.raid.assigned = true
			case "local":
				medic.localMapBot = true
			case "geo":
				tank.game.geo = &region{tiles: map[[2]int32]*region{}}
				want = nil
			case "far":
				alt.boss.x = spawnX + 701
				b.boss.x = spawnX + 650
				alt.boss.data.Level = 20
				p.raid.model.rows[raidAction(0, 701)] = raidEstimate{32, 1}
				b.boss.data.Level = 21
			case "claimed":
				p.claims = huntClaims{alt.boss: &huntingParty{}}
			case "roles":
				medic.selected.ClassID, dps.selected.ClassID = dps.selected.ClassID, medic.selected.ClassID
				dps.learned = medic.learned
			case "foreign":
				alt.boss.damage = map[*participant]int64{{id: 77}: 1}
			case "tie":
				alt.boss.x = b.boss.x
				alt.boss.data.Level = 20
			}
			start := p.startBartzRaid(now)
			if start != (want != nil) || p.raid.boss != want {
				t.Fatal("unexpected selection", mode, start, p.raid.boss == alt.boss)
			}
			if mode == "roles" && (p.raid.model == nil || p.raid.model.rows[raidAction(0, 36)].n != 0) {
				t.Fatal("history crossed role change")
			}
		})
	}
}
