package interlude

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestKnightPostgres(t *testing.T) {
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
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query, c.id); must(e) }

	if len(p.fighters) != 12 {
		t.Fatal("missing fighter menus")
	}
	level := func(l int) {
		exec(fmt.Sprintf("UPDATE interlude_characters SET xp=%d WHERE object_id=$1", p.experience.ToLevel[l]))
	}
	exec("UPDATE interlude_characters SET class_id=0,sp=115200 WHERE object_id=$1")
	level(19)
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
		must(s.resumeTraining(ctx))
	}
	login()
	defer func() { s.leave() }()
	visit := func(id int32) *npc {
		t.Helper()
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID != id {
					continue
				}
				s.target = n.id
				s.visible = map[int32]*npc{n.id: n}
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
				must(s.talk(n, 0))
				return n
			}
		}
		t.Fatalf("no spawn for %d", id)
		return nil
	}
	click := func(cmd string) { t.Helper(); must(s.bypass(packet{}.text(cmd))) }
	change := func(master int32, script, menu, action string) {
		t.Helper()
		visit(master)
		click(script)
		click(script + " " + menu)
		click(script + " " + action)
	}
	first := func() { change(30066, "Script ElfHumanFighterChange1", "30066-05.htm", "4") }
	second := func() { change(30109, "Script ElfHumanFighterChange2", "30109-10.htm", "5") }
	add := func(id int) {
		exec(fmt.Sprintf("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,%d,1)", id))
	}
	train := func(id, rank, cost int32) {
		t.Helper()
		n := visit(30010)
		click(fmt.Sprintf("npc_%d_SkillList", n.id))
		if s.trainer != n.id {
			t.Fatal("missing trainer menu")
		}
		before := s.selected.Sp
		must(s.learn(packet{0x6c}.ints(id, rank, 0)))
		if before-s.selected.Sp != cost {
			t.Fatalf("class %d skill %d/%d charged %d, want %d", s.selected.ClassID, id, rank, before-s.selected.Sp, cost)
		}
	}
	add(1161)
	login()
	first()
	if s.selected.ClassID != 0 || s.count(1161) != 1 || s.page != p.fighters[30066].pages["30066-25.htm"] {
		t.Fatal("level 19")
	}
	level(20)
	login()
	train(153, 1, 0)
	first()
	click("Script ElfHumanFighterChange1 4")
	login()
	if s.selected.ClassID != 4 || s.count(1161) != 0 || s.count(8869) != 15 {
		t.Fatalf("knight %d %d %d", s.selected.ClassID, s.count(1161), s.count(8869))
	}
	train(153, 1, 4700)
	train(217, 1, 4700)
	train(147, 1, 2300)
	train(232, 1, 1500)
	if len(s.learned) != 4 {
		t.Fatal("missing knight passives")
	}
	train(153, 2, 0)
	level(40)
	login()
	train(318, 1, 0)
	train(153, 2, 12000)
	add(2633)
	add(2734)
	login()
	second()
	if s.selected.ClassID != 4 || s.page != p.fighters[30109].pages["30109-51.htm"] {
		t.Fatal("incomplete marks")
	}
	add(2820)
	level(39)
	login()
	second()
	if s.selected.ClassID != 4 || s.page != p.fighters[30109].pages["30109-48.htm"] {
		t.Fatal("level 39")
	}
	level(40)
	login()
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=2820")
	second()
	login()
	if s.selected.ClassID != 4 || s.count(2633) != 1 || s.count(2734) != 1 || s.count(8870) != 0 {
		t.Fatal("failed rollback")
	}
	add(2820)
	login()
	second()
	click("Script ElfHumanFighterChange2 5")
	login()
	if s.selected.ClassID != 5 || s.count(2633)+s.count(2734)+s.count(2820) != 0 || s.count(8870) != 15 || s.count(8869) != 15 {
		t.Fatal("paladin")
	}
	train(153, 3, 35000)
	train(318, 1, 0)
	level(45)
	login()
	train(318, 1, 0)
	level(46)
	exec("UPDATE interlude_characters SET sp=54999 WHERE object_id=$1")
	login()
	train(318, 1, 0)
	exec("UPDATE interlude_characters SET sp=55000 WHERE object_id=$1")
	login()
	train(318, 2, 0)
	train(318, 1, 55000)
	level(64)
	login()
	train(322, 1, 0)
	exec("UPDATE interlude_characters SET sp=300000 WHERE object_id=$1")
	login()
	train(322, 2, 0)
	train(322, 1, 300000)
	train(318, 1, 0)
	login()
	if len(s.learned) != 6 || s.selected.Sp != 0 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 318 && d.stance != nil }) || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 153 && d.DisplayLevel == 3 }) {
		t.Fatal("lost training")
	}
}

