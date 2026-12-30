package interlude

import (
	"bytes"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestEnchantAudit(t *testing.T) {
	root := os.Getenv("TEST_DWARF_PATHS")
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
	var eligible, perks int
	for id, d := range p.defs {
		if d.enchant == nil {
			continue
		}
		eligible++
		if d.enchant.skill != 0 {
			perks++
		}
		for level, chance := range d.enchant.rates {
			want := 66.
			if level < 3 || level == 3 && d.mask == 0x8000 {
				want = 100
			}
			if level == 16 {
				want = 0
			}
			if chance != want {
				t.Fatalf("id %d +%d: %v", id, level, chance)
			}
		}
	}
	if eligible != 1580 || perks != 76 {
		t.Fatal("gear/perks", eligible, perks)
	}
	checkEnchantBonuses(t, &p)
	ctx, open, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	sink := &packetSink{}
	var s *play
	login := func() {
		t.Helper()
		if s != nil {
			s.leave()
		}
		s = &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: sink}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	login()
	t.Cleanup(func() { s.leave() })
	insert := func(id, level, qty int32) int32 {
		t.Helper()
		var obj int32
		must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level) VALUES($1,$2,$3,$4) RETURNING object_id", c.id, id, qty, level).Scan(&obj))
		return obj
	}
	lookup := func(obj int32) *held {
		for i := range s.bag() {
			if s.bag()[i].ObjectID == obj {
				return &s.bag()[i]
			}
		}
		return nil
	}
	send := func(msg, want packet) {
		t.Helper()
		sink.buf.Reset()
		must(s.process(ctx, msg))
		if want == nil {
			return
		}
		for b := sink.buf.Bytes(); len(b) > 0; b = b[int(le.Uint16(b)):] {
			if bytes.Equal(b[2:le.Uint16(b)], want) {
				return
			}
		}
		t.Fatalf("packet %x missing %x", msg, want)
	}
	selectScroll := func(obj int32) { t.Helper(); send(packet{0x14}.ints(obj, 0), packet{0x6f}.ints(lookup(obj).ItemID)) }
	attempt := func(sc, obj int32, roll float64, want int32) {
		t.Helper()
		s.enchantDraw = func() float64 { return roll }
		selectScroll(sc)
		send(packet{0x58}.ints(obj), packet{0x81}.ints(want))
	}
	var attempts int
	for _, row := range []struct {
		weapon, armor, neck, full int32
		normal, blessed, crystal  int32
	}{
		{69, 58, 910, 396, 955, 6575, 957},
		{72, 354, 119, 60, 951, 6573, 953},
		{79, 357, 918, 359, 947, 6571, 949},
		{80, 365, 924, 374, 729, 6569, 731},
		{82, 375, 920, 411, 959, 6577, 961},
	} {
		for k, id := range []int32{row.weapon, row.armor, row.neck, row.full} {
			offset := int32(1)
			if k == 0 {
				offset = 0
			}
			safe := int32(3)
			if k == 3 {
				safe = 4
			}
			for _, sc := range []int32{row.normal + offset, row.blessed + offset, row.crystal + offset} {
				obj := insert(id, safe-1, 1)
				scroll := insert(sc, 0, 1)
				must(s.loadBags(ctx))
				attempt(scroll, obj, .99999, safe)
				if lookup(scroll) != nil || lookup(obj).EnchantLevel != safe {
					t.Fatal("safe", id, sc)
				}
				scroll = insert(sc, 0, 1)
				must(s.loadBags(ctx))
				attempt(scroll, obj, .659999, safe+1)
				if lookup(scroll) != nil || lookup(obj).EnchantLevel != safe+1 {
					t.Fatal("boundary", id, sc)
				}
				scroll = insert(sc, 0, 1)
				must(s.loadBags(ctx))
				var want int32
				if sc == row.crystal+offset {
					want = safe + 2
				}
				attempt(scroll, obj, .66, want)
				if lookup(scroll) != nil {
					t.Fatal("scroll retained", sc)
				}
				if sc == row.normal+offset {
					if lookup(obj) != nil {
						t.Fatal("not broken", id, sc)
					}
				} else if lookup(obj) == nil || lookup(obj).EnchantLevel != want {
					t.Fatal("failure or crystal", id, sc)
				}
				attempts += 3
				_, err := db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND object_id=$2", c.id, obj)
				must(err)
			}
		}
	}
	t.Log("boundary attempts", attempts, "eligible", eligible, "perks", perks)
	// Verify every level on the same equipped weapon, including character and peer appearance.
	obj := insert(69, 0, 1)
	must(s.loadBags(ctx))
	send(packet{0x14}.ints(obj, 0), nil)
	if lookup(obj).EquippedSlot != 7 {
		t.Fatal("equip")
	}
	for level := int32(1); level <= 16; level++ {
		scroll := insert(957, 0, 1)
		must(s.loadBags(ctx))
		attempt(scroll, obj, .999, level)
		if bytes.Contains(sink.buf.Bytes(), packet{0x48}.ints(c.id, c.id, 2024, 1)) != (level == 7 || level == 15) {
			t.Fatal("weapon firework", level)
		}
		if s.bag().weaponGlow() != byte(level) || s.actor.view.Load().glow != byte(level) {
			t.Fatal("glow", level)
		}
	}
	login()
	if lookup(obj).EnchantLevel != 16 || lookup(obj).def.stats["pAtk"] != 109 || s.bag().weaponGlow() != 16 {
		t.Fatal("relogin +16")
	}
	bad := insert(955, 0, 1)
	must(s.loadBags(ctx))
	attempt(bad, obj, 0, 0)
	if lookup(bad) == nil || lookup(obj).EnchantLevel != 16 {
		t.Fatal("normal cap")
	}
	cry := insert(957, 0, 1)
	must(s.loadBags(ctx))
	attempt(cry, obj, .999, 16)
	if lookup(cry) != nil || lookup(obj).EnchantLevel != 16 {
		t.Fatal("crystal cap")
	}
	// Blessed failure resets and unequips, including after relog, without consuming another scroll on replay.
	bow := insert(7575, 4, 1)
	bl := insert(6577, 0, 2)
	must(s.loadBags(ctx))
	send(packet{0x14}.ints(bow, 0), nil)
	if lookup(bow).EquippedSlot != 7 {
		t.Fatal("bow")
	}
	attempt(bl, bow, .66, 0)
	send(packet{0x58}.ints(bow), packet{0x81}.ints(0))
	login()
	if lookup(bow).EquippedSlot != -1 || lookup(bow).EnchantLevel != 0 || lookup(bl).Quantity != 1 {
		t.Fatal("blessed/replay")
	}
	for _, tc := range []struct{ id, level, scroll, crystal, count int32 }{
		{69, 3, 955, 1458, 855}, {365, 4, 730, 1461, 305}, {910, 4, 956, 1458, 98}, {7575, 5, 959, 1462, 2970},
	} {
		o := insert(tc.id, tc.level, 1)
		sc := insert(tc.scroll, 0, 1)
		must(s.loadBags(ctx))
		send(packet{0x14}.ints(o, 0), nil)
		if lookup(o).EquippedSlot < 0 {
			t.Fatal("not equipped", tc.id)
		}
		before := s.count(tc.crystal)
		attempt(sc, o, .66, 0)
		login()
		if lookup(o) != nil || lookup(sc) != nil || s.count(tc.crystal) != before+tc.count {
			t.Fatal("break", tc.id, s.count(tc.crystal)-before)
		}
	}
	// Refuse the wrong grade, wrong category, a foreign object and stale DB state.
	wrong := insert(58, 0, 1)
	weapon := insert(69, 0, 1)
	_, _, other, owner := quest404Database(t)
	var foreign int32
	must(other.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,69,1) RETURNING object_id", owner.id).Scan(&foreign))
	must(s.loadBags(ctx))
	attempt(bad, wrong, 0, 0)
	attempt(bl, weapon, 0, 0)
	attempt(bad, foreign, 0, 0)
	attempt(bad, 0, 0, 0)
	selectScroll(bad)
	login()
	send(packet{0x58}.ints(weapon), packet{0x81}.ints(0))
	selectScroll(bad)
	_, e = db.ExecContext(ctx, "UPDATE interlude_items SET enchant_level=1 WHERE object_id=$1", weapon)
	must(e)
	send(packet{0x58}.ints(weapon), packet{0x81}.ints(0))
	login()
	if lookup(bad) == nil || lookup(bl) == nil || lookup(weapon).EnchantLevel != 1 || lookup(wrong).EnchantLevel != 0 {
		t.Fatal("refusal")
	}

	// Two independent connections see the same pre-enchant inventory. Only one can spend.
	raceScroll := insert(6575, 0, 2)
	raceGear := insert(69, 0, 1)
	must(s.loadBags(ctx))
	secondDB := open()
	secondGame := &Game{gamePack: p, db: secondDB, q: storage.New(secondDB)}
	second := &play{game: secondGame, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
	must(second.list(ctx))
	must(second.process(ctx, packet{13}.ints(0)))
	must(second.process(ctx, packet{3}))
	defer second.leave()
	selectScroll(raceScroll)
	must(second.process(ctx, packet{0x14}.ints(raceScroll, 0)))
	results := make(chan error, 2)
	for _, session := range []*play{s, second} {
		go func() { results <- session.process(ctx, packet{0x58}.ints(raceGear)) }()
	}
	first, otherErr := <-results, <-results
	must(first)
	must(otherErr)
	login()
	if lookup(raceScroll) == nil || lookup(raceScroll).Quantity != 1 || lookup(raceGear).EnchantLevel != 1 {
		t.Fatal("concurrent double spend")
	}
	// Force failure after consumption and deletion. The whole operation must roll back.
	broken := insert(69, 3, 1)
	_, e = db.ExecContext(ctx, "UPDATE interlude_items SET quantity=2147483647 WHERE character_id=$1 AND item_id=1458", c.id)
	must(e)
	must(s.loadBags(ctx))
	attempt(bad, broken, .9, 0)
	login()
	if lookup(broken) == nil || lookup(broken).EnchantLevel != 3 || lookup(bad) == nil {
		t.Fatal("crystal overflow failed to roll back")
	}
	// Finish a heavy set through the packet path and verify that the bonus disappears on removal.
	for _, id := range []int32{58, 59, 47} {
		level := int32(6)
		if id == 47 {
			level = 5
		}
		piece := insert(id, level, 1)
		must(s.loadBags(ctx))
		send(packet{0x14}.ints(piece, 0), nil)
		if id == 47 {
			before, _, _ := s.attributes()
			sc := insert(958, 0, 1)
			must(s.loadBags(ctx))
			attempt(sc, piece, .999, 6)
			if !bytes.Contains(sink.buf.Bytes(), packet{0x48}.ints(c.id, c.id, 2024, 1)) {
				t.Fatal("armor firework")
			}
			login()
			after, _, _ := s.attributes()
			if before.setRegen != 0 || after.setRegen != 1.518 || after.pDef-before.pDef < 27 {
				t.Fatal("set after login", after.setRegen, after.pDef-before.pDef)
			}
			send(packet{0x11}.ints(6), nil)
			after, _, _ = s.attributes()
			if after.setRegen != 0 || s.bag().armorBonus() != nil {
				t.Fatal("stale set")
			}
		}
	}
	// Exercise the real protocol with the previous overflow still present.
	o := insert(69, 3, 1)
	must(s.loadBags(ctx))
	req := packet{0x72}.ints(o, 1)
	send(req, packet{0x64}.ints(562, 0))
	_, e = db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,248,1)", c.id)
	must(e)
	s.learned = append(s.learned, skillDefinition{ID: 248, Mode: "P", DisplayLevel: 1})
	send(packet{0x14}.ints(o, 0), nil)
	send(req, packet{37})
	if s.crystalReady.IsZero() || lookup(o) == nil || lookup(o).EquippedSlot != 7 {
		t.Fatal("crystallize rollback")
	}
	_, e = db.ExecContext(ctx, "UPDATE interlude_items SET quantity=1 WHERE character_id=$1 AND item_id=1458", c.id)
	must(e)
	must(s.loadBags(ctx))
	s.crystalReady = s.commandTime().Add(time.Minute)
	send(req, packet{37})
	s.crystalReady = time.Time{}
	send(req.ints(0), packet{37})
	send(packet{0x72}.ints(o, 0), packet{37})
	send(req, packet{0x64}.ints(1258, 1, 3, 69))
	s.crystalReady = time.Time{}
	send(req, packet{37})
	login()
	if lookup(o) != nil || s.count(1458) != 1441 {
		t.Fatal("crystallize replay", s.count(1458))
	}
}

