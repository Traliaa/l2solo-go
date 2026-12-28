package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRaidPartyWorld(t *testing.T) {
	root, source := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_CT0_RAID_SQL")
	if root == "" || source == "" {
		t.Skip("requires private CT0 pack and original raidboss_spawnlist.sql")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	var row raidSpawn
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "(25038,") {
			if _, err := fmt.Sscanf(line, "(%d,%d,%d,%d,%d,%d,%d,%d,%d)", &row.id, &row.x, &row.y, &row.z, &row.heading, &row.delay, &row.jitter, &row.hp, &row.mp); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/25000-25099.xml"))
	if err != nil {
		t.Fatal(err)
	}
	defs := map[int32]*npcData{}
	for _, d := range rows {
		defs[d.ID] = d
	}
	a, b := peerPair(t)
	p := &a.game.gamePack
	p.npcs = cells{}
	zero := func(int32) int32 { return 0 }
	missing := defs[25040]
	delete(defs, 25040)
	if _, err := p.addRaid(row, defs, zero); err == nil || len(p.mobiles) != 0 {
		t.Fatal("partial raid")
	}
	defs[25040] = missing
	r, err := p.addRaid(row, defs, zero)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.loadMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	if len(r.guards) != 5 || len(p.mobiles) != 6 || r.guards[0].data.ID != 25039 || r.guards[4].data.ID != 25040 {
		t.Fatal("Privates", len(r.guards))
	}
	boss, g, h := r.boss, r.guards[0], r.guards[1]
	now := time.Unix(100000, 0)
	if err = a.land(g, now, 100); err != nil {
		t.Fatal(err)
	}
	if boss.hate[a.actor] != 1 || h.hate[a.actor] != 10 || h.damage[a.actor] != 0 {
		t.Fatal("guard assist")
	}
	if err = b.land(boss, now, 100); err != nil {
		t.Fatal(err)
	}
	if h.hate[b.actor] != 100 || g.hate[b.actor] != 100 || h.enemy() != b.actor {
		t.Fatal("master assist")
	}
	if err = a.land(g, now, 100); err != nil {
		t.Fatal(err)
	}
	if h.hate[a.actor] != 10 || boss.hate[a.actor] != 1 {
		t.Fatal("busy assist")
	}
	g.health(now, g.hp)
	if g.health(now.Add(299*time.Second), 0) != 0 {
		t.Fatal("early")
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if g.health(now.Add(300*time.Second), 0) != g.maxHP {
				t.Error("respawn")
			}
		})
	}
	wg.Wait()
	if g.enemy() != b.actor || len(g.damage) != 0 {
		t.Fatal("inherited hate")
	}
	g.health(now.Add(301*time.Second), g.hp)
	boss.health(now.Add(302*time.Second), boss.maxHP)
	for _, v := range r.guards {
		if v.health(now.Add(time.Hour), 0) != 0 || !v.revive.IsZero() {
			t.Fatal("master death")
		}
	}
	if boss.revive.Sub(now.Add(302*time.Second)) < 12*time.Hour || boss.revive.Sub(now.Add(302*time.Second)) > 60*time.Hour {
		t.Fatal("boss interval")
	}
	if !r.down.Load() {
		t.Fatal("guard visibility")
	}
	if boss.health(boss.revive, 0) != boss.maxHP || g.hp != g.maxHP || g.enemy() != nil || r.down.Load() {
		t.Fatal("new encounter")
	}
}

func TestRaidGuardFollow(t *testing.T) {
	a, _ := shieldPair(t, shieldSkill(1040), 210)
	now := time.Unix(1000, 0)
	zero := func(int32) int32 { return 0 }
	boss := &npc{point: point{x: regionX + 900, y: regionY + 400}, hp: 100, data: &npcData{Type: "RaidBoss"}}
	boss.running = true
	guard := &npc{point: point{x: regionX + 400, y: regionY + 400}, hp: 100, data: &npcData{Type: "Monster", Level: 20}}
	guard.data.Stats.Run.Speed = 100
	guard.data.Stats.Walk.Speed = 25
	party := &raidParty{boss: boss, guards: []*npc{guard}}
	boss.raid, guard.raid = party, party
	tick := func(at time.Time) {
		if err := a.respondWithRoll(guard, at, zero); err != nil {
			t.Fatal(err)
		}
	}
	tick(now)
	if guard.homePath != nil {
		t.Fatal("500")
	}
	boss.x++
	tick(now)
	if len(guard.homePath) == 0 {
		t.Fatal("501")
	}
	tick(now.Add(time.Second))
	tick(now.Add(time.Second))
	if dist := distance2(guard.location(), guard.point); dist < 98 || dist > 102 {
		t.Fatal("speed", dist)
	}
	boss.running = false
	before := guard.location()
	tick(now.Add(2 * time.Second))
	if dist := distance2(guard.location(), before); dist < 23 || dist > 27 {
		t.Fatal("walk", dist)
	}
	party.assist(boss, a.actor)
	if guard.homePath != nil || guard.enemy() != a.actor {
		t.Fatal("follow after assist")
	}
}
