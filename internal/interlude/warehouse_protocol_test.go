package interlude

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func warehouseTestRow(owner int32) held {
	return held{storage.InterludeItem{ObjectID: 0x1234, CharacterID: owner, ItemID: 0x5678, Quantity: 3, EnchantLevel: 7, EquippedSlot: -1}, itemDef{kind: 4, category: 5, mask: 0x10000, stackable: true}}
}

func TestWarehouseWireCT0(t *testing.T) {
	for _, tc := range []struct {
		owner    int32
		withdraw bool
		kind, op byte
	}{
		{0, false, 1, 0x41}, {0, true, 1, 0x42}, {17, false, 2, 0x41}, {17, true, 2, 0x42},
	} {
		w := warehouseWindow{clanID: tc.owner, withdraw: tc.withdraw, offered: bag{warehouseTestRow(tc.owner)}}
		want := []byte{
			tc.op, tc.kind, 0, 100, 0, 0, 0, 1, 0,
			4, 0, 0x34, 0x12, 0, 0, 0x78, 0x56, 0, 0, 3, 0, 0, 0,
			5, 0, 0, 0, 0, 0, 1, 0, 7, 0, 0, 0, 0, 0,
			0x34, 0x12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		}
		if got := w.list(100); !bytes.Equal(got, want) {
			t.Fatalf("warehouse list %x want %x", got, want)
		}
		reply := packet{tc.op - 0x10}.ints(1, 0x1234, 2)
		if got := w.parse(reply); len(got) != 1 || got[0].object != 0x1234 || got[0].amount != 2 {
			t.Fatal(got)
		}
		reply[0] = 0x63 - reply[0]
		if w.parse(reply) != nil {
			t.Fatal("wrong direction")
		}
	}
}

func TestWarehouseMalformedCT0(t *testing.T) {
	row := warehouseTestRow(1)
	second := row
	second.ObjectID++
	w := warehouseWindow{offered: bag{row, second}}
	valid := packet{0x31}.ints(2, row.ObjectID, 1, second.ObjectID, 3)
	if len(w.parse(valid)) != 2 {
		t.Fatal("valid batch")
	}
	for _, b := range []packet{nil, {0x31}, packet{0x31}.ints(0), packet{0x31}.ints(-1), packet{0x31}.ints(1, 0, 1), packet{0x31}.ints(1, row.ObjectID, 0), packet{0x31}.ints(1, row.ObjectID, -1), packet{0x31}.ints(1, row.ObjectID, 4), packet{0x31}.ints(1, 99, 3), packet{0x31}.ints(2, row.ObjectID, 1, row.ObjectID, 1), valid[:len(valid)-1], valid.zero(1)} {
		if w.parse(b) != nil {
			t.Fatalf("accepted %x", b)
		}
	}
}

