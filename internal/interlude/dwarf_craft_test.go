package interlude

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"

	"l2solo/internal/storage"
)

func TestDwarfCraftWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_CRAFT")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.recipes) != 736 || p.scrolls[5008] != 138 {
		t.Fatal("dwarf catalog")
	}
	checkRecipeExpansion(t, p)
	if !p.report.Warsmith {
		t.Fatal("rebuild private JSON pack with Warsmith dialogs")
	}
	for _, tc := range []struct{ class, rank, recipe, chance, output, mp int32 }{
		{56, 4, 0, 0, 0, 0},
		{57, 7, 525, 60, 5308, 192}, {57, 7, 526, 100, 5308, 192},
		{57, 9, 774, 60, 7575, 225}, {57, 9, 775, 100, 7575, 225},
	} {
		t.Run(fmt.Sprint(tc.recipe), func(t *testing.T) {
			ctx, _, db, c := quest404Database(t)
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			exec := func(sql string, args ...any) {
				t.Helper()
				_, e := db.ExecContext(ctx, sql, append([]any{c.id}, args...)...)
				must(e)
			}
			exec("UPDATE interlude_characters SET class_id=$2,xp=$3,sp=3000000 WHERE object_id=$1", 56, p.experience.ToLevel[39])
			var s *play
			sink := &packetSink{}
			login := func() {
				if s != nil {
					s.leave()
				}
				s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: sink}, visible: map[int32]*npc{}}
				t.Cleanup(s.leave)
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if !s.inside {
					t.Fatal("login")
				}
			}
			login()
			train := func(target int32) {
				t.Helper()
				var teacher *npc
				for _, group := range p.npcs {
					for _, n := range group {
						if slices.Contains(p.teachers[n.data.ID], s.selected.ClassID) && n.data.Type == "Trainer" && hasBypass(n.data.pages[0], "npc_%objectId%_SkillList") {
							teacher = n
							break
						}
					}
					if teacher != nil {
						break
					}
				}
				if teacher == nil {
					t.Fatal("no teacher", s.selected.ClassID)
				}
				visitQuestNPC(t, s, teacher.data.ID)
				must(s.process(ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_SkillList", s.target))))
				for rank := s.craftRank() + 1; rank <= target; rank++ {
					must(s.process(ctx, packet{0x6c}.ints(172, rank, 0)))
					if s.craftRank() != rank {
						t.Fatal("rank", rank, s.craftRank(), s.trainer, teacher.data.ID)
					}
				}
			}
			train(4)
			insert := func(id, count int32) {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", id, count)
			}
			if tc.class == 57 {
				click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
				change := func(id int32, want int) {
					t.Helper()
					visitQuestNPC(t, s, id)
					click(warsmithScript)
					click(warsmithScript + " 30512-03.htm")
					click(warsmithScript + " 57")
					if s.page != p.warsmith[want] {
						t.Fatalf("master %d expected page %d, got %.100s", id, want, s.page)
					}
				}
				for _, id := range warsmithPath.masters {
					change(id, 10)
				}
				for _, id := range warsmithPath.proofs {
					insert(id, 1)
				}
				must(s.loadBags(ctx))
				change(30512, 9)
				exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[40])
				login()
				visitQuestNPC(t, s, 30512)
				click(warsmithScript + " 57")
				if s.selected.ClassID != 56 {
					t.Fatal("skipped dialog")
				}
				exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=2867")
				if !errors.Is(s.promoteFighter(warsmithPath), errRefused) {
					t.Fatal("stale proof accepted")
				}
				login()
				if s.selected.ClassID != 56 || s.count(3119) != 1 || s.count(3238) != 1 || s.count(8870) != 0 {
					t.Fatal("partial transfer")
				}
				change(30512, 12)
				insert(2867, 1)
				must(s.loadBags(ctx))
				change(30512, 11)
				click(warsmithScript + " 57")
				login()
				change(30512, 8)
				if s.craftRank() != 4 || s.selected.ClassID != 57 || s.count(8870) != 15 || s.count(3119)+s.count(3238)+s.count(2867) != 0 {
					t.Fatal("transfer or replay")
				}
			}
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[70])
			login()
			if tc.class == 57 {
				train(tc.rank)
			}
			login()
			if s.craftRank() != tc.rank {
				t.Fatal("skill relog")
			}
			use := func(id int32) { must(s.process(ctx, packet{0x14}.ints(s.findItem(id).ObjectID, 0))) }
			if tc.class == 56 {
				insert(7580, 1)
				must(s.loadBags(ctx))
				use(7580)
				if s.count(7580) != 1 {
					t.Fatal("rank bypass")
				}
				return
			}
			r := p.recipes[tc.recipe]
			if r.Level != tc.rank || int32(r.Chance) != tc.chance || r.Output.ID != tc.output || r.Cost.MP != tc.mp || int32(s.base().mp) < tc.mp {
				t.Fatal(r)
			}
			insert(r.Scroll, 2)
			must(s.loadBags(ctx))
			use(r.Scroll)
			use(r.Scroll)
			if s.count(r.Scroll) != 1 {
				t.Fatal("double registration")
			}
			login()
			request := func() { sink.buf.Reset(); must(s.process(ctx, packet{0xaf}.ints(r.ID))) }
			fill := func() {
				for _, m := range r.Materials {
					if m.ID == r.Scroll && s.count(r.Scroll) == 1 {
						continue
					}
					if m.Count > 1 {
						insert(m.ID, m.Count-1)
						insert(m.ID, 1)
					} else {
						insert(m.ID, 1)
					}
				}
				must(s.loadBags(ctx))
			}
			fill()
			s.mp = r.Cost.MP - 1
			request()
			if s.count(r.Scroll) != 1 || s.mp != r.Cost.MP-1 {
				t.Fatal("low mana")
			}
			// A stale DB rank or a missing last ingredient must not consume
			// an earlier stack, MP or the recipe material.
			s.mp = 2 * r.Cost.MP
			exec("UPDATE interlude_training SET skill_level=1 WHERE character_id=$1 AND skill_id=172")
			request()
			exec("UPDATE interlude_training SET skill_level=$2 WHERE character_id=$1 AND skill_id=172", tc.rank)
			if s.mp != 2*r.Cost.MP {
				t.Fatal("stale rank")
			}
			last := r.Materials[len(r.Materials)-1]
			exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", last.ID)
			request()
			must(s.loadBags(ctx))
			if s.count(r.Scroll) != 1 || s.mp != 2*r.Cost.MP {
				t.Fatal("partial payment")
			}
			insert(last.ID, last.Count)
			must(s.loadBags(ctx))
			rolls := []int{60, 59}
			if tc.chance == 100 {
				rolls = []int{99}
			}
			for _, roll := range rolls {
				if roll == 59 {
					fill()
				}
				s.mp = 2 * r.Cost.MP
				s.pathDraw = func(int) int { return roll }
				request()
				if s.mp != r.Cost.MP {
					t.Fatal("mana", s.mp, r.Cost.MP)
				}
				for _, m := range r.Materials {
					if s.count(m.ID) != 0 {
						t.Fatal("material", m.ID)
					}
				}
				want := int32(0)
				if roll < int(tc.chance) {
					want = 1
				}
				data := sink.buf.Bytes()
				if len(data) < 23 || data[len(data)-21] != 0xd7 || int32(le.Uint32(data[len(data)-4:])) != want || s.count(r.Output.ID) != want {
					t.Fatal("result", roll, s.count(r.Output.ID))
				}
				request()
				if s.mp != r.Cost.MP {
					t.Fatal("repeated charge")
				}
				login()
				var total int
				must(db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, r.Output.ID).Scan(&total))
				if int32(total) != want {
					t.Fatal("repeated result", total)
				}
			}
			// Another fully funded request pays again, even for the same recipe.
			fill()
			s.mp = tc.mp
			s.pathDraw = func(int) int { return 0 }
			request()
			request()
			if s.mp != 0 {
				t.Fatal("exact MP payment")
			}
			login()
			var copies int
			must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE character_id=$1 AND item_id=$2 AND quantity=1", c.id, tc.output).Scan(&copies))
			if copies != 2 {
				t.Fatal("expected two separately paid items", copies)
			}

			if tc.recipe != 775 {
				return
			}
			// Reuse the fully trained Warsmith to check every scroll and product.
			must(s.process(ctx, packet{0xad}.ints(tc.recipe)))
			failedRolls := 0
			for _, id := range slices.Sorted(maps.Keys(p.recipes)) {
				recipe := p.recipes[id]
				exec("DELETE FROM interlude_items WHERE character_id=$1 AND equipped_slot=-1")
				insert(recipe.Scroll, 1)
				must(s.loadBags(ctx))
				use(recipe.Scroll)
				if s.count(recipe.Scroll) != 0 {
					t.Fatal("failed to register", id)
				}
				attempt := func(roll int, want int32) {
					t.Helper()
					s.pathDraw = func(int) int { return roll }
					for _, m := range recipe.Materials {
						insert(m.ID, m.Count)
					}
					must(s.loadBags(ctx))
					s.mp = int32(s.base().mp)
					sink.buf.Reset()
					must(s.process(ctx, packet{0xaf}.ints(id)))
					if s.mp != int32(s.base().mp)-recipe.Cost.MP || s.count(recipe.Output.ID) != want {
						t.Fatal("craft", id, recipe.Output, s.count(recipe.Output.ID), s.mp)
					}
					for _, m := range recipe.Materials {
						if s.count(m.ID) != 0 {
							t.Fatal("leftover", id, m.ID)
						}
					}
				}
				if recipe.Chance < 100 {
					attempt(int(recipe.Chance), 0)
					failedRolls++
				}
				attempt(int(recipe.Chance)-1, recipe.Output.Count)
				must(s.process(ctx, packet{0xad}.ints(id)))
			}
			if failedRolls != 176 {
				t.Fatal("chance recipe count", failedRolls)
			}
			t.Log("verified dwarf recipes", len(p.recipes), "failed attempts", failedRolls)
		})
	}
}

