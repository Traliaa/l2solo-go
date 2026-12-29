package interlude

import (
	"bytes"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestWorkshopWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_CRAFT")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, e := loadGamePack(root, "")
	must(e)
	if len(p.noStore) != 28 {
		t.Fatal(len(p.noStore))
	}
	ctx, _, db, m := quest404Database(t)
	_, _, _, b := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
	exec("UPDATE interlude_characters SET class_id=57,xp=$2 WHERE object_id=$1", m.id, p.experience.ToLevel[70])
	exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,172,9)", m.id)
	exec("INSERT INTO interlude_recipes VALUES($1,774)", m.id)
	login := func(c characterKey) *play {
		s := &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		t.Cleanup(s.leave)
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
		return s
	}
	maker, buyer := login(m), login(b)
	buyer.selected.PosX = maker.selected.PosX + 100
	buyer.selected.PosY = maker.selected.PosY
	buyer.selected.PosZ = maker.selected.PosZ
	buyer.publishPeer()
	send := func(s *play, v packet) { t.Helper(); must(s.process(ctx, v)) }
	menu := packet{0x45}.ints(37, 0).bytes(0)
	send(buyer, menu)
	if buyer.managing {
		t.Fatal("non-crafter")
	}
	open := func(price int32) {
		send(maker, menu)
		send(maker, packet{0xb1}.text("Крафт"))
		send(maker, packet{0xb2}.ints(1, 775, price))
		send(maker, packet{0xb2}.ints(1, 774, -1))
		if maker.stall != nil {
			t.Fatal("invalid listing")
		}
		send(maker, packet{0xb2}.ints(1, 774, price))
		if maker.stall == nil || !maker.sitting {
			t.Fatal("open", maker.shopSite(), maker.craftRank())
		}
		must(buyer.syncPeers())
	}
	origin := *maker.selected
	maker.selected.PosX, maker.selected.PosY, maker.selected.PosZ = 81500, 145000, -3500
	if maker.shopSite() {
		t.Fatal("no-store zone")
	}
	*maker.selected = origin
	open(40)
	click := packet{4}.ints(m.id, 0, 0, 0).bytes(0)
	send(buyer, click)
	send(buyer, click)
	send(buyer, packet{0xb5}.ints(m.id, 774))
	if buyer.quote != maker.stall || !bytes.Contains(buyer.Conn.(*packetSink).buf.Bytes(), packet{0xdb}.ints(m.id).text("Крафт")) {
		t.Fatal("shop visibility")
	}
	r := p.recipes[774]
	fill := func() {
		for _, a := range r.Materials {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,$2,$3)", b.id, a.ID, a.Count)
		}
		must(buyer.loadBags(ctx))
	}
	request := packet{0xb6}.ints(m.id, 774, 1)
	attempt := func(roll int) {
		buyer.pathDraw = func(int) int { return roll }
		done := make(chan error, 1)
		go func() { done <- buyer.process(ctx, request) }()
		for {
			select {
			case err := <-done:
				must(err)
				return
			case <-time.After(time.Millisecond):
				must(maker.tick(time.Now()))
			}
		}
	}
	maker.mp = 450
	initial := buyer.mp
	check := func(fee, mp, items int32) {
		t.Helper()
		must(buyer.loadBags(ctx))
		must(maker.loadBags(ctx))
		if buyer.mp != initial || maker.mp != mp || buyer.count(57) != 123-fee || maker.count(57) != 123+fee || buyer.count(7575) != items || maker.count(7575) != 0 {
			t.Fatalf("buyer MP %d seller MP %d money %d/%d items %d", buyer.mp, maker.mp, buyer.count(57), maker.count(57), buyer.count(7575))
		}
	}
	attempt(0)
	check(0, 450, 0)
	fill()
	buyer.selected.PosX += 51
	send(buyer, request)
	buyer.selected.PosX -= 51
	send(maker, packet{0xb3})
	open(41)
	send(buyer, request)
	check(0, 450, 0)
	send(buyer, click)
	maker.mp = 224
	attempt(0)
	check(0, 224, 0)
	maker.mp = 450
	exec("DELETE FROM interlude_recipes WHERE character_id=$1", m.id)
	attempt(0)
	check(0, 450, 0)
	exec("INSERT INTO interlude_recipes VALUES($1,774)", m.id)
	attempt(60)
	check(41, 225, 0)
	for _, a := range r.Materials {
		if buyer.count(a.ID) != 0 {
			t.Fatal("failed roll left materials")
		}
	}
	attempt(59)
	check(41, 225, 0)
	fill()
	attempt(59)
	check(82, 0, 1)
	for _, a := range r.Materials {
		if buyer.count(a.ID) != 0 {
			t.Fatal("success left materials")
		}
	}
	send(maker, packet{0xb3})
	open(42)
	send(buyer, click)
	fill()
	maker.mp = 225
	attempt(59)
	check(82, 225, 1)
	send(maker, packet{0xb3})
	if maker.stall != nil || maker.sitting {
		t.Fatal("close")
	}
	maker.leave()
	buyer.leave()
	maker, buyer = login(m), login(b)
	if maker.stall != nil || buyer.count(7575) != 1 || maker.count(57) != 205 || buyer.count(57) != 41 {
		t.Fatal("relogin")
	}
}