func TestFighterMasteryConditions(t *testing.T) {
	for _, weapon := range []string{"SWORD", "BLUNT", "BOW", "DAGGER", ""} {
		for _, heavy := range []bool{false, true} {
			var b bag
			if weapon != "" {
				var hand held
				hand.EquippedSlot = 7
				hand.def.weaponType = weapon
				b = append(b, hand)
			}
			var chest held
			chest.EquippedSlot = 10
			chest.def.heavy = heavy
			chest.def.mask = 0x8000
			b = append(b, chest)
			base := template{level: 20, mods: &statMods{}}
			before, _, _ := b.attributes(base)
			base.skills = []skillDefinition{{ID: 217, Bonus: 1.5}, {ID: 232, Bonus: 17.7}, {ID: 147, Bonus: 19}}
			after, _, _ := b.attributes(base)
			atk, def := 0.0, 0.0
			if weapon == "SWORD" || weapon == "BLUNT" {
				atk = 1.5
			}
			if heavy {
				def = 17.7
			}
			if math.Abs(after.attack-before.attack-atk) > 1e-8 || math.Abs(after.defence-before.defence-def) > 1e-8 || after.mDef-before.mDef != 19 {
				t.Fatalf("%s heavy=%t delta %v / %v / %d", weapon, heavy, after.attack-before.attack, after.defence-before.defence, after.mDef-before.mDef)
			}
		}
	}
}

