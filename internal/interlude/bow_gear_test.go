package interlude

import (
	"fmt"
	"os"
	"path/filepath"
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
	for _, id := range []int32{1, 8, 14, 17, 18, 19, 1341} {
		if _, ok := p.defs[id]; !ok {
			t.Fatalf("ordinary game pack missing item %d", id)
		}
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query, c.id); must(e) }
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1,1)")
	exec("UPDATE interlude_items SET quantity=50000 WHERE character_id=$1 AND item_id=57")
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
		s = &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
		s.selected.PosX, s.selected.PosY = regionX+8, regionY+8
		must(s.loadBags(ctx))
		s.enter()
	}
	login()
	defer func() { s.leave() }()
	buy := func(merchant, list, item, count int32) {
		t.Helper()
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID != merchant {
					continue
				}
				s.target = n.id
				s.visible = map[int32]*npc{n.id: n}
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
				money := s.count(57)
				must(s.talk(n, 0))
				must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_Buy %d", n.id, list))))
				must(s.process(ctx, packet{0x1f}.ints(list, 1, item, count)))
				if money <= s.count(57) {
					t.Fatal("purchase refused", merchant, item)
				}
				login()
				return
			}
		}
		t.Fatal("missing merchant", merchant)
	}
	buy(30001, 3000100, 14, 1)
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
			if v.ItemID == 1341 && (v.Quantity != 5 || (left != 1341 && v.EquippedSlot != -1)) {
				t.Fatal("wrong grade changed")
			}
		}
		if r != right || l != left || total != qty {
			t.Fatalf("hands %d/%d arrows %d, want %d/%d %d", r, l, total, right, left, qty)
		}
	}
	shoot := func(wantDamage int32, atBoundary bool, defence bowResistance, effects ...npcBowEffect) {
		t.Helper()
		n := &npc{id: 2, hp: 100, maxHP: 100, point: point{regionX + 24, regionY + 8, 0}, data: &npcData{Type: "Monster", Level: 11}}
		n.data.Stats.Defence.Physical = 76
		n.data.bowDefence = defence
		for _, effect := range effects {
			if !n.startBowEffect(now, effect) {
				t.Fatal("failed to start bow effect")
			}
		}
		n.data.Radius.Value = 11.8
		stats, _, weapon := s.attributes()
		// Human Mystic level 1, STR 22. Bow 23 * 0.63 * 0.90 = 13.041.
		if p.defs[14].stats["pAtk"] != 23 || stats.reach != 500 || stats.spread != 5 || stats.pAtk != 13 || weapon != 40 {
			t.Fatal("unexpected Bow stats", stats.reach, stats.spread, stats.pAtk, weapon)
		}
		n.x = s.selected.PosX + 500 + int32(stats.radius[0]) + 11
		if !atBoundary {
			n.x--
		}
		s.target = n.id
		s.visible = map[int32]*npc{n.id: n}
		s.selected.Heading = 32767
		mp := s.mp
		must(s.beginWithRoll(now, n, stats, weapon, nil, func(int32) int32 { return 0 }))
		if (atBoundary && s.selected.Heading != 32767) || (!atBoundary && s.selected.Heading != 0) {
			t.Fatalf("boundary %v heading %d", atBoundary, s.selected.Heading)
		}
		if wantDamage > 0 {
			if len(s.pending) != 1 || s.mp >= mp || s.bowReady.IsZero() {
				t.Fatal("equipped bow failed after reconnect")
			}
			// Critical from behind, two minimum rolls, P.Def 76.
			if s.pending[0].damage != wantDamage {
				t.Fatal("unexpected Bow damage", s.pending[0].damage, stats.attack, stats.crit)
			}
			return
		}
		if len(s.pending) != 0 || s.mp != mp || !s.bowReady.IsZero() {
			t.Fatal("unexpected shot or resource consumption")
		}
	}
	use(1)
	check(1, 0, 0)
	use(14)
	check(14, 0, 0)
	shoot(0, false, 0)
	use(1)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1341,5)")
	login()
	use(14)
	check(14, 0, 0)
	shoot(0, false, 0)
	use(1)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,18,1),($1,19,1),($1,8,1)")
	buy(30004, 3000400, 17, 3)
	login()
	before, _, _ := s.attributes()
	use(18)
	check(1, 18, 3)
	after, _, _ := s.attributes()
	if after.evasion != before.evasion-8 {
		t.Fatal("shield evasion", before.evasion, after.evasion)
	}
	use(19)
	check(1, 19, 3)
	must(s.process(ctx, packet{0x11}.ints(8)))
	check(1, 0, 3)
	removed, _, _ := s.attributes()
	if removed.evasion != before.evasion {
		t.Fatal("evasion after removal")
	}
	use(8)
	check(8, 0, 3)
	use(18)
	check(0, 18, 3)
	use(8)
	check(8, 0, 3)
	use(1)
	use(18)
	check(1, 18, 3)
	exec("UPDATE interlude_items SET equipped_slot=-1 WHERE character_id=$1 AND item_id=18")
	use(19)
	check(1, 18, 3)
	login()
	check(1, 0, 3)
	use(18)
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
	shoot(0, true, 0)
	check(14, 17, 2)
	shoot(28, false, 0)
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
	// Same attacker and target stats, now with Marsh Zombie's combined 4071 and 4416 passives.
	use(14)
	shoot(13, false, packBowDefence(t, root, 20015))
	check(14, 0, 0)
	login()
	check(14, 0, 0)

	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,17,9)")
	login()
	use(1)
	use(14)
	capture, err := readNPCBowEffect(filepath.Join(root, "data"), 5098, 2)
	must(err)
	login()
	shoot(36, false, packBowDefence(t, root, 22215), capture)
	left := int32(8)
	check(14, 17, left)
	for _, tc := range []struct{ id, damage int32 }{{21012, 31}, {25430, 7}} {
		login()
		shoot(tc.damage, false, packBowDefence(t, root, tc.id))
		left--
		check(14, 17, left)
	}
	for _, tc := range []struct {
		distance        int32
		blocked, accept bool
	}{
		{618, false, false}, // exactly on the strict pursuit boundary
		{32, true, false},   // behind terrain
		{617, false, true},  // pursuit allowance
		{500, false, true},  // inside regular range
	} {
		login()
		check(14, 17, left)
		checkBowPursuit(t, s, now, tc.distance, tc.blocked, tc.accept)
		if tc.accept {
			left--
		}
		check(14, 17, left)
	}
	login()
	check(14, 17, left)

	checkRunningBowRoute(t, s, now)
	check(14, 17, left-1)
	login()
	check(14, 17, left-1)

	left--
	use(1)
	check(1, 0, left)
	use(14)
	check(14, 17, left)
	login()
	check(14, 17, left)
	use(18)
	check(0, 18, left)
	use(14)
	check(14, 17, left)
	checkMovingBowCombat(t, s, now)
	check(14, 17, left-2)
	use(1)
	check(1, 0, left-2)
	login()
	check(1, 0, left-2)
	// Use only definitions from the normal game loader. Change grades in both directions.
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,id,1 FROM unnest(ARRAY[13,271,272,273,274,275,276,277,278,279]) AS id")
	login()
	for _, id := range []int32{13, 14, 271, 272, 273, 274, 275, 276, 277, 278, 279, 13} {
		d := p.defs[id]
		if !d.bow || d.mask != 16384 || d.stats["pAtkRange"] <= 0 || d.stats["pAtkSpd"] <= 0 {
			t.Fatal("invalid bow", id)
		}
		arrow := int32(17)
		if id >= 274 {
			arrow = 1341
		}
		use(id)
		login()
		check(id, arrow, left-2)
	}
	buy(30004, 3000400, 17, 5)
	check(13, 17, left+3)
	if s.count(17) != 0 {
		t.Fatal("purchase split the arrow stack")
	}
	must(s.process(ctx, packet{0x11}.ints(7)))
	login()
	check(0, 0, left+3)
}
