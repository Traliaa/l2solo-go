package interlude

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestPriceOrder(t *testing.T) {
	v := privateStore{mode: 8, lines: []goodsLine{{1, 100, 2, 3, 0}, {2, 101, 1, 7, 0}}}
	for _, order := range [][]goodsLine{
		{{object: 1, qty: 2, price: 3}},
		{{object: 1, qty: 2, price: 3}, {object: 1, qty: 2, price: 3}},
		{{1, 100, 2, -1, 0}, {2, 101, 1, 7, 0}},
		{{1, 100, 2, 3, 0}, {2, 101, 1, 8, 0}},
	} {
		if _, _, p := v.priceOrder(order); p != 0 {
			t.Fatal(order)
		}
	}
	if goods, left, p := v.priceOrder(v.lines); len(goods) != 2 || len(left) != 0 || p != 13 {
		t.Fatal(goods, left, p)
	}
	v.mode = 3
	v.lines[0].price = math.MaxInt32
	if _, _, p := v.priceOrder(v.lines[:1]); p != 0 {
		t.Fatal("overflow")
	}
}

func TestMarketPostgres(t *testing.T) {
	ctx, _, db, one := quest404Database(t)
	_, _, _, two := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
	exec("INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level) VALUES($1,1864,20,0),($1,17,1,3),($2,1864,3,0)", one.id, two.id)
	mods := &statMods{}
	cls := template{class: 10, hp: 100, mp: 80, pSpeed: 300, mSpeed: 333, mods: mods, run: 120, walk: 60, maxLoad: 1000}
	g := &Game{db: db, q: storage.New(db), gamePack: gamePack{classes: roster{10: cls}, mods: mods, kits: map[int32]json.RawMessage{10: json.RawMessage("[]")}, defs: itemDefs{
		57: {slot: -1, stackable: true}, 1864: {slot: -1, stackable: true, weight: 1}, 17: {slot: 7, grade: "D", stats: map[string]int32{}, enchant: &enchantGear{}},
	}}}
	login := func(k characterKey, x int32) *play {
		chars, e := g.q.InterludeCharacters(ctx, k.owner)
		must(e)
		s := &play{ctx: ctx, game: g, stream: &stream{Conn: &packetSink{}}, user: k.owner, chars: chars, selected: &chars[0], inside: true}
		s.selected.PosX = x
		s.selected.PosY = 0
		s.selected.PosZ = 0
		must(s.loadBags(ctx))
		s.enter()
		s.publishPeer()
		t.Cleanup(s.leave)
		return s
	}
	a, b := login(one, 100), login(two, 200)
	sync := func(s *play) { s.publishPeer(); s.peers = s.nearbyPeers(); must(s.marketTick(time.Now())) }
	sync(a)
	sync(b)
	send := func(s *play, p packet) { t.Helper(); must(s.process(ctx, p)) }
	verify := func(ag, bg, am, bm int32) {
		t.Helper()
		for _, p := range []*play{a, b} {
			must(p.loadBags(ctx))
		}
		if a.count(57) != ag || b.count(57) != bg || a.count(1864) != am || b.count(1864) != bm {
			t.Fatalf("money %d %d materials %d %d", a.count(57), b.count(57), a.count(1864), b.count(1864))
		}
	}
	// The merchant/first confirmer stays on its own session loop.
	order := func(p packet) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- b.process(ctx, p) }()
		for {
			select {
			case err := <-done:
				must(err)
				return
			case <-time.After(time.Millisecond):
				must(a.marketTick(time.Now()))
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	invite := func() {
		t.Helper()
		send(a, packet{0x15}.ints(two.id))
		sync(b)
		send(b, packet{0x44}.ints(1))
		sync(a)
		sync(b)
		if a.actor.deal == nil || !a.actor.deal.started || b.actor.deal == nil || !b.actor.deal.started {
			t.Fatal("trade did not start")
		}
	}
	invite()
	send(a, packet{0x16}.ints(0, a.itemObject(1864), 4))
	send(b, packet{0x17}.ints(0))
	sync(a)
	sync(b)
	verify(123, 123, 20, 3)
	invite()
	send(a, packet{0x16}.ints(0, a.itemObject(1864), 4))
	send(a, packet{0x16}.ints(0, a.itemObject(17), 1))
	send(b, packet{0x16}.ints(0, b.itemObject(57), 20))
	sync(a)
	sync(b)
	send(a, packet{0x17}.ints(1))
	sync(b)
	order(packet{0x17}.ints(1))
	verify(143, 103, 16, 7)
	if b.findItem(17) == nil || b.findItem(17).EnchantLevel != 3 || a.findItem(17) != nil {
		t.Fatal("enchant lost")
	}
	send(b, packet{0x17}.ints(1))
	verify(143, 103, 16, 7)
	open := func(mode int32, list packet) {
		t.Helper()
		send(a, packet{0x45}.ints(mode, 0).bytes(0))
		send(a, list)
		if a.store == nil {
			t.Fatal("store not opened", mode, a.shopSite(), a.storeMenu)
		}
		sync(a)
		sync(b)
		b.target = one.id
		must(b.selectPeer(b.peers[one.id]))
		if b.viewedStore != a.store {
			t.Fatal("shop not visible")
		}
	}
	send(b, packet{0x12}.ints(b.itemObject(17), 1, 0, 0, 0))
	send(a, packet{0x59}.ints(a.itemObject(57), 1))
	if len(g.ground.items) != 0 || b.findItem(17) == nil || a.count(57) != 143 {
		t.Fatal("protected inventory action")
	}
	obj := a.itemObject(1864)
	open(10, packet{0x74}.ints(0, 1, obj, 5, 4))
	order(packet{0x79}.ints(one.id, 1, obj, 2, 1))
	verify(143, 103, 16, 7)
	must(b.selectPeer(b.peers[one.id]))
	buy := packet{0x79}.ints(one.id, 1, obj, 2, 4)
	order(buy)
	order(buy)
	verify(151, 95, 14, 9)
	if a.store == nil || a.store.lines[0].qty != 3 {
		t.Fatal("incorrect stock")
	}
	send(a, packet{0x76})
	open(28, packet{0x91}.ints(1, 1864, 0, 3, 2))
	order(packet{0x96}.ints(one.id, 1, b.itemObject(1864), 1864, 0, 3, 2))
	verify(145, 101, 17, 6)
	if a.store != nil || a.sitting {
		t.Fatal("filled shop remained open")
	}
	send(a, packet{0x59}.ints(obj, 2))
	send(a, packet{0x59}.ints(obj, -1))
	send(a, packet{0x12}.ints(obj, 3, 50000, -1, 5))
	verify(145, 101, 12, 6)
	if len(g.ground.items) != 1 {
		t.Fatal("missing ground item")
	}
	for id, v := range g.ground.items {
		if v.count != 3 || v.point != position(a.selected) || !v.saved || v.duration != 10*time.Minute {
			t.Fatal("invalid drop")
		}
		must(a.collectPile(id, time.Now()))
	}
	verify(145, 101, 15, 6)
	// Overweight on second credit: the first player's payment rolls back too.
	pay := []goodsLine{{object: b.itemObject(57), item: 57, qty: 1}}
	stock := []goodsLine{{object: obj, item: 1864, qty: 2}}
	if !goodsRejected(a.settleGoods(b.goodsSnapshot(), stock, pay, 1)) {
		t.Fatal("overweight sale")
	}
	verify(145, 101, 15, 6)
	exec("UPDATE interlude_items SET quantity=14 WHERE object_id=$1", obj)
	if !goodsRejected(a.settleGoods(b.goodsSnapshot(), stock, pay, 1000)) {
		t.Fatal("stale sale")
	}
	verify(145, 101, 14, 6)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,17,1 FROM generate_series(1,98)", one.id)
	verify(145, 101, 14, 6)
	gear := []goodsLine{{object: b.itemObject(17), item: 17, qty: 1, enchant: 3}}
	if len(a.bag()) != 100 || !goodsRejected(a.settleGoods(b.goodsSnapshot(), nil, gear, 1000)) {
		t.Fatal("full bag")
	}
	verify(145, 101, 14, 6)
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=17", one.id)
	verify(145, 101, 14, 6)
	_, _, _, third := quest404Database(t)
	c := login(third, 230)
	open(10, packet{0x74}.ints(0, 1, obj, 1, 1))
	sync(c)
	c.target = one.id
	must(c.selectPeer(c.peers[one.id]))
	if c.viewedStore != a.store {
		t.Fatal("missing second buyer")
	}
	done := make(chan error, 2)
	for _, p := range []*play{b, c} {
		go func() { done <- p.process(ctx, packet{0x79}.ints(one.id, 1, obj, 1, 1)) }()
	}
	for waiting := 2; waiting > 0; {
		select {
		case err := <-done:
			must(err)
			waiting--
		case <-time.After(time.Millisecond):
			must(a.marketTick(time.Now()))
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	for _, p := range []*play{a, b, c} {
		must(p.loadBags(ctx))
	}
	if a.store != nil || a.count(57) != 146 || a.count(1864) != 13 || b.count(57)+c.count(57) != 223 || b.count(1864)+c.count(1864) != 7 {
		t.Fatal("competing orders")
	}
	bGold, bItems := b.count(57), b.count(1864)
	invite()
	send(a, packet{0x16}.ints(0, obj, 2))
	b.leave()
	sync(a)
	if a.actor.deal != nil {
		t.Fatal("pending deal after disconnect")
	}
	verify(146, bGold, 13, bItems)
}
