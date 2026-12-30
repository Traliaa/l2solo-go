package interlude

import (
	"testing"
	"time"
)

func TestBartzRaidLootDeparture(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RAID_LOOT", "1")
	w, b := raidTravelWorld(t, 1, 100)
	if err := w.partyTick(time.Now()); err != nil || b.loot.Load() == nil {
		t.Fatal("missing policy", err)
	}
	w.releaseDepartingRaidLoot([]*play{{}})
	if b.loot.Load() == nil {
		t.Fatal("unrelated departure")
	}
	w.releaseDepartingRaidLoot(w.parties[0].members)
	if b.loot.Load() != nil {
		t.Fatal("departed group still attached to spawn")
	}
}

func TestBartzRaidLootAfterClose(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RAID_LOOT", "1")
	for _, groups := range []int{1, 2} {
		w, b := raidTravelWorld(t, groups, 100)
		p := w.parties[0]
		now := time.Now()
		if err := w.partyTick(now); err != nil || p.raid.loot == nil {
			t.Fatal("open", groups, err)
		}
		s := p.raid.tank
		r := s.actor.roster()
		r.cursor.index = 2
		var drops []*pile
		for _, n := range []*npc{b.guards[0], b.boss, b.boss} {
			n.damage = map[*participant]int64{s.actor: 1}
			owner := s.actor.id
			if n == b.boss {
				owner = 0
			}
			drops = append(drops, planPile(n, owner, now, 1060, 1, &w.g.gamePack))
		}
		if err := p.leaveBartzRaid(now); err != nil || b.loot.Load() != nil {
			t.Fatal("close", err)
		}
		group := []*lootRecipient{{a: r.members[0]}, {a: r.members[1]}, {a: r.members[2]}}
		for i, d := range drops {
			mode, turn := s.raidAllocation(r, d, false)
			if mode != 3 || turn == &r.cursor.index {
				t.Fatal("wrong turn", i)
			}
			got := partyAllocation(group, group[0], mode, turn, 1060, 1, itemDef{stackable: true}, false, nil)
			if got[group[(i+1)%3]] != 1 {
				t.Fatal("allocation", i)
			}
		}
		if r.cursor.index != 2 || r.mode != 0 {
			t.Fatal("disturbed ordinary party")
		}
		if fresh := planPile(b.boss, 0, now, 1060, 1, &w.g.gamePack); fresh.raidLoot != nil {
			t.Fatal("stale policy")
		}
	}
}

func TestBartzRaidLootIsolation(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RAID_LOOT", "1")
	p, s, _, _, b := raidHunters(t, true)
	now := time.Now()
	if !p.startBartzRaid(now) {
		t.Fatal("start")
	}
	n := b.boss
	n.damage = map[*participant]int64{s.actor: 10}
	r := s.actor.roster()
	d := planPile(n, 0, now, 1060, 1, &s.game.gamePack)
	if d.raidLoot == nil || n.bartzLootSnapshot(999) != nil {
		t.Fatal("ownership")
	}
	n.damage[&participant{id: 99}] = 1
	if n.bartzLootSnapshot(0) != nil {
		t.Fatal("mixed damage")
	}
	check := func(v *pile, spoil bool) {
		t.Helper()
		if mode, turn := s.raidAllocation(r, v, spoil); mode != r.mode || turn != &r.cursor.index {
			t.Fatal("unexpected override")
		}
	}
	check(nil, false)
	check(&pile{item: 1060}, false)
	check(d, true)
	d.item = 57
	check(d, false)
	d.item = 1060
	r.members[0].party.Store(&partyRoster{})
	check(d, false)
	r.members[0].party.Store(r)
	t.Setenv("L2SOLO_BARTZ_RAID_LOOT", "")
	check(d, false)
}
