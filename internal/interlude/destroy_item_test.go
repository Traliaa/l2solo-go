package interlude

import (
	"bytes"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkDestroyItem(t *testing.T, p gamePack) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	pos := p.classes[0].points[0]
	exec("UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, pos.x, pos.y, pos.z)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1,1),($1,1864,9)", c.id)
	login := func() *play {
		t.Helper()
		conn := open()
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		t.Cleanup(s.leave)
		return s
	}
	s := login()
	send := func(b packet) []packet {
		t.Helper()
		sink := s.Conn.(*packetSink)
		sink.buf.Reset()
		wire := append(packet{}.short(uint16(2+len(b))), b...)
		body, err := s.readFrom(bytes.NewReader(wire))
		must(err)
		must(s.process(ctx, body))
		var out []packet
		for buf := sink.buf.Bytes(); len(buf) > 0; {
			size := int(le.Uint16(buf))
			out = append(out, buf[2:size])
			buf = buf[size:]
		}
		return out
	}
	check := func(item, qty int32) {
		t.Helper()
		var n int32
		must(db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, item).Scan(&n))
		var heldCount int32
		for _, h := range s.bag() {
			if h.ItemID == item {
				heldCount += h.Quantity
			}
		}
		if n != qty || heldCount != qty {
			t.Fatalf("item %d: database %d bag %d want %d", item, n, heldCount, qty)
		}
	}
	destroy := func(id, count int32) packet { return packet{0x59}.ints(id, count) }
	stem, sword := s.itemObject(1864), s.itemObject(1)
	if stem == 0 || sword == 0 || !s.shopIdle() {
		t.Fatal("unexpected initial inventory state")
	}
	update := func(item held, qty int32, out []packet) {
		t.Helper()
		item.Quantity -= qty
		kind := uint16(2)
		if item.Quantity == 0 {
			kind = 3
		}
		want := packet{0x27}.short(1).short(kind).short(item.def.kind).ints(item.ObjectID, item.ItemID, item.Quantity).short(item.def.category).short(0).short(0).ints(item.def.mask).short(0).short(0).ints(0, -1)
		_, load, _ := s.attributes()
		msg := packet{0x64}.ints(302, 1, 3, item.ItemID)
		if qty > 1 {
			msg = packet{0x64}.ints(301, 2, 3, item.ItemID, 1, qty)
		}
		if len(out) < 6 || !bytes.Equal(out[0], want) || !bytes.Equal(out[1], packet{14}.ints(c.id, 1, 14, load)) || !bytes.Equal(out[2], msg) || !bytes.Equal(out[3], s.bag().list(0)) || out[5][0] != 0x45 {
			t.Fatal("bad inventory response", len(out))
		}
	}
	stack := *s.findItem(1864)
	update(stack, 2, send(destroy(stem, 2)))
	check(1864, 7)
	// A stale local bag must be refreshed, never used to repeat the debit.
	exec("UPDATE interlude_items SET quantity=8 WHERE object_id=$1", stem)
	send(destroy(stem, 1))
	check(1864, 8)
	_, _, _, foreign := quest404Database(t)
	var other int32
	must(db.QueryRowContext(ctx, "SELECT object_id FROM interlude_items WHERE character_id=$1", foreign.id).Scan(&other))
	exec("UPDATE interlude_items SET item_id=1864 WHERE object_id=$1", other)
	for _, req := range []packet{
		{0x59}, destroy(stem, 1)[:8], destroy(stem, 1).bytes(0), destroy(stem, 1).ints(0), destroy(stem, 1).ints(1), destroy(stem, 1).ints(1, 2, 3),
		destroy(stem, 0), destroy(stem, -1), destroy(stem, 9), destroy(sword, 2), destroy(s.itemObject(57), 1), destroy(other, 1),
		packet{0x12}.ints(stem, 1),
	} {
		send(req)
	}
	check(1, 1)
	check(57, 123)
	check(1864, 8)
	var n int
	must(db.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE object_id=$1", other).Scan(&n))
	if n != 123 {
		t.Fatal("foreign debit")
	}
	exec("UPDATE interlude_items SET equipped_slot=7 WHERE object_id=$1", sword)
	must(s.loadBags(ctx))
	send(destroy(sword, 1))
	check(1, 1)
	exec("UPDATE interlude_items SET equipped_slot=-1 WHERE object_id=$1", sword)
	must(s.loadBags(ctx))
	s.actor.deal = &tradeEnd{accepted: true, peer: &participant{}}
	send(destroy(stem, 1))
	s.actor.deal = nil
	s.store = &privateStore{mode: 1}
	send(destroy(stem, 1))
	s.store = nil
	s.stall = &workshop{}
	send(destroy(stem, 1))
	s.stall = nil
	s.pending = []impact{{}}
	send(destroy(stem, 1))
	s.pending = nil
	s.petControl = stem
	send(destroy(stem, 1))
	s.petControl = 0
	exec("INSERT INTO interlude_profession_pets(control_id,owner_name,character_id,item_id,xp,before_xp,hp,mp,fed,active,until_ms,x,y,z) VALUES ($1,$2,$3,1864,0,0,10,5,0,false,0,0,0,0)", stem, c.owner, c.id)
	send(destroy(stem, 8))
	check(1864, 8)
	exec("DELETE FROM interlude_profession_pets WHERE control_id=$1", stem)
	for _, pair := range [][2]byte{{0x73, 0x76}, {0x90, 0x93}} {
		send(packet{pair[0]})
		if s.storeMenu == 0 {
			t.Fatal("shop menu not open")
		}
		send(packet{pair[1]})
		if s.storeMenu != 0 {
			t.Fatal("shop menu not closed")
		}
	}
	send(packet{0x33}.ints(1, 18, stem, 0))
	bound := func(want int) {
		t.Helper()
		var n int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_shortcuts WHERE character_id=$1 AND kind=1 AND target_id=$2", c.id, stem).Scan(&n))
		if n != want {
			t.Fatal("shortcut count", n)
		}
	}
	bound(1)
	// A failed binding cleanup must roll the entire destruction back.
	exec("CREATE FUNCTION reject_destroy_binding() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test'; END $$")
	exec("CREATE TRIGGER reject_destroy_binding BEFORE DELETE ON interlude_shortcuts FOR EACH ROW EXECUTE FUNCTION reject_destroy_binding()")
	if err := s.process(ctx, destroy(stem, 8)); err == nil {
		t.Fatal("expected binding failure")
	}
	exec("DROP TRIGGER reject_destroy_binding ON interlude_shortcuts")
	exec("DROP FUNCTION reject_destroy_binding()")
	check(1864, 8)
	bound(1)
	s.sitting = true
	single := *s.findItem(1)
	update(single, 1, send(destroy(sword, 1)))
	s.sitting = false
	check(1, 0)
	send(destroy(sword, 1))
	s.move.path = []point{pos}
	s.ready = time.Now().Add(time.Second)
	send(destroy(stem, 1))
	s.move = motion{}
	s.ready = time.Time{}
	check(1864, 7)
	bound(1)
	if len(s.game.ground.items) != 0 {
		t.Fatal("trash became loot")
	}
	send(packet{0x12}.ints(stem, 2, 0, 0, 0))
	check(1864, 5)
	if len(s.game.ground.items) != 1 {
		t.Fatal("missing manual drop")
	}
	stack = *s.findItem(1864)
	update(stack, 5, send(destroy(stem, 5)))
	check(1864, 0)
	bound(0)
	if len(s.game.ground.items) != 1 {
		t.Fatal("unexpected loot")
	}
	must(s.process(ctx, packet{0x46}))
	s = login()
	check(1, 0)
	check(1864, 0)
	check(57, 123)
}

func TestDestroyProtection(t *testing.T) {
	for _, h := range []held{
		{def: itemDef{category: 3}},
		{def: itemDef{noDestroy: true}},
		{def: itemDef{etcType: "PET_COLLAR"}},
		{InterludeItem: storage.InterludeItem{ItemID: collarID}},
		{InterludeItem: storage.InterludeItem{ItemID: manacles}},
		{InterludeItem: storage.InterludeItem{ItemID: 3500}},
		{InterludeItem: storage.InterludeItem{ItemID: 4422}},
	} {
		h.ObjectID, h.Quantity, h.EquippedSlot = 9, 1, -1
		if h.ItemID == 0 {
			h.ItemID = 1
		}
		s := &play{game: &Game{}, selected: &character{ObjectID: 10}, bags: map[int32]bag{10: {h}}}
		if s.marketItem(9, 1, 0x59) != nil {
			t.Fatal("unprotected item", h.ItemID)
		}
	}
}