func warehouseProtocolSession(t *testing.T) (*play, *npc, *packetSink) {
	t.Helper()
	g := &Game{}
	g.classes = roster{0: {level: 1, hp: 100, mods: &statMods{}}}
	sink := &packetSink{}
	s := &play{ctx: t.Context(), game: g, stream: &stream{Conn: sink}, user: "keepertest", inside: true, selected: &character{ObjectID: 17, OwnerName: "keepertest"}}
	s.enter()
	t.Cleanup(s.leave)
	n := &npc{id: 810021, data: &npcData{ID: 30140, Type: "Warehouse", pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_DepositC" msg="1039">`}}}
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	return s, n, sink
}

func TestWarehouseProtocolClanGuards(t *testing.T) {
	s, n, sink := warehouseProtocolSession(t)
	if err := s.talk(n, 0); err != nil {
		t.Fatal(err)
	}
	sink.buf.Reset()
	if err := s.process(s.ctx, packet{0x21}.text("npc_810021_DepositC")); err != nil || s.warehouse != nil || s.pageSource != nil || s.page != "" {
		t.Fatal("no clan", err)
	}
	data := sink.buf.Bytes()
	if len(data) < 17 || data[2] != 0x64 {
		t.Fatal("missing feedback")
	}
	if msg, _ := readText(data[15:], 256); !strings.Contains(msg, "клан") {
		t.Fatal(msg)
	}
	s.actor.clan = clanRecord{id: 42}
	if _, err := s.warehouseAccess(n, true, false); !errors.Is(err, errWarehouseClan) {
		t.Fatal("zero level", err)
	}
	s.actor.clan.rank = 1
	if id, err := s.warehouseAccess(n, true, false); err != nil || id != 42 {
		t.Fatal("deposit", id, err)
	}
	if _, err := s.warehouseAccess(n, true, true); !errors.Is(err, errWarehouseLeader) {
		t.Fatal("member withdrawal", err)
	}
	s.actor.clan = clanRecord{id: 17, rank: 1, leader: true}
	if id, err := s.warehouseAccess(n, true, true); err != nil || id != 17 {
		t.Fatal("leader", id, err)
	}
	w := &warehouseWindow{keeper: n, actor: s.actor, character: 17, clanID: 17, withdraw: true}
	for _, rows := range []bag{nil, {warehouseTestRow(42)}} {
		if err := s.presentWarehouse(w, rows); err != nil || s.warehouse != nil {
			t.Fatal("empty or wrong clan", err)
		}
	}
}

func TestWarehouseWindowConsumedCT0(t *testing.T) {
	for _, reason := range []string{"malformed", "direction", "death", "range", "different_keeper", "target", "different_actor", "expiry", "enchant", "clan_change", "leadership", "new_page", "movement"} {
		t.Run(reason, func(t *testing.T) {
			s, n, _ := warehouseProtocolSession(t)
			s.actor.clan = clanRecord{id: 17, rank: 1, leader: true}
			w := &warehouseWindow{keeper: n, actor: s.actor, character: 17, clanID: 17, withdraw: reason == "leadership"}
			rows := bag{warehouseTestRow(17)}
			if err := s.presentWarehouse(w, rows); err != nil || s.warehouse != w {
				t.Fatal("window", err)
			}
			rows[0].Quantity = 0
			if w.offered[0].Quantity != 3 {
				t.Fatal("mutable offer")
			}
			b := packet{0x31}.ints(1, 0x1234, 1)
			switch reason {
			case "malformed":
				b = b[:4]
			case "direction":
				b[0] = 0x32
			case "death":
				s.health = 0
			case "range":
				n.point.x = 251
			case "different_keeper":
				s.visible[n.id] = &npc{id: n.id, data: n.data}
			case "target":
				s.target++
			case "different_actor":
				w.character++
			case "expiry":
				w.until = time.Now().Add(-time.Second)
			case "enchant":
				s.enchantObject = 12
			case "clan_change":
				s.actor.clan = clanRecord{id: 33, rank: 1}
			case "leadership":
				s.actor.clan.leader = false
				b[0] = 0x32
			case "new_page":
				s.pageSource = n
			case "movement":
				s.move.path = []point{{}, {x: 1}}
			}
			if err := s.process(s.ctx, b); err != nil || s.warehouse != nil {
				t.Fatal("window not consumed", err)
			}
			if err := s.process(s.ctx, packet{0x31}.ints(1, 0x1234, 1)); err != nil || s.warehouse != nil {
				t.Fatal("replay", err)
			}
		})
	}
}

func TestWarehousePersonalWindowCT0(t *testing.T) {
	s, n, sink := warehouseProtocolSession(t)
	n.data.ID = 30139
	n.point.x = 250
	for _, withdraw := range []bool{false, true} {
		w := &warehouseWindow{keeper: n, actor: s.actor, character: 17, withdraw: withdraw}
		if err := s.presentWarehouse(w, bag{warehouseTestRow(17)}); err != nil || s.warehouse != w {
			t.Fatal("personal warehouse", err)
		}
		if err := s.process(s.ctx, packet{0x0f}); err != nil || s.warehouse != w {
			t.Fatal("inventory view lost window", err)
		}
		if err := s.process(s.ctx, packet{0x21}.text("npc_810021_WithdrawC")); err != nil || s.warehouse != nil {
			t.Fatal("new bypass left stale window", err)
		}
	}
	for _, tc := range []struct {
		err  error
		word string
	}{{errWarehouseFee, "аден"}, {errWarehouseFull, "места"}, {errWarehouseLeader, "лидер"}} {
		sink.buf.Reset()
		if err := s.warehouseFailure(tc.err); err != nil {
			t.Fatal(err)
		}
		data := sink.buf.Bytes()
		if len(data) < 17 || data[2] != 0x64 {
			t.Fatal("no system message")
		}
		if msg, _ := readText(data[15:], 256); !strings.Contains(msg, tc.word) {
			t.Fatal(msg)
		}
	}
}
