package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"os"
	"regexp"
	"testing"
	"time"
)

func TestDestinyWorld(t *testing.T) {
	root := os.Getenv("TEST_DESTINY")
	if root == "" {
		t.Skip("requires private CT0 pack and temporary cluster")
	}
	p, e := loadGamePack(root, "")
	if e != nil {
		t.Fatal(e)
	}
	ctx, _, db, c := quest404Database(t)
	if ok, err := storage.New(db).ClassStorageAccess(ctx); err != nil || !ok {
		t.Fatal("class storage", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, e := db.ExecContext(ctx, query, append([]any{c.id}, args...)...)
		must(e)
	}
	give := func(id, count int32) {
		exec("INSERT INTO interlude_items(character_id,item_id,quantity)VALUES($1,$2,$3)", id, count)
	}

	level := func(l int) { exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[l]) }
	exec("UPDATE interlude_characters SET class_id=57,sp=435 WHERE object_id=$1")
	exec("INSERT INTO interlude_training VALUES($1,172,1)")
	level(75)
	give(1831, 5)
	give(1061, 1)
	give(79, 1)
	give(1460, 983)
	give(6013, 10)
	give(6018, 1)
	give(6023, 9)
	give(6019, 2)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func() {
		if s != nil {
			s.leave()
		}
		s = &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		t.Cleanup(s.leave)
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.pathDraw = func(int) int { return 0 }
	}
	login()
	var q int32
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing link %s at stage %d, %.125s", cmd, s.journal[q], s.page)
		}
		must(s.process(ctx, packet{0x21}.text(cmd)))
	}
	var bit int32
	visit := func(id int32) *npc {
		t.Helper()
		for _, n := range g.temporaryNPCs(time.Now()) {
			if n.data.ID != id || bit != 0 && n.soulBit != bit {
				continue
			}
			a := n.location()
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
			s.actor.here.Store(&presence{a, s.base().level})
			must(s.syncNPCs())
			if s.visible[n.id] != n {
				t.Fatal("temporary NPC", id)
			}
			s.target = n.id
			if !n.monster() {
				must(s.talk(n, 0))
			}
			return n
		}
		for _, group := range g.npcs {
			for _, n := range group {
				if n.data.ID != id || bit != 0 && n.soulBit != bit {
					continue
				}
				if n.monster() {
					return n
				}
				for dx := int32(-176); dx <= 176; dx += 16 {
					for dy := int32(-176); dy <= 176; dy += 16 {
						a := point{n.x + dx, n.y + dy, n.z}
						h, ok := g.geo.nearest(a)
						a.z = h.z
						if !ok || h.mask == 0 || distance3(a, n.point) > 250 {
							continue
						}
						s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
						s.actor.here.Store(&presence{a, s.base().level})
						must(s.syncNPCs())
						s.target = 0
						packetClick := packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)
						must(s.process(ctx, packetClick))
						must(s.process(ctx, packetClick))
						if s.pageSource != n {
							t.Fatal("menu", id)
						}
						return n
					}
				}
			}
		}
		t.Fatal("no approach", id)
		return nil
	}
	stage := func(k int32) {
		t.Helper()
		if s.journal[q] != k {
			t.Fatalf("quest %d got stage %d want %d %.150s", q, s.journal[q], k, s.page)
		}
	}
	talk := func(id int32, events ...string) {
		t.Helper()
		visit(id)
		prefix := ""
		for _, v := range dwarfQuests {
			if v.id == q {
				prefix = "Script " + v.name + " "
			}
		}
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		links := regexp.MustCompile(regexp.QuoteMeta(prefix) + `([^"]+)`)
		for _, event := range events {
			if len(event) == 2 || len(event) == 3 {
				event = questPage(id, event)
			}
			seen := map[string]bool{}
			var route func(string) []string
			route = func(h string) []string {
				if hasBypass(h, prefix+event) {
					return []string{event}
				}
				for _, link := range links.FindAllStringSubmatch(h, -1) {
					page := link[1]
					if seen[page] {
						continue
					}
					seen[page] = true
					if path := route(p.dwarves.pages[q][page]); len(path) > 0 {
						return append([]string{page}, path...)
					}
				}
				return nil
			}
			path := route(s.page)
			if len(path) == 0 {
				t.Fatalf("q%d stage %d npc %d no route to %s from %.180s", q, s.journal[q], id, event, s.page)
			}
			for _, a := range path {
				click(prefix + a)
			}
		}
	}
	kill := func(id int32, count int) {
		t.Helper()
		n := visit(id)
		for range count {
			target := n
			if n.raid == nil && n.dwarfOwner == 0 {
				target = &npc{id: n.id, data: n.data, point: n.point, hp: n.maxHP, maxHP: n.maxHP}
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
			s.actor.here.Store(&presence{n.location(), s.base().level})
			must(s.land(target, time.Now(), target.maxHP))
		}
	}
	use := func(item int32) {
		t.Helper()
		for _, v := range s.bag() {
			if v.ItemID == item {
				must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
				return
			}
		}
		t.Fatal("missing", item)
	}
	visit(30109)
	must(s.process(ctx, packet{0x21}.text("ClassSlot add 5")))
	if !s.inside {
		t.Fatal("missing prerequisite")
	}
	q = 234
	talk(31002, "03")
	stage(1)
	kill(25035, 1)
	talk(31027)
	talk(31002)
	stage(2)
	for i, boss := range []int32{25054, 25126, 25220} {
		kill(boss, 1)
		talk(31028 + int32(i))
	}
	talk(31002)
	stage(3)
	talk(30182, "01c")
	talk(31002)
	stage(4)
	talk(30847)
	talk(31002)
	stage(5)
	talk(30178, "01a")
	talk(30833, "01b")
	stage(7)
	q = 348
	talk(30864, "05")
	stage(2)
	kill(20657, 1)
	talk(30864, "09", "17")
	stage(5)
	talk(31001)
	talk(30978)
	kill(27182, 1)
	talk(30978)
	talk(30645)
	talk(30979)
	kill(27183, 1)
	talk(30979)
	talk(30144)
	talk(30980)
	kill(27184, 1)
	talk(30980)
	talk(30977)
	stage(21)
	talk(30864)
	talk(30864, "36")
	stage(24)
	kill(20829, 103)
	stage(24)
	login()
	kill(20829, 1)
	stage(0)
	if s.count(4295) != 1 {
		t.Fatal("blooded fabric")
	}
	visit(31862)
	click("BaiumEnter")
	if s.count(4295) != 0 || position(s.selected) != (point{114077, 15882, 10078}) {
		t.Fatal("vortex")
	}
	q = 234
	baium := visit(29020)
	must(s.land(baium, time.Now(), 1))
	if s.count(4673) != 0 {
		t.Fatal("without knife")
	}
	use(4665)
	must(s.land(baium, time.Now(), 1))
	if s.count(4673) != 1 {
		t.Fatal("knife", s.bag())
	}
	talk(30833)
	stage(8)
	talk(31002)
	stage(9)
	talk(31002)
	stage(9)
	if s.count(1460) != 983 {
		t.Fatal("insufficient crystals debited")
	}
	exec("UPDATE interlude_items SET quantity=984 WHERE character_id=$1 AND item_id=1460")
	login()
	must(s.process(ctx, packet{0x21}.text("Script Q00234_FatesWhisper selectAGrade_80")))
	stage(9)
	talk(31002, "selectBGrade_79", "confirmWeapon")
	stage(10)
	login()
	talk(31002, "selectAGrade_80")
	stage(-1)
	if s.count(80) != 1 || s.count(5011) != 1 || s.count(1460) != 0 || s.count(79) != 0 {
		t.Fatal("weapon exchange")
	}
	q = 373
	talk(30166, "04")
	stage(1)
	kill(21115, 1)
	use(6009)
	if s.count(6009) != 0 {
		t.Fatal("pouch not consumed")
	}
	mix := func(i, c int32) {
		t.Helper()
		talk(31149, fmt.Sprintf("31149-03-%d.htm", i), fmt.Sprintf("31149-06-%d.htm", c), "31149-12-1")
	}
	mix(6013, 6018)
	mix(6023, 6019)
	mix(6029, 6019)
	if s.count(6320) != 1 {
		t.Fatal("pure silver")
	}
	q = 235
	talk(30721, "06")
	talk(30721)
	stage(2)
	talk(30718, "03")
	kill(20965, 1)
	stage(4)
	talk(30718)
	talk(30721, "12")
	stage(6)
	kill(21090, 1)
	stage(7)
	talk(31149, "31149-success.htm")
	stage(8)
	talk(30721, "16")
	stage(-1)
	if s.count(729) != 1 || s.count(5011) != 0 {
		t.Fatal("elixir")
	}
	q = 241
	talk(31739)
	stage(0)
	mainXP, mainSP := s.selected.Xp, s.selected.Sp
	visit(30109)
	click("ClassSlot add 5")
	if s.inside {
		t.Fatal("class change refused")
	}
	login()
	if s.activeSlot != 1 || s.base().level != 40 || s.selected.ClassID != 5 || s.selected.Sp != 0 || len(s.learned) == 0 {
		t.Fatal("subclass", s.activeSlot, s.base().level)
	}
	talk(31739)
	stage(0)
	level(50)
	login()
	talk(31739, "03")
	talk(30753, "02")
	talk(30754, "02")
	kill(27113, 1)
	stage(4)
	talk(31739, "07")
	talk(31042, "02")
	kill(20244, 10)
	stage(7)
	talk(31042, "05")
	talk(31739, "10")
	talk(30692, "02")
	talk(31739, "13")
	talk(31742, "02")
	talk(31744, "02")
	talk(31336, "02")
	kill(21508, 5)
	stage(15)
	talk(31336, "05")
	talk(31743, "02")
	talk(31742, "05")
	talk(31740, "02")
	talk(31272, "02")
	stage(20)
	talk(31272)
	stage(20)
	give(6023, 50)
	give(6022, 10)
	give(6025, 10)
	for id, count := range map[int32]int32{6019: 5, 6020: 2} {
		if s.count(id) == 0 {
			give(id, count)
		} else {
			exec("UPDATE interlude_items SET quantity=quantity+$2 WHERE character_id=$1 AND item_id=$3", count, id)
		}
	}
	login()
	q = 373
	for range 5 {
		mix(6023, 6019)
	}
	mix(6022, 6020)
	mix(6025, 6020)
	mix(6028, 6031)
	if s.count(6029) != 5 || s.count(6033) != 1 {
		t.Fatal("missing alchemy products")
	}
	q = 241
	talk(31272, "05")
	talk(31740, "05")
	stage(-1)
	q = 242
	talk(31742)
	stage(0)
	level(60)
	login()
	talk(31742)
	stage(1)
	for range 2 {
		must(s.process(ctx, packet{0x64}.ints(242)))
	}
	stage(0)
	if s.count(7677) != 1 {
		t.Fatal("invitation")
	}
	talk(31742)
	stage(1)
	talk(31743, "05")
	talk(31744, "02")
	talk(31751, "02")
	for bit = 1; bit <= 8; bit *= 2 {
		talk(31752)
		if bit == 1 {
			login()
			talk(31752)
			stage(4)
		}
	}
	bit = 0
	stage(5)
	talk(31751)
	talk(30759, "02")
	talk(30738, "02")
	talk(30759, "05")
	stage(9)
	kill(27317, 6)
	if s.count(7595) != 4 {
		t.Fatal("orb limit")
	}
	for bit = 1; bit <= 8; bit *= 2 {
		talk(31748, "03")
	}
	bit = 0
	stage(10)
	talk(31746)
	must(s.tick(time.Now().Add(4 * time.Second)))
	talk(31747)
	talk(31743)
	stage(-1)
	q = 246
	talk(31740)
	stage(0)
	level(65)
	login()
	talk(31740, "04")
	talk(31741, "02")
	kill(21541, 1)
	kill(21544, 1)
	stage(3)
	talk(31741, "05")
	kill(25325, 1)
	stage(5)
	talk(31741, "08")
	talk(30721, "02")
	stage(-1)
	q = 247
	talk(31740)
	stage(0)
	level(75)
	login()
	talk(31740, "03", "TELEPORT")
	stage(2)
	if position(s.selected) != (point{143209, 43968, -3038}) {
		t.Fatal("teleport")
	}
	login()
	checkNobleList(t, s, false)
	talk(31745, "05")
	checkNobleList(t, s, true)
	stage(-1)
	xp := s.selected.Xp
	must(s.process(ctx, packet{0x21}.text("Script Q00247_PossessorOfAPreciousSoul4 31745-05.htm")))
	login()
	if s.count(7694) != 1 || s.base().noble != 1 || s.selected.Xp != xp {
		t.Fatal("noble replay")
	}
	use(7694)
	login()
	var worn int
	must(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM interlude_items WHERE character_id=$1 AND item_id=7694 AND equipped_slot=15", c.id).Scan(&worn))
	if worn != 1 {
		t.Fatal("tiara not equipped")
	}
	visit(30109)
	// Fail after clearing the active training rows. Nothing may be lost.
	exec("UPDATE interlude_classes SET training='[{\"id\":172,\"rank\":0}]' WHERE character_id=$1 AND slot=0")
	if err := s.process(ctx, packet{0x21}.text("ClassSlot switch 0")); err == nil {
		t.Fatal("expected invalid training to fail")
	}
	login()
	if s.activeSlot != 1 || s.selected.Xp != xp || len(s.learned) == 0 {
		t.Fatal("partial class switch")
	}
	exec("UPDATE interlude_classes SET training='[{\"id\":172,\"rank\":1}]' WHERE character_id=$1 AND slot=0")
	visit(30109)
	s.startReuse(1324, 1, time.Now(), 1800000)
	click("ClassSlot switch 0")
	login()
	if !s.skillReuse[1324].After(time.Now()) {
		t.Fatal("class change reset noble cooldown")
	}
	checkNobleList(t, s, true)
	if s.activeSlot != 0 || s.selected.ClassID != 57 || s.selected.Xp != mainXP || s.selected.Sp != mainSP || len(s.learned) != 1 || s.base().noble != 1 {
		t.Fatal("main restoration")
	}
	visit(30109)
	click("ClassSlot switch 1")
	login()
	if s.activeSlot != 1 || s.selected.Xp != xp || s.base().noble != 1 {
		t.Fatal("sub restoration")
	}
	visit(30511)
	click("ClassSlot add 55")
	login()
	checkNobleList(t, s, true)
	if s.activeSlot != 2 || s.selected.ClassID != 55 || s.base().level != 40 || s.base().race != 4 || s.base().noble != 1 {
		t.Fatal("second subclass")
	}
	visit(30511)
	if hasBypass(s.page, "ClassSlot add 55") {
		t.Fatal("duplicate")
	}

}

func TestDestinyAlchemy(t *testing.T) {
	for _, f := range alchemy {
		for temp, threshold := range []int{100, 45, 15} {
			for _, draw := range []int{threshold - 1, threshold} {
				if draw == 100 {
					continue
				}
				x := dwarfStep{q: 373, stage: 1, n: 31149, items: map[int32]int32{5904: 1, f.source: f.amount, f.catalyst: 1}, delta: map[int32]int32{}, choice: destinyChoice{ingredient: f.source, catalyst: f.catalyst}, action: fmt.Sprintf("31149-12-%d", temp+1), roll: func(int) int { return draw }}
				x.resolve()
				want := int32(0)
				if draw < threshold {
					want = int32(temp + 1)
				}
				if x.count(f.product) != want || x.count(f.source) != 0 || x.count(f.catalyst) != 0 {
					t.Fatal(f, temp, draw, x.delta)
				}
				x.resolve()
				if x.count(f.product) != want || x.count(f.source) != 0 || x.count(f.catalyst) != 0 {
					t.Fatal("replay", f)
				}
			}
		}
	}
}
func TestDestinyClassRestrictions(t *testing.T) {
	for _, c := range []int32{5, 55, 57, 117, 118} {
		if canAddClass(c, 100, 100, nil, 57) || canAddClass(c, 100, 100, nil, classFamily(c)) || canAddClass(c, 99, 100, nil, 5) {
			t.Fatal(c)
		}
	}
	if canAddClass(57, 100, 100, []storage.InterludeClass{{ClassID: 5, Xp: 99}}, 55) {
		t.Fatal("other slot below 75")
	}
	if canAddClass(57, 100, 100, []storage.InterludeClass{{ClassID: 117, Xp: 100}}, 55) {
		t.Fatal("third occupation bypass")
	}
}