func checkEnchantBonuses(t *testing.T, p *gamePack) {
	t.Helper()
	for _, tc := range []struct{ id, p, m int32 }{{69, 10, 10}, {83, 10, 10}, {72, 15, 15}, {78, 20, 15}, {80, 20, 15}, {82, 25, 20}, {214, 30, 20}, {7575, 50, 20}} {
		d := p.defs[tc.id]
		before := d.stats["pAtk"]
		after := d.enchanted(4)
		if after.stats["pAtk"] != before+tc.p || after.stats["mAtk"] != d.stats["mAtk"]+tc.m || d.stats["pAtk"] != before {
			t.Fatal("weapon", tc.id)
		}
	}
	for id, key := range map[int32]string{58: "pDef", 60: "pDef", 486: "pDef", 626: "sDef", 920: "mDef", 879: "mDef", 847: "mDef"} {
		d := p.defs[id]
		if d.enchanted(4).stats[key]-d.stats[key] != 6 || d.enchanted(16).stats[key]-d.stats[key] != 42 {
			t.Fatal("defence", id)
		}
	}
	var sets int
	for _, d := range p.defs {
		if d.enchant == nil || d.enchant.set == nil {
			continue
		}
		set := d.enchant.set
		var b bag
		for _, id := range set.pieces {
			if id == 0 {
				continue
			}
			def := p.defs[id]
			b = append(b, held{storage.InterludeItem{ItemID: id, EquippedSlot: def.slot, EnchantLevel: 6, Quantity: 1}, def.enchanted(6)})
		}
		if b.armorBonus() != set {
			t.Fatal("set", set.pieces)
		}
		for i := range b {
			b[i].EnchantLevel = 5
			if b.armorBonus() != nil {
				t.Fatal("partial set", set.pieces)
			}
			b[i].EnchantLevel = 6
		}
		sets++
	}
	if sets != 49 {
		t.Fatal(sets)
	}
	for _, id := range []int32{2554, 2557, 2558, 2559, 2560, 6580} {
		d := p.defs[id]
		b := bag{{storage.InterludeItem{ItemID: id, EquippedSlot: 7, EnchantLevel: 4, Quantity: 1}, d.enchanted(4)}}
		base := p.classes[53].atXP(p.experience.ToLevel[76])
		base.hp, base.mp, base.cp = 1000, 1000, 1000
		a, _, _ := b.attributes(b.applyWeaponVitals(base))
		b[0].EnchantLevel = 3
		z, _, _ := b.attributes(b.applyWeaponVitals(base))
		switch id {
		case 2554:
			if a.accuracy <= z.accuracy {
				t.Fatal("guidance")
			}
		case 2557:
			if a.critAdd != 61.4 || z.critAdd != 0 {
				t.Fatal("crit damage")
			}
		case 2558:
			if a.hp != 1250 || z.hp != 1000 {
				t.Fatal("health")
			}
		case 2559:
			if a.crit-z.crit < 50 {
				t.Fatal("focus")
			}
		case 2560:
			if a.pSpeed <= z.pSpeed {
				t.Fatal("haste")
			}
		case 6580:
			if a.hp != 1150 || a.mp != 1200 || a.cp != 1300 {
				t.Fatal("robust health", a.hp, a.mp, a.cp)
			}
		}
	}
}