func checkRecipeExpansion(t *testing.T, p gamePack) {
	t.Helper()
	s := play{game: &Game{gamePack: p}}
	for _, class := range []int32{53, 54, 55, 56, 57} {
		cls, ok := p.classes[class]
		if !ok {
			continue
		}
		s.selected = &character{ClassID: class}
		seen := map[int32]bool{}
		for _, v := range s.lessons(cls, nil) {
			if v.ID != 1368 {
				continue
			}
			if !recipeExpansion(v) || seen[v.Level] {
				t.Fatal("expansion", class, v.Level)
			}
			seen[v.Level] = true
			cls.training = []skillLearn{v}
			offered := func(level, known int32) bool {
				cls.level = level
				return len(s.lessons(cls, map[int32]int32{1368: known})) == 1
			}
			if !offered(v.Required, v.Level-1) || offered(v.Required-1, v.Level-1) || offered(v.Required, v.Level) || v.Level > 1 && offered(v.Required, v.Level-2) {
				t.Fatal("rank", class, v.Level)
			}
			s.learned = []skillDefinition{{ID: 172, DisplayLevel: 1}, v.Def}
			if got := s.craftLimit(); got != 50+6*int(v.Level) {
				t.Fatal("limit", got)
			}
			cls.training[0].Books = slices.Clone(v.Books)
			cls.training[0].Books[0].Count--
			if offered(v.Required, v.Level-1) {
				t.Fatal("wrong proof price")
			}
			cls.training[0] = v
			cls.class = 11
			if offered(v.Required, v.Level-1) {
				t.Fatal("non-dwarf")
			}
			cls.class = class
		}
		if len(seen) != 8 {
			t.Fatal("missing expansion ranks", class, seen)
		}
	}
}
