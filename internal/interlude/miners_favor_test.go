package interlude

import (
	"errors"
	"os"
	"testing"

	"l2solo/internal/storage"
)

func TestMinersFavorOrder(t *testing.T) {
	order := []int32{30517, 30518, 30520, brunon}
	var visit func(int)
	visit = func(at int) {
		if at < len(order) {
			for i := at; i < len(order); i++ {
				order[i], order[at] = order[at], order[i]
				visit(at + 1)
				order[i], order[at] = order[at], order[i]
			}
			return
		}
		s := &play{selected: &character{ObjectID: 1}, bags: map[int32]bag{}}
		add := func(id int32) {
			var item held
			item.ItemID, item.Quantity, item.EquippedSlot = id, 1, -1
			s.bags[1] = append(s.bags[1], item)
		}
		s.journal[5] = 1
		add(bolterList)
		add(bolterSocks)
		for i, n := range order {
			event := ""
			if n == brunon {
				event = "30526-02"
			}
			step := s.minersTalk(n, 2, event)
			if step.next == 0 || (step.next == 2) != (i == len(order)-1) {
				t.Fatal(order, n, step)
			}
			add(step.give)
			if s.minersTalk(n, 2, event).next != 0 {
				t.Fatal("duplicate", n)
			}
		}
	}
	visit(0)
}

func TestMinersFavorPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_MINERS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, e := loadGamePack(root, "")
	must(e)
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func(level int32) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
			must(err)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	login(1)
	defer func() { s.leave() }()
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	action := func(key string) { t.Helper(); click("Script " + minersFavor + " " + key + ".htm") }
	page := func(key string) {
		t.Helper()
		if s.page == "" || s.page != p.stories[key] {
			t.Fatal("wrong dialog", key, s.page)
		}
	}
	visit := func(id int32, key string) { t.Helper(); visitQuestNPC(t, s, id); click("Script"); page(key) }
	total := func(id int32) int32 {
		var sum int32
		for _, it := range s.bag() {
			if it.ItemID == id {
				sum += it.Quantity
			}
		}
		return sum
	}
	cleared := func() {
		t.Helper()
		for id := int32(bolterList); id <= bolterSocks; id++ {
			if total(id) != 0 {
				t.Fatal("retained item", id)
			}
		}
	}
	start := func() {
		t.Helper()
		visit(bolter, "30554-02")
		action("30554-03")
		page("30554-03")
		action("30554-03")
		if s.journal[5] != 1 || total(bolterList) != 1 || total(bolterSocks) != 1 {
			t.Fatal("start")
		}
	}
	visit(bolter, "30554-01")
	action("30554-03")
	if s.journal[5] != 0 {
		t.Fatal("low level")
	}
	login(2)
	start()
	visit(30517, "30517-01")
	must(s.process(ctx, packet{0x64}.ints(5)))
	login(0)
	cleared()
	start()
	visit(bolter, "30554-04")
	action("30554-05")
	page("30554-05")
	action("30526-02")
	if total(minerPick) != 0 {
		t.Fatal("forged exchange")
	}
	stale := &play{game: g, ctx: ctx, user: s.user, selected: s.selected, bags: s.bags}
	stale.journal[5] = 1
	visit(30517, "30517-01")
	visit(30517, "30517-02")
	if err := stale.advanceStory(5, stale.minersTalk(30517, 2, "")); !errors.Is(err, errRefused) {
		t.Fatal("stale powder", err)
	}
	visit(30518, "30518-01")
	visit(30518, "30518-02")
	login(0)
	if s.journal[5] != 1 || total(boomPowder) != 1 || total(miningBoots) != 1 {
		t.Fatal("relogin")
	}
	visit(30520, "30520-01")
	visit(30520, "30520-02")
	visit(brunon, "30526-01")
	action("30526-02")
	page("30526-02")
	action("30526-02")
	visit(brunon, "30526-03")
	login(0)
	if s.journal[5] != 2 || total(bolterSocks) != 0 || total(minerPick) != 1 {
		t.Fatal("ready")
	}
	before := total(906)
	broken := s.minersTalk(bolter, 2, "")
	broken.amount = 0
	if err := s.advanceStory(5, broken); !errors.Is(err, errRefused) {
		t.Fatal("invalid reward", err)
	}
	login(0)
	if s.journal[5] != 2 || total(906) != before {
		t.Fatal("partial payout")
	}
	for id := int32(bolterList); id <= redstoneBeer; id++ {
		if total(id) != 1 {
			t.Fatal("lost item", id)
		}
	}
	stale.journal[5], stale.bags = 2, s.bags
	visit(bolter, "30554-06")
	if err := stale.advanceStory(5, stale.minersTalk(bolter, 2, "")); !errors.Is(err, errRefused) {
		t.Fatal("stale reward", err)
	}
	login(0)
	visit(bolter, "alreadycompleted")
	action("30554-03")
	if s.journal[5] != -1 || total(906) != before+1 {
		t.Fatal("payout")
	}
	cleared()
}

