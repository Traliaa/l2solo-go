package interlude

import (
	"testing"
	"time"
)

func waitingRaidWorld(t *testing.T, groups int, now time.Time) (*worldTrio, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "1")
	w, b := raidTravelWorld(t, groups, 500)
	b.boss.hp = 0
	b.hideUntil(now.Add(15 * time.Second))
	return w, b
}

func TestBartzRaidPlanPulse(t *testing.T) {
	for _, groups := range []int{1, 2} {
		now := time.Now()
		w, b := waitingRaidWorld(t, groups, now)
		for _, elapsed := range []int{0, 7, 14} {
			if err := w.partyTick(now.Add(time.Duration(elapsed) * time.Second)); err != nil {
				t.Fatal(err)
			}
			for _, p := range w.parties {
				if p.raid.plan == nil || p.raid.plan.boss != b.boss || p.raid.boss != nil || p.raid.travel != nil || p.raid.mass != nil || !b.down.Load() {
					t.Fatal("not waiting", groups, elapsed)
				}
				for _, s := range p.members {
					if s.auto != nil || len(s.move.path) != 0 || s.actor.looters.Load() != nil {
						t.Fatal("premature action")
					}
				}
			}
		}
		now = now.Add(15 * time.Second)
		b.boss.health(now, 0)
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		for _, p := range w.parties {
			if p.raid.plan != nil || p.raid.boss != b.boss || p.raid.target != b.guards[0] || (p.raid.mass != nil) != (groups > 1) {
				t.Fatal("handoff", groups, p.raid.plan != nil, p.raid.boss != nil)
			}
		}
	}
}

func TestBartzRaidPlanAdmission(t *testing.T) {
	for _, mode := range []string{"off", "qa", "world", "guest", "claim", "level", "danger", "busy", "low", "early", "edge", "late", "unknown", "too close", "too far", "bad floor", "guide"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Now()
			w, b := waitingRaidWorld(t, 1, now)
			s := w.members[0]
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "guest":
				s.actor.mapBot = false
			case "claim":
				w.claims = huntClaims{b.boss: &huntingParty{}}
			case "level":
				b.boss.data.Level = 22
			case "danger":
				w.g.damageArea = &damageArea{territory: territory{Min: spawnZ - 10, Max: spawnZ + 10, Nodes: []xy{{spawnX - 10, spawnY - 10}, {spawnX + 10, spawnY - 10}, {spawnX + 10, spawnY + 10}, {spawnX - 10, spawnY + 10}}}}
			case "busy":
				w.peerTrade.pending = &peerTransfer{seller: s}
			case "low":
				s.health = 70
			case "early":
				b.boss.revive = now.Add(30*time.Second + 1)
			case "edge":
				b.boss.revive = now.Add(30 * time.Second)
			case "late":
				b.boss.revive = now
			case "unknown":
				b.boss.revive = time.Time{}
			case "too close":
				b.boss.x = spawnX + 299
			case "too far":
				b.boss.x = spawnX + 701
			case "bad floor":
				b.boss.z += 200
			case "guide":
				w, _ = waitingRaidWorld(t, 2, now)
				w.members[0].bags = nil
			}
			w.bartzRaidPlan(now)
			if (w.parties[0].raid.plan != nil) != (mode == "edge") {
				t.Fatal("plan admission")
			}
		})
	}
}

func TestBartzRaidPlanCancel(t *testing.T) {
	for _, mode := range []string{"attack", "timeout", "guest", "disabled", "deferred"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Now()
			w, b := waitingRaidWorld(t, 1, now)
			p := w.parties[0]
			w.bartzRaidPlan(now)
			if p.raid.plan == nil {
				t.Fatal("no watch")
			}
			switch mode {
			case "attack":
				s := w.members[0]
				n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 20}, point: position(s.selected), hp: 100, maxHP: 100}
				n.provoke(s.actor)
				s.visible[n.id] = n
			case "timeout":
				now = now.Add(17 * time.Second)
			case "guest":
				w.members[0].actor.party.Store(nil)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "")
			case "deferred":
				b.boss.revive = now.Add(time.Hour)
			}
			w.bartzRaidPlan(now)
			if p.raid.plan != nil || !p.raid.planCheck.Equal(now.Add(time.Minute)) || !b.down.Load() {
				t.Fatal("did not release watch")
			}
			t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "1")
			b.boss.revive = now.Add(10 * time.Second)
			w.bartzRaidPlan(now.Add(time.Second))
			if p.raid.plan != nil {
				t.Fatal("immediate retry")
			}
		})
	}
}
