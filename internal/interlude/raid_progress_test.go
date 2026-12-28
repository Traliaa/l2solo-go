package interlude

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestRaidChaos(t *testing.T) {
	a, b := peerPair(t)
	n := &npc{hp: 40, maxHP: 100}
	n.raid = &raidParty{boss: n, guards: []*npc{{}}}
	n.hate = map[*participant]int64{a.actor: 50, b.actor: 2}
	now := time.Unix(1000, 0)
	calls := 0
	roll := func(limit int32) int32 {
		calls++
		if limit == 100 {
			return 20
		}
		return limit - 1
	}
	for range 30 {
		for range 5 {
			if n.reconsiderRaid(n.enemy(), now, roll) != a.actor {
				t.Fatal("early")
			}
		}
		now = now.Add(time.Second)
	}
	if calls != 0 || n.chaos.ticks != 30 {
		t.Fatal("observer count", calls)
	}
	n.magic = &monsterMagic{target: a.actor}
	n.reconsiderRaid(n.enemy(), now, roll)
	n.magic = nil
	now = now.Add(time.Second)
	if calls != 0 || n.reconsiderRaid(n.enemy(), now, roll) != b.actor || n.reconsiderRaid(n.enemy(), now, roll) != b.actor || calls != 2 || n.chaos.ticks != 0 {
		t.Fatal("threshold", calls)
	}
	if n.reconsiderRaid(n.enemy(), now.Add(time.Second), roll) != a.actor || n.hate[a.actor] != 50 {
		t.Fatal("hate rewritten")
	}
	n.chaos.ticks = 30
	n.hp = 41
	if n.reconsiderRaid(n.enemy(), now.Add(2*time.Second), roll) != a.actor || n.chaos.ticks != 31 {
		t.Fatal("failed roll")
	}
	n.raid.guards = nil
	if n.reconsiderRaid(n.enemy(), now.Add(3*time.Second), roll) != b.actor {
		t.Fatal("solo boss")
	}
	b.actor.here.Store(nil)
	if n.reconsiderRaid(n.enemy(), now.Add(3*time.Second), roll) != a.actor {
		t.Fatal("stale target")
	}
}

func TestRaidTimerPostgres(t *testing.T) {
	ctx, open, db, c := quest404Database(t)
	now := time.UnixMilli(1800000000000)
	q := storage.New(db)
	makeParty := func() (*npc, *npc, *gamePack) {
		n := &npc{hp: 100, maxHP: 100, data: &npcData{ID: c.id, Type: "RaidBoss", Level: 20}}
		g := &npc{hp: 10, maxHP: 10, data: &npcData{Type: "Monster"}}
		n.raid = &raidParty{boss: n, guards: []*npc{g}, minMS: 60000, spanMS: 1}
		g.raid = n.raid
		return n, g, &gamePack{mobiles: []*npc{n, g}}
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DELETE FROM interlude_raid_timers WHERE boss_id=$1", c.id); err != nil {
			t.Error(err)
		}
	})
	n, _, pack := makeParty()
	if err := pack.restoreRaids(ctx, q, now); err != nil {
		t.Fatal(err)
	}
	a, b := peerPair(t)
	a.ctx = ctx
	a.game.db = db
	a.game.q = q
	a.actor.id = c.id
	a.actor.owner = c.owner
	death := &storage.CommitRaidDeathParams{BossID: c.id, KilledMs: now.UnixMilli(), RespawnMs: now.Add(time.Minute).UnixMilli()}
	if err := a.award([]share{{a: b.actor, xp: 2}}, false, death); err == nil {
		t.Fatal("missing recipient")
	}
	if _, err := q.RaidDeadline(ctx, c.id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("timer escaped rollback", err)
	}
	n.data.Reward.XP = 300
	if err := a.land(n, now, 100); err != nil {
		t.Fatal(err)
	}
	if n.hp != 0 || !n.revive.Equal(now.Add(time.Minute)) {
		t.Fatal(n.hp, n.revive)
	}
	second := storage.New(open())
	boss, guard, restarted := makeParty()
	if err := restarted.restoreRaids(ctx, second, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if boss.hp != 0 || guard.hp != 0 || !boss.revive.Equal(n.revive) {
		t.Fatal("premature respawn")
	}
	if err := a.award([]share{{a: a.actor, xp: 300}}, false, death); err == nil {
		t.Fatal("duplicate reward")
	}
	var xp int64
	if err := db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", c.id).Scan(&xp); err != nil || xp != 300 {
		t.Fatal(err, xp)
	}
	if boss.health(n.revive, 0) != 100 || guard.hp != 10 {
		t.Fatal("deadline")
	}
	if err := a.land(boss, n.revive, 100); err != nil {
		t.Fatal(err)
	}
	if ms, err := second.RaidDeadline(ctx, c.id); err != nil || ms != now.Add(2*time.Minute).UnixMilli() {
		t.Fatal(ms, err)
	}
}

func TestRaidArmorPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	ctx, _, db, c := quest404Database(t)
	a, _ := peerPair(t)
	a.ctx = ctx
	a.user = c.owner
	a.selected.ObjectID = c.id
	a.game.db = db
	a.game.q = storage.New(db)
	a.game.kits = map[int32]json.RawMessage{}
	a.game.defs = itemDefs{57: {slot: -1}}
	full, err := a.game.readItem(root, 2390)
	if err != nil || full.slot != 10 || full.mask != 32768 {
		t.Fatal(err, full)
	}
	a.game.defs[2390] = full
	legs, err := a.game.readItem(root, 28)
	if err != nil || legs.slot != 11 {
		t.Fatal(err, legs)
	}
	a.game.defs[28] = legs
	if _, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,2390,1,-1),($1,28,1,11)", c.id); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{2390, 28, 2390} {
		if err = a.loadBags(ctx); err != nil {
			t.Fatal(err)
		}
		for _, v := range a.bag() {
			if v.ItemID == id {
				if err = a.changeGear(ctx, packet{0x14}.ints(v.ObjectID, 0)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = a.loadBags(ctx); err != nil {
			t.Fatal(err)
		}
		for _, v := range a.bag() {
			if (v.EquippedSlot >= 0) != (v.ItemID == id) {
				t.Fatal(v.ItemID, v.EquippedSlot)
			}
		}
	}
	base := a.base()
	base.level = 11
	base.pDef = 30
	base.chest = 10
	base.legs = 5
	equipped, _, _ := a.bag().attributes(base)
	if equipped.pDef != 15+full.stats["pDef"] {
		t.Fatal(equipped.pDef)
	}
}
