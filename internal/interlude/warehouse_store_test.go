package interlude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func warehouseTestDefs() itemDefs {
	return itemDefs{
		57:   {stackable: true, price: 1},
		1835: {stackable: true, price: 7, weight: 2},
		1:    {price: 500, stats: map[string]int32{}, enchant: &enchantGear{}, weight: 10},
	}
}

func warehouseTestItem(s *play, object, id, amount int32) held {
	return held{storage.InterludeItem{ObjectID: object, ItemID: id, CharacterID: 1, Quantity: amount, EquippedSlot: -1}, s.game.defs[id]}
}

func TestWarehousePlan(t *testing.T) {
	s, _ := peerPair(t)
	s.game.defs = warehouseTestDefs()
	coins := warehouseTestItem(s, 10, 57, 120)
	shots := warehouseTestItem(s, 11, 1835, 6)
	sword := warehouseTestItem(s, 12, 1, 1)
	sword.EnchantLevel = 7
	b := bag{coins, shots, sword}
	moves := []warehouseMove{{10, 30}, {11, 4}, {12, 1}}
	from, to, err := s.warehousePlan(false, false, 1, moves, b, b, nil, 3, 0)
	if err != nil || len(to) != 3 || from[0].Quantity != 0 || from[1].Quantity != 2 || from[2].Quantity != 0 ||
		to[0].ObjectID != 10 || to[0].Quantity != 30 || to[1].ObjectID != 0 || to[1].Quantity != 4 ||
		to[2].InterludeItem != sword.InterludeItem || b[0].Quantity != 120 || b[1].Quantity != 6 {
		t.Fatal("fee, split or identity", err, from, to)
	}
	for _, tc := range []struct {
		m    []warehouseMove
		want error
	}{
		{[]warehouseMove{{10, 91}}, errWarehouseFee},
		{[]warehouseMove{{11, 1}, {11, 1}}, errRefused},
		{[]warehouseMove{{11, 7}}, errRefused},
		{[]warehouseMove{{11, 0}}, errRefused},
		{[]warehouseMove{{99, 1}}, errRefused},
	} {
		if _, _, err := s.warehousePlan(false, false, 1, tc.m, b, b, nil, 3, 0); !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
	for _, change := range []func(*held){
		func(h *held) { h.ItemID++ }, func(h *held) { h.ObjectID++ }, func(h *held) { h.Quantity++ },
		func(h *held) { h.EnchantLevel++ }, func(h *held) { h.def.price++ }, func(h *held) { h.CharacterID++ },
	} {
		offer := slices.Clone(b)
		change(&offer[2])
		if _, _, err := s.warehousePlan(false, false, 1, moves, offer, b, nil, 3, 0); !errors.Is(err, errRefused) {
			t.Fatal("accepted changed offer", err)
		}
	}
	if _, _, err := s.warehousePlan(true, false, 2, moves, b, b, nil, 3, 0); !errors.Is(err, errWarehouseClan) {
		t.Fatal("wrong clan", err)
	}
	dest := bag{warehouseTestItem(s, 13, 1835, 4)}
	_, merged, err := s.warehousePlan(false, true, 1, moves[1:], b, b, dest, 2, 26)
	if err != nil || len(merged) != 2 || merged[0].ObjectID != 13 || merged[0].Quantity != 8 || dest[0].Quantity != 4 {
		t.Fatal("merge", err, merged)
	}
	for _, slots := range []int{1, 2} {
		if _, _, err := s.warehousePlan(false, true, 1, moves[1:], b, b, dest, slots, int32(27-slots)); !errors.Is(err, errWarehouseFull) {
			t.Fatal("capacity or weight", slots, err)
		}
	}
	dest[0].Quantity = math.MaxInt32
	dest[0].def.weight = 0
	if _, _, err := s.warehousePlan(false, true, 1, moves[1:2], b, b, dest, 2, 100); !errors.Is(err, errWarehouseFull) {
		t.Fatal("overflow", err)
	}
}

func TestWarehouseRestrictions(t *testing.T) {
	s, _ := peerPair(t)
	s.game.defs = warehouseTestDefs()
	for _, d := range []itemDef{{category: 3}, {temporary: true}, {etcType: "PET_COLLAR"}, {herb: []herbEffect{{}}}} {
		s.game.defs[2] = d
		if s.warehouseAllowed(warehouseTestItem(s, 15, 2, 1), false) {
			t.Fatal("protected item")
		}
	}
	s.game.defs[2] = itemDef{noTrade: true}
	h := warehouseTestItem(s, 15, 2, 1)
	if !s.warehouseAllowed(h, false) || s.warehouseAllowed(h, true) || s.game.warehouseDepositable(4037) {
		t.Fatal("private and clan restrictions")
	}
	h.EquippedSlot = 7
	if s.warehouseAllowed(h, false) {
		t.Fatal("equipped")
	}
	h.EquippedSlot = -1
	s.petControl = h.ObjectID
	if s.warehouseAllowed(h, false) {
		t.Fatal("active control")
	}
	if warehouseCapacity(true, false, false) != 200 || warehouseCapacity(false, false, false) != 100 || warehouseCapacity(false, false, true) != 120 ||
		warehouseCapacity(true, true, true) != 100 || warehouseCapacity(false, true, false) != 80 {
		t.Fatal("CT0 limits")
	}
}

// Requires the disposable TEST_QUEST404_DB fixture including migration 069.
func TestWarehousePostgres(t *testing.T) {
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		must(err)
	}
	s := &play{ctx: ctx, user: c.owner, inside: true, game: &Game{db: db, q: storage.New(db)}}
	s.game.classes = roster{10: {class: 10, hp: 100, mp: 80, maxLoad: 1000}}
	s.game.kits = map[int32]json.RawMessage{10: json.RawMessage("[]")}
	s.game.defs = warehouseTestDefs()
	s.chars = []character{{ObjectID: c.id, OwnerName: c.owner, ClassID: 10}}
	s.selected = &s.chars[0]
	s.enter()
	defer s.leave()
	exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,$2,0)", c.id, fmt.Sprintf("W%x", c.id))
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM interlude_warehouse_items WHERE clan_id=$1",
			"DELETE FROM interlude_members WHERE clan=$1",
			"DELETE FROM interlude_clans WHERE leader=$1",
		} {
			if _, err := db.ExecContext(clean, query, c.id); err != nil {
				t.Error(err)
			}
		}
	})
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1)", c.id)
	var sword int32
	must(db.QueryRowContext(ctx, `INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level)
VALUES($1,1,1,7) RETURNING object_id`, c.id).Scan(&sword))
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,1835,8)", c.id)
	must(s.loadBags(ctx))
	if _, err := s.warehouseRows(true, false); !errors.Is(err, errWarehouseClan) {
		t.Fatal("rank zero", err)
	}
	exec("UPDATE interlude_clans SET rank=1 WHERE leader=$1", c.id)
	rows := func(clan, withdraw bool) bag {
		t.Helper()
		items, err := s.warehouseRows(clan, withdraw)
		must(err)
		return items
	}
	moveSword := []warehouseMove{{sword, 1}}
	offer := rows(false, false)
	// Reserve the same object ID in the other scope so the final INSERT
	// fails after both the fee and inventory DELETE. Neither may persist.
	exec("INSERT INTO interlude_warehouse_items(object_id,clan_id,item_id,quantity) VALUES($1,$2,1,1)", sword, c.id)
	if err := s.warehouseTransfer(false, false, moveSword, offer); err == nil {
		t.Fatal("expected destination conflict")
	}
	must(s.loadBags(ctx))
	if s.count(57) != 123 || s.findItem(1) == nil || s.findItem(1).ObjectID != sword {
		t.Fatal("partial rollback")
	}
	exec("DELETE FROM interlude_warehouse_items WHERE clan_id=$1 AND object_id=$2", c.id, sword)
	must(s.warehouseTransfer(false, false, moveSword, offer))
	stored := rows(false, true)
	if len(stored) != 1 || stored[0].ObjectID != sword || stored[0].EnchantLevel != 7 || s.count(57) != 93 || s.count(1) != 0 {
		t.Fatal("private deposit", stored)
	}
	must(s.warehouseTransfer(false, true, moveSword, stored))
	if s.findItem(1) == nil || s.findItem(1).ObjectID != sword || s.findItem(1).EnchantLevel != 7 || s.count(57) != 93 {
		t.Fatal("private withdrawal")
	}
	if err := s.warehouseTransfer(false, true, moveSword, stored); !errors.Is(err, errRefused) {
		t.Fatal("duplicate", err)
	}
	shot := s.findItem(1835).ObjectID
	moveShots := []warehouseMove{{shot, 3}}
	offer = rows(true, false)
	exec("DELETE FROM interlude_members WHERE member=$1", c.id)
	if err := s.warehouseTransfer(true, false, moveShots, offer); !errors.Is(err, errWarehouseClan) {
		t.Fatal("left clan", err)
	}
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1)", c.id)
	must(s.warehouseTransfer(true, false, moveShots, rows(true, false)))
	stored = rows(true, true)
	if len(stored) != 1 || stored[0].ObjectID == shot || stored[0].CharacterID != c.id || stored[0].Quantity != 3 || s.count(57) != 63 || s.count(1835) != 5 {
		t.Fatal("clan split", stored)
	}
	must(s.warehouseTransfer(true, true, []warehouseMove{{stored[0].ObjectID, 3}}, stored))
	if s.count(57) != 63 || s.count(1835) != 8 || s.findItem(1835).ObjectID != shot || len(rows(true, true)) != 0 {
		t.Fatal("clan merge")
	}
}