func TestFighterTrees(t *testing.T) {
	root := os.Getenv("TEST_CT0_FIGHTERS")
	if root == "" {
		t.Skip("requires reimported CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := 11
	if p.report.WizardQuest {
		want++
	}
	if p.report.ClericQuest {
		want++
	}
	if p.report.ElvenMystics {
		want += 2
	}
	ranks := 491
	if p.report.FighterPaths {
		want += 2
		ranks += 199
	}
	trainable := 159
	if p.report.ElvenPaths {
		want += 2
		ranks += 216
		trainable += 39
	}
	if p.report.DarkFighters {
		want += 2
		ranks += 219
		trainable += 39
	}
	if p.report.BountyHunter {
		want++
		ranks += 275
		if p.report.Warsmith {
			want += 2
			ranks += 23
			if len(p.recipes) > 0 {
				trainable += 8
			}
		}
	}
	if p.report.Warsmith {
		want++
		ranks += 284
		if len(p.recipes) > 0 {
			trainable += 8 // inherited ranks 2–4 and Warsmith ranks 5–9
		}
	}
	if p.report.Artisan {
		want++
		ranks += 87
		if len(p.recipes) > 0 {
			trainable += 3
		}
	}
	if p.report.ShamanScavenger {
		want += 2
		ranks += 86
	}
	if p.report.OrcPaths {
		want += 2
		ranks += 185
	}
	if p.report.DarkMystics {
		want += 2
	}
	if p.report.FighterRanks != ranks || p.report.FighterTrainable != trainable || len(p.kits) != 9 || p.report.Classes != 9 || len(p.classes) != want {
		t.Fatal("starter roster changed")
	}
	prev := len(p.classes[0].training)
	for _, id := range []int32{4, 5} {
		cls := p.classes[id]
		if len(cls.training)-prev != map[int32]int{4: 93, 5: 398}[id] || len(cls.points) != 0 {
			t.Fatal("incomplete tree", id)
		}
		prev = len(cls.training)
		if _, ok := starter(id); ok {
			t.Fatal("promoted starter", id)
		}
	}
	counts := map[int32]int{}
	for _, v := range p.classes[5].training[len(p.classes[0].training):] {
		if v.Def.ID != 0 {
			counts[v.ID]++
		}
	}
	if len(counts) != 6 {
		t.Fatal(counts)
	}
	for id, want := range map[int32]int{147: 51, 153: 4, 217: 45, 232: 52, 318: 1, 322: 6} {
		if counts[id] != want {
			t.Fatal(id, counts[id])
		}
	}
}

func TestKnightMastersAndOwner(t *testing.T) {
	const root = "Script ElfHumanFighterChange1"
	link := func(arg string) string { return `<a action="bypass ` + root + arg + `"></a>` }
	m := fighterMenu{fighterStep: fighterSteps[0], root: link(""), pages: map[string]string{
		"30066-01.htm": link(" 30066-05.htm"), "30066-05.htm": link(" 4"),
		"30066-11.htm": link(" 30066-12.htm"), "30066-12.htm": link(" 19"),
	}}
	g := &Game{}
	g.knightPages = map[string]string{}
	g.fighters = map[int32]fighterMenu{30066: m}
	g.report.ElvenPaths = true
	if g.checkKnightTransfers() == nil {
		t.Fatal("menu without spawn")
	}
	n := &npc{id: 71, data: &npcData{ID: 30066, Type: "Trainer"}}
	g.npcs = cells{point{}: {n}}
	if g.checkKnightTransfers() == nil {
		t.Fatal("wrong master type")
	}
	n.data.Type = "VillageMasterFighter"
	if err := g.checkKnightTransfers(); err != nil {
		t.Fatal(err)
	}
	for name, html := range m.pages {
		delete(m.pages, name)
		if g.checkKnightTransfers() == nil {
			t.Fatal("missing link", name)
		}
		m.pages[name] = html
	}
	s := &play{inside: true, user: "fighter", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &storage.InterludeCharacter{OwnerName: "fighter", ObjectID: 1}}
	s.actor = &participant{id: 2, owner: s.user}
	s.health = 100
	s.master, s.pageSource, s.page = n.id, n, m.root
	if err := s.fighterAction(root); err != nil || s.page != m.root {
		t.Fatal("wrong character", err)
	}
	s.actor.id = 1
	if err := s.fighterAction(root); err != nil || s.page != m.pages["30066-01.htm"] {
		t.Fatal("owner", err)
	}
}

func TestFirstFighterQuestProofs(t *testing.T) {
	for _, tc := range []struct {
		q, parent, proof int32
		start, last      pathEvent
		ready            fighterState
	}{
		{401, 0, 1145, pathEvent{30010, warriorScript + "30010-06.htm", 0}, pathEvent{30010, "Script", 0}, fighterState{stage: 6, items: pathItems{4: 1, 6: 20}}},
		{403, 0, 1190, pathEvent{30379, rogueScript + "30379-06.htm", 0}, pathEvent{30379, "Script", 0}, fighterState{stage: 6, items: pathItems{0: 1, 1: 1, 2: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 1}}},
		{407, 18, 1217, pathEvent{30328, elfScoutScript + "30328-05.htm", 0}, pathEvent{30328, "Script", 0}, fighterState{stage: 8, items: pathItems{8: 1}}},
		{411, 31, 1252, pathEvent{30416, assassinScript + "30416-05.htm", 0}, pathEvent{30416, "Script", 0}, fighterState{stage: 7, items: pathItems{5: 1}}},
		{415, 44, 1615, pathEvent{30587, monkScript + "30587-06.htm", 0}, pathEvent{30501, "Script", 0}, fighterState{stage: 13, items: pathItems{10: 1, 20: 1, 21: 1}}},
		{415, 44, 1615, pathEvent{30587, monkScript + "30587-06.htm", 0}, pathEvent{31979, monkScript + "31979-03.htm", 0}, fighterState{stage: 20, items: pathItems{10: 1}}},
		{417, 53, 1642, pathEvent{30524, scavengerScript + "30524-05.htm", 0}, pathEvent{30316, "Script", 0}, fighterState{stage: 11, items: pathItems{2: 1}}},
		{417, 53, 1642, pathEvent{30524, scavengerScript + "30524-05.htm", 0}, pathEvent{31958, scavengerScript + "31958-02.htm", 0}, fighterState{stage: 12, items: pathItems{15: 1}}},
		{406, 18, 1204, pathEvent{30327, elfKnightScript + "30327-06.htm", 0}, pathEvent{30327, "Script", 0}, fighterState{stage: 6, items: pathItems{1: 1, 4: 1}}},
		{410, 31, 1244, pathEvent{30329, palusScript + "30329-06.htm", 0}, pathEvent{30329, "Script", 0}, fighterState{stage: 6, items: pathItems{6: 1}}},
		{414, 44, 1592, pathEvent{30570, raiderScript + "30570-05.htm", 0}, pathEvent{30501, "Script", 0}, fighterState{stage: 4, items: pathItems{3: 1, 4: 1, 5: 2}}},
		{418, 53, 1635, pathEvent{30527, artisanScript + "30527-06.htm", 0}, pathEvent{30317, artisanScript + "30317-10.htm", 0}, fighterState{stage: 7, items: pathItems{1: 1, 2: 1, 8: 1}}},
	} {
		t.Run(fmt.Sprint(tc.q), func(t *testing.T) {
			var empty fighterState
			if next, _ := empty.advance(tc.q, tc.start, tc.parent, 18); next != empty {
				t.Fatal("early start")
			}
			if next, _ := empty.advance(tc.q, tc.start, tc.parent, 19); next.stage != 1 {
				t.Fatal("start rejected")
			}
			done, _ := tc.ready.advance(tc.q, tc.last, tc.parent, 19)
			first, count := pathRange(tc.q)
			var want fighterState
			want.items[count-1] = 1
			if done != want || questItemIndex(tc.q, first, tc.proof) != int32(count-1) {
				t.Fatal("wrong proof", done)
			}
			for _, event := range []pathEvent{tc.last, tc.start} {
				if repeat, _ := done.advance(tc.q, event, tc.parent, 19); repeat != done {
					t.Fatal("proof replay", repeat)
				}
			}
		})
	}
}

func TestFirstMasterProofPages(t *testing.T) {
	for _, tc := range []struct {
		master, parent, proof        int32
		script, action, low, missing string
	}{
		{30066, 0, 1145, "Script ElfHumanFighterChange1", "1", "30066-21.htm", "30066-24.htm"},
		{30066, 0, 1190, "Script ElfHumanFighterChange1", "7", "30066-29.htm", "30066-32.htm"},
		{30066, 18, 1217, "Script ElfHumanFighterChange1", "22", "30066-37.htm", "30066-40.htm"},
		{30290, 31, 1252, darkScript, "1", "30290-20.html", "30290-21.html"},
		{30500, 44, 1615, orcScript, "47", "30500-15.htm", "30500-17.htm"},
		{30498, 53, 1642, warehouseScript, "54", "30498-08.htm", "30498-11.htm"},
		{30066, 0, 1161, "Script ElfHumanFighterChange1", "4", "30066-25.htm", "30066-28.htm"},
		{30066, 18, 1204, "Script ElfHumanFighterChange1", "19", "30066-33.htm", "30066-36.htm"},
		{30290, 31, 1244, darkScript, "0", "30290-16.html", "30290-17.html"},
		{30500, 44, 1592, orcScript, "45", "30500-11.htm", "30500-13.htm"},
		{30499, 53, 1635, blacksmithScript, "56", "30499-08.htm", "30499-11.htm"},
	} {
		t.Run(fmt.Sprint(tc.proof), func(t *testing.T) {
			curve := &experienceData{Max: 21, ToLevel: make([]int64, 21)}
			base := template{class: tc.parent, curve: curve, mods: &statMods{}, gains: map[int]levelGain{}}
			for i := 2; i <= 20; i++ {
				curve.ToLevel[i] = int64(i)
				base.gains[i] = levelGain{}
			}
			g := &Game{}
			g.classes = roster{tc.parent: base}
			g.report.FighterPaths, g.report.ShamanScavenger = true, true
			g.report.ElvenPaths, g.report.DarkFighters, g.report.OrcPaths, g.report.Artisan = true, true, true, true
			pages := map[string]string{tc.low: "low", tc.missing: "missing"}
			g.fighters = map[int32]fighterMenu{30066: {fighterStep: fighterSteps[0], pages: pages}}
			g.darkMasters = map[int32]map[string]string{30290: pages}
			g.orcMasters = map[int32]map[string]string{30500: pages}
			g.warehouseMasters = map[int32]map[string]string{30498: pages, 30499: pages}
			n := &npc{id: 71, data: &npcData{ID: tc.master, Type: "VillageMasterFighter", pages: map[int]string{0: `<a action="bypass ` + tc.script + `">`}}}
			s := &play{inside: true, user: "fighter", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &character{OwnerName: "fighter", ObjectID: 1, ClassID: tc.parent, Xp: 19}, life: life{actor: &participant{id: 1, owner: "fighter"}}}
			s.health = 100
			s.master, s.pageSource = n.id, n
			cmd := tc.script + " " + tc.action
			click := func(want string) {
				t.Helper()
				s.page = `<a action="bypass -h ` + cmd + `">`
				if err := s.bypass(packet{}.text(cmd)); err != nil || s.page != want || s.selected.ClassID != tc.parent || s.count(8869) != 0 {
					t.Fatal(err, s.page, s.selected.ClassID)
				}
			}
			s.bags = map[int32]bag{1: {{InterludeItem: storage.InterludeItem{ItemID: tc.proof, Quantity: 1, EquippedSlot: -1}}}}
			click("low")
			if s.count(tc.proof) != 1 {
				t.Fatal("proof consumed at level 19")
			}
			if tc.parent == 44 || tc.parent == 53 {
				s.bags[1][0].Quantity = 2
				click("low")
				if s.count(tc.proof) != 2 {
					t.Fatal("proof consumed early")
				}
			}
			s.selected.Xp = 20
			s.bags[1] = nil
			click("missing")

			// Replay a stale master link after loading the promoted class.
			next := map[int32]int32{1145: 1, 1161: 4, 1190: 7, 1204: 19, 1217: 22, 1244: 32, 1252: 35, 1592: 45, 1615: 47, 1635: 56, 1642: 54}[tc.proof]
			s.selected.ClassID = next
			s.bags[1] = bag{{InterludeItem: storage.InterludeItem{ItemID: tc.proof, Quantity: 1, EquippedSlot: -1}}}
			s.page = `<a action="bypass -h ` + cmd + `">`
			if err := s.bypass(packet{}.text(cmd)); err != nil || next == 0 || s.selected.ClassID != next || s.count(tc.proof) != 1 || s.count(8869) != 0 {
				t.Fatal("replayed promotion", err, s.selected.ClassID)
			}
		})
	}
}
