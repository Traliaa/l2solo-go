package interlude

import (
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQuiverFor(t *testing.T) {
	b := make(bag, 4)
	for i := range b {
		b[i].Quantity = 1
		b[i].EquippedSlot = -1
	}
	b[0].def.bow = true
	b[1].EquippedSlot = 8 // shield
	b[2].def = itemDef{arrow: true, grade: "D"}
	b[3].def.arrow = true
	if b.quiverFor(&b[0]) != &b[3] {
		t.Fatal("wrong ammunition")
	}
	b[3].Quantity = 0
	if b.quiverFor(&b[0]) != nil {
		t.Fatal("empty stack")
	}
	b[0].def.grade = "D"
	if b.quiverFor(&b[0]) != &b[2] {
		t.Fatal("missing D arrows")
	}
	b[0].EquippedSlot = 7
	if b.quiverFor(&b[0]) != nil || b.quiverFor(&b[1]) != nil {
		t.Fatal("arrows retained on removal")
	}
}

func TestBowGearPostgres(t *testing.T) {
	dsn, root := os.Getenv("TEST_CT0_REWARD_DB"), os.Getenv("TEST_CT0_0127")
	if dsn == "" || root == "" {
		t.Skip("requires disposable PostgreSQL and operator pack")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	p.geo, err = parseRegion(flatMap(0))
	must(err)
	for _, id := range []int32{1, 14, 17, 18, 1341} {
		d, e := p.readItem(root, id)
		must(e)
		p.defs[id] = d
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query, c.id); must(e) }
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1,1),($1,14,1)")
	now := time.Unix(100, 0)
	var s *play
	login := func() {
		if s != nil {
			s.leave()
		}
		conn := open()
		q := storage.New(conn)
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s = &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true, bowGearTrial: true}
		s.selected.PosX, s.selected.PosY = regionX+8, regionY+8
		must(s.loadBags(ctx))
		s.enter()
	}
	login()
	defer func() { s.leave() }()
	use := func(id int32) {
		t.Helper()
		v := s.findItem(id)
		if v == nil {
			t.Fatalf("missing item %d", id)
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
	}
	check := func(right, left, qty int32) {
		t.Helper()
		var r, l, total int32
		for _, v := range s.bag() {
			switch v.EquippedSlot {
			case 7:
				r = v.ItemID
			case 8:
				l = v.ItemID
			}
			if v.ItemID == 17 {
				total += v.Quantity
			}
			if v.ItemID == 1341 && (v.Quantity != 5 || v.EquippedSlot != -1) {
				t.Fatal("wrong grade changed")
			}
		}
		if r != right || l != left || total != qty {
			t.Fatalf("hands %d/%d arrows %d, want %d/%d %d", r, l, total, right, left, qty)
		}
	}
	shoot := func(accepted bool) {
		t.Helper()
		n := &npc{id: 2, hp: 100, maxHP: 100, point: point{regionX + 24, regionY + 8, 0}, data: &npcData{Type: "Monster", Level: 11}}
		n.data.Stats.Defence.Physical = 76
		s.target = n.id
		s.visible = map[int32]*npc{n.id: n}
		mp := s.mp
		must(s.beginWithRoll(now, n, template{accuracy: 11, attack: 37, pSpeed: 500, reach: 100}, 40, nil, func(int32) int32 { return 0 }))
		if accepted {
			if len(s.pending) != 1 || s.mp >= mp || s.bowReady.IsZero() {
				t.Fatal("equipped bow failed after reconnect")
			}
			return
		}
		if len(s.pending) != 0 || s.mp != mp || !s.bowReady.IsZero() {
			t.Fatal("shot without matching arrows")
		}
	}
	use(1)
	check(1, 0, 0)
	use(14)
	check(14, 0, 0)
	shoot(false)
	use(1)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1341,5)")
	login()
	use(14)
	check(14, 0, 0)
	shoot(false)
	use(1)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,18,1,8),($1,17,3,-1)")
	login()
	check(1, 18, 3)
	exec("UPDATE interlude_items SET quantity=2 WHERE character_id=$1 AND item_id=17")
	use(14)
	check(1, 18, 3)
	login()
	check(1, 18, 2)
	use(14)
	check(14, 17, 2)
	login()
	check(14, 17, 2)
	shoot(true)
	check(14, 17, 1)
	use(1) // pending shot blocks equipment changes
	check(14, 17, 1)
	login()
	check(14, 17, 1)
	use(1)
	check(1, 0, 1)
	login()
	check(1, 0, 1)
	use(14)
	check(14, 17, 1)
	must(s.process(ctx, packet{0x11}.ints(7)))
	login()
	check(0, 0, 1)
}