func TestEnchantInstanceBonuses(t *testing.T) {
	for _, tc := range []struct {
		grade                string
		one, two, bow, magic int32
	}{
		{"D", 2, 2, 4, 2}, {"C", 3, 4, 6, 3}, {"B", 3, 4, 6, 3}, {"A", 4, 5, 8, 3}, {"S", 5, 6, 10, 4},
	} {
		for k, step := range []int32{tc.one, tc.two, tc.bow} {
			d := itemDef{slot: 7, grade: tc.grade, bow: k == 2, stats: map[string]int32{"pAtk": 30, "mAtk": 10}}
			if k != 0 {
				d.mask = 16384
			}
			for level, mul := range map[int32]int32{0: 0, 1: 1, 3: 3, 4: 5, 16: 29} {
				data := d.enchanted(level).stats
				if data["pAtk"] != 30+step*mul || data["mAtk"] != 10+tc.magic*mul || d.stats["pAtk"] != 30 {
					t.Fatal(tc.grade, k, level, data)
				}
			}
		}
	}
}

func TestCrystalYield(t *testing.T) {
	for i, grade := range []string{"D", "C", "B", "A", "S"} {
		h := held{def: itemDef{grade: grade, crystalBase: 100}}
		h.Quantity, h.ItemID, h.EnchantLevel = 1, 69, 4
		for _, slot := range []int32{6, 7} {
			h.def.slot = slot
			id, n, need := h.crystalYield()
			want := 100 + 6*crystalGrades[grade].armor
			if slot == 7 {
				want = 100 + 5*crystalGrades[grade].weapon
			}
			if id != 1458+int32(i) || n != want || need != int32(i+1) {
				t.Fatal(grade, id, n, need)
			}
		}
		h.def.temporary = true
		if _, n, _ := h.crystalYield(); n != 0 {
			t.Fatal("temporary item")
		}
		h.def.temporary = false
		h.ItemID = 6611
		if _, n, _ := h.crystalYield(); n != 0 {
			t.Fatal("hero item")
		}
	}
}