func TestMinersProsperityMaestroPostgres(t *testing.T) {
	testProsperity(t, 56)
}

func TestMinersFavorProsperityPostgres(t *testing.T) {
	testProsperity(t, 54)
}

func testProsperity(t *testing.T, class int32) {
	t.Helper()
	root := os.Getenv("TEST_CT0_MINERS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	ctx, _, db, c := quest404Database(t)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[39], class)
	must(err)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	s := &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	defer s.leave()
	const trial = "Script Q00221_TestimonyOfProsperity "
	const miner = "Script " + minersFavor + " "
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing %s at stages %d/%d: %.100s", cmd, s.journal[5], s.journal[221], s.page)
		}
		must(s.process(ctx, packet{0x21}.text(cmd)))
	}
	talk := func(id int32) { t.Helper(); visitServiceNPC(t, s, id); click("Script") }
	choose := func(prefix string) { t.Helper(); talk(bolter); click(prefix + "talk") }
	talk(30104)
	click(trial + "30104-04.htm")
	talk(30531)
	if hasBypass(s.page, trial+"talk") {
		click(trial + "talk")
	}
	click(trial + "30531-02.htm")
	click(trial + "30531-03.htm")
	if class == 56 {
		const maestro = "Script Q00231_TestOfTheMaestro "
		talk(30531)
		click(maestro + "talk")
		click(maestro + "30531-04.htm")
		selectTrial := func() {
			t.Helper()
			talk(30535)
			if !hasBypass(s.page, maestro+"talk") || s.journal[231] != 1 || s.journal[221] != 1 {
				t.Fatal("missing shared menu")
			}
			click(trial + "talk")
		}
		selectTrial()
		if s.count(3250) != 0 {
			t.Fatal("letter not delivered")
		}
		choose(trial)
		if s.count(3257) != 1 {
			t.Fatal("missing Bolter delivery")
		}
		selectTrial()
		selectTrial()
		if s.count(3261) != 1 || s.count(3257) != 0 || s.journal[231] != 1 {
			t.Fatal("trial receipt")
		}
		return
	}
	talk(30535)
	if hasBypass(s.page, trial+"talk") {
		click(trial + "talk")
	}
	if s.journal[221] != 1 || s.count(3250) != 0 || s.count(3246) != 1 {
		t.Fatal("trial setup")
	}
	choose(miner)
	click(miner + "30554-03.htm")
	if p.stories[intoWorld+"/30533-01"] != "" {
		talk(30533)
		click("Script " + intoWorld + " talk")
		click("Script " + intoWorld + " 30533-02.htm")
		if s.journal[10] != 1 || s.count(3248) != 1 {
			t.Fatal("Balanki changed trial state")
		}
		talk(30533)
		click(trial + "talk")
		if s.count(3248) != 0 || s.journal[10] != 1 {
			t.Fatal("trial not selected")
		}
	}
	choose(miner)
	click(miner + "30554-05.htm")
	if s.journal[5] != 1 || s.count(3257) != 0 {
		t.Fatal("trial item issued while talking about 5")
	}
	choose(trial)
	if s.count(3257) != 1 || s.journal[5] != 1 {
		t.Fatal("trial handoff")
	}
	talk(30535)
	if hasBypass(s.page, trial+"talk") {
		click(trial + "talk")
	}
	if s.count(3261) != 1 {
		t.Fatal("trial receipt")
	}
	talk(30532)
	talk(30517)
	talk(30517)
	if s.count(boomPowder) != 1 || s.count(3252) != 1 {
		t.Fatal("shared vendor")
	}
	talk(30518)
	talk(30520)
	if s.journal[10] == 1 {
		if s.count(redstoneBeer) != 1 {
			t.Fatal("Reed did not serve quest 5")
		}
		talk(30520)
		click("Script " + intoWorld + " 30520-02.htm")
		if s.count(7574) != 1 || s.journal[10] != 2 {
			t.Fatal("Reed did not serve quest 10")
		}
	}
	talk(brunon)
	click(miner + "30526-02.htm")
	if s.journal[5] != 2 {
		t.Fatal("collection incomplete")
	}
	before := s.count(906)
	choose(trial)
	if s.journal[5] != 2 || s.count(906) != before {
		t.Fatal("unrequested turn-in")
	}
	choose(miner)
	if s.journal[5] != -1 || s.count(906) != before+1 || s.journal[221] != 1 || s.count(3261) != 1 {
		t.Fatal("turn-in")
	}
	talk(30532)
	if s.count(3258) != 1 {
		t.Fatal("trial blocked after turn-in")
	}
}

// NPC dialogue requires a walkable position within interaction range.
func visitServiceNPC(t *testing.T, s *play, id int32) {
	t.Helper()
	g, ctx := s.game, s.ctx
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, group := range g.npcs {
		for _, n := range group {
			if n.data.ID != id {
				continue
			}
			if n.monster() {
				return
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
					return
				}
			}
		}
	}
	t.Fatal("no approach", id)
}
