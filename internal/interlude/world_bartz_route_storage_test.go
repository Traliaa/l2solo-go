package interlude

import (
	"os"
	"testing"
	"time"
)

// Reuse the disposable TestWorldOneTrio encounter through guard, boss,
// durable XP and respawn deadline, adding a paid level-41 approach.
func testBartzRouteStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_ROUTE", "1")
	for _, name := range []string{"TEST_TRIO_MASS", "TEST_TRIO_COALITION", "TEST_TRIO_RAID_BUY", "TEST_TRIO_RAID_KIT", "TEST_TRIO_RAID_TRAVEL", "L2SOLO_BARTZ_CLAN", "L2SOLO_BARTZ_RAID_BUY"} {
		t.Setenv(name, "")
	}
	t.Setenv("L2SOLO_BARTZ_RAID_ROUTE", "1")
	t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "1")
	testBartzRaidStorage(t, g)
}

func addRaidGateFixture(g *Game, home point) *npc {
	gate := &npc{id: 810055, point: point{home.x - 70, home.y, home.z}, data: &npcData{ID: 30001, Type: "Teleporter", pages: map[int]string{0: `<html><a action="bypass -h npc_%objectId%_showTeleports NORMAL">Go</a></html>`}}}
	g.gateHTML = "<html>%locations%</html>"
	g.gates = map[int32][]destination{30001: {{Name: "Outpost", X: home.x - 5200, Y: home.y, Z: home.z, Fee: 1000, Item: 57}}}
	k := cellID(gate.point)
	g.npcs[k] = append(g.npcs[k], gate)
	return gate
}

func testRaidGatePayment(t *testing.T, w *worldTrio, b *raidParty, now time.Time) time.Time {
	t.Helper()
	p := w.parties[0]
	step := func(at time.Time) {
		t.Helper()
		w.beginHunts()
		if err := w.bartzRaidTravel(at); err != nil {
			t.Fatal(err)
		}
	}
	check := func(s *play, want int32) {
		t.Helper()
		var cash int32
		var at point
		if err := w.g.db.QueryRowContext(t.Context(), `SELECT i.quantity,c.pos_x,c.pos_y,c.pos_z FROM interlude_characters c JOIN interlude_items i ON i.character_id=c.object_id WHERE c.object_id=$1 AND i.item_id=57`, s.actor.id).Scan(&cash, &at.x, &at.y, &at.z); err != nil {
			t.Fatal(err)
		}
		if cash != want || s.count(57) != want || at != position(s.selected) {
			t.Fatal("unexpected committed fare or position", s.user, cash, want, at, position(s.selected))
		}
	}
	// Refuse before visiting the NPC, then let its price return to normal.
	w.g.gates[30001][0].Fee = 20000
	step(now)
	for _, s := range w.members {
		check(s, 100000)
	}
	if p.raid.travel != nil || p.raid.routeBoss != nil {
		t.Fatal("unaffordable journey started")
	}
	if len(w.travelLog.pending) != 0 {
		t.Fatal("logged an unaffordable candidate")
	}
	w.g.gates[30001][0].Fee = 1000
	now = now.Add(5 * time.Second)
	d := w.g.gates[30001][0]
	if os.Getenv("TEST_TRIO_FOOTPATH") == "1" {
		d = verifyFootpathChoice(t, w, b, now)
	}
	before := d.cost(41, time.Now())
	step(now)
	after := d.cost(41, time.Now())
	if p.raid.travel == nil || p.raid.travel.boss != b.boss || p.raid.routeBoss != b.boss {
		t.Fatal("missing walking handoff")
	}
	// A repeated decision at exactly the same simulation time cannot bill
	// the same trip again. No advance() has run yet, so positions still match.
	step(now)
	for _, s := range w.members {
		paid := 100000 - s.count(57)
		if paid <= 0 || paid != before && paid != after || distance3(position(s.selected), point{d.X, d.Y, d.Z}) > 180 || len(s.move.path) == 0 {
			t.Fatal("unexpected landing", s.user, paid, position(s.selected))
		}
		check(s, 100000-paid)
	}
	t.Log("paid CT0 menu once per character, durable landing, proceeding on foot")
	if os.Getenv("TEST_TRIO_TRAVEL_LOG") == "1" {
		verifyBartzTravelLog(t, w, b, now)
	}
	return now
}
