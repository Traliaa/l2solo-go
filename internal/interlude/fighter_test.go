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
