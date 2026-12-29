package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestRepentBounds(t *testing.T) {
	for level, route := range map[int32]int32{1: 0, 20: 0, 21: 1, 30: 1, 31: 2, 40: 2, 41: 3, 79: 3} {
		p := penanceState{}
		if p.judge("Start", level, false, false, 0) != 0 {
			t.Fatal("no PK")
		}
		p.pk = 1
		if p.judge("Start", level, false, false, 0) != 3+route || p.stage != 2+route {
			t.Fatal(level, p)
		}
	}
	for roll := int32(0); roll < 10; roll++ {
		p := penanceState{pk: 11, control: true, stage: 16}
		if p.judge("Pk", 45, false, false, roll) != 0 || p.judge("Pk", 45, true, true, roll) != 16 || p.pk != 11 {
			t.Fatal("premature")
		}
		if p.judge("Pk", 45, true, false, roll) != 14 || p.pk != 10-roll || !p.spent || p.control {
			t.Fatal(roll, p)
		}
		if p.judge("Pk", 45, true, false, roll) != 0 {
			t.Fatal("replay")
		}
	}
}

func TestRepentWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_422")
	if root == "" {
		t.Skip("requires private 422 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.RepentYourSins || len(p.repent.pages) != 39 {
		t.Fatal(err)
	}
	sources := map[int32]bool{}
	for _, n := range p.mobiles {
		for _, group := range n.data.Groups {
			for _, d := range group.Items {
				sources[d.ID] = true
			}
		}
		for _, d := range n.data.Spoil {
			sources[d.ID] = true
		}
	}
	for _, row := range p.repent.forge {
		sources[row.Outputs[0].ID] = true
	}
	if os.Getenv("CT0_STARTER_ZONES") == "1" {
		for _, row := range p.repent.forge {
			for _, v := range row.Inputs {
				if !sources[v.ID] {
					t.Errorf("missing material %d", v.ID)
				}
			}
		}
	}
	for i, r := range repentRoutes {
		t.Run(fmt.Sprint(r.mob), func(t *testing.T) {
			ctx, _, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
			level := []int32{20, 21, 40, 41}[i]
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
			var s *play
			login := func() {
				t.Helper()
				if s != nil {
					s.leave()
				}
				s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				t.Cleanup(s.leave)
				if !s.inside {
					t.Fatal("login")
				}
			}
			click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
			answer := func(cmd string) { t.Helper(); click(repentScript + cmd) }
			talk := func(id int32) { t.Helper(); visitQuestNPC(t, s, id); click("Script") }
			page := func(id, n int32) {
				t.Helper()
				if s.page != p.repent.pages[wolfFile(id, n)] {
					t.Fatal("expected", id, n, s.journal[422], s.page)
				}
			}
			summon := func() {
				t.Helper()
				must(s.process(ctx, packet{0x14}.ints(s.itemObject(manacles), 0)))
				if !s.sinEater() {
					t.Fatal("summon")
				}
			}
			action := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x45}.ints(id, 0).bytes(0))) }
			kill := func(id int32) {
				t.Helper()
				mob := visitQuestNPC(t, s, id)
				must(s.land(mob, time.Now(), mob.maxHP))
				mob.health(time.Now().Add(time.Hour), 0)
			}
			login()
			talk(blackJudge)
			page(blackJudge, 1)
			answer("Start")
			if s.journal[422] != 0 {
				t.Fatal("unauthorized")
			}
			exec("UPDATE interlude_characters SET pk_kills=11 WHERE object_id=$1", c.id)
			login()
			talk(blackJudge)
			page(blackJudge, 2)
			answer("Start")
			page(blackJudge, int32(3+i))
			talk(r.contact)
			page(r.contact, 1)
			talk(r.contact)
			page(r.contact, 2)
			for range r.limit + 1 {
				kill(r.mob)
			}
			login()
			if s.count(int32(4326+i)) != r.limit {
				t.Fatal("trophies")
			}
			talk(r.contact)
			page(r.contact, 3)
			talk(blackJudge)
			page(blackJudge, 8)
			talk(blackJudge)
			page(blackJudge, 9)
			for id, n := range repentMaterials {
				if id == 1892 {
					continue
				}
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,$2,1),($1,$2,$3)", c.id, id, n)
			}
			login()
			talk(30300)
			page(30300, 2)
			exec("UPDATE interlude_items SET quantity=1000000 WHERE character_id=$1 AND item_id=57", c.id)
			for id, n := range map[int32]int32{2147: 1, 1886: 1, 1887: 5, 1876: 10} {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,$2,$3)", c.id, id, n)
			}
			login()
			smith := visitQuestNPC(t, s, 30300)
			prefix := fmt.Sprintf("npc_%d_", smith.id)
			click(prefix + "Link common/crafting_01.htm")
			click(prefix + "multisell 1004")
			for entry, row := range p.repent.forge {
				if row.Outputs[0].ID == 1892 {
					must(s.process(ctx, packet{0xa7}.ints(1004, entry, 2)))
					if s.count(2147) != 1 {
						t.Fatal("overspend")
					}
					must(s.process(ctx, packet{0xa7}.ints(1004, entry, 1)))
				}
			}
			if s.count(1892) != 1 || s.count(2147) != 0 || s.count(57) != 936000 {
				t.Fatal("forge", s.smith, s.page)
			}
			login()
			talk(30300)
			page(30300, 1)
			for id := range repentMaterials {
				if id != 1892 && s.count(id) != 1 {
					t.Fatal("stack", id)
				}
			}
			talk(blackJudge)
			page(blackJudge, 10)
			answer("30981-11.htm")
			page(blackJudge, 11)
			answer("30981-11.htm")
			login()
			if s.count(manacles) != 1 || s.count(4330) != 0 || s.count(4331) != 0 || s.journal[422] != 16 {
				t.Fatal("manacles")
			}
			summon()
			if s.pet.level != s.base().level || s.pet.template.npc.ID != 12564 {
				t.Fatal(s.pet.level)
			}
			initial := s.pet.level
			action(16)
			if s.dragonTarget != nil {
				t.Fatal("passive")
			}
			talk(blackJudge)
			page(blackJudge, 12)
			answer("Pk")
			if s.selected.PkKills != 11 {
				t.Fatal("early")
			}
			ownerXP, ownerSP := s.selected.Xp, s.selected.Sp
			ctrl := s.petControl
			exec("UPDATE interlude_sin_eaters SET xp=$2 WHERE control_id=$1", ctrl, p.repent.pet.levels[initial]["next"]-1)
			kill(r.mob)
			must(s.sinTick())
			if s.pet.level != initial+1 {
				t.Fatal("level", s.pet.level, s.pet.xp)
			}
			login()
			if s.selected.Xp != ownerXP || s.selected.Sp != ownerSP {
				t.Fatal("owner gained", s.selected.Xp-ownerXP, s.selected.Sp-ownerSP)
			}
			summon()
			talk(blackJudge)
			page(blackJudge, 13)
			answer("Pk")
			page(blackJudge, 16)
			action(19)
			s.pathDraw = func(int) int { return 9 }
			answer("Pk")
			page(blackJudge, 14)
			answer("Pk")
			if s.selected.PkKills != 1 || s.count(spentManacles) != 1 || s.count(manacles) != 0 {
				t.Fatal("partial")
			}
			answer("30981-17.htm")
			page(blackJudge, 17)
			answer("30981-19.htm")
			page(blackJudge, 19)
			answer("30981-11.htm")
			page(blackJudge, 11)
			summon()
			if s.petControl == ctrl || s.pet.level != initial {
				t.Fatal("repeat")
			}
			tx, e := db.BeginTx(ctx, nil)
			must(e)
			_, e = storage.New(tx).GrantExperience(s.questContext(ctx), storage.AwardInterludeParams{ObjectID: c.id, OwnerName: c.owner, GainXp: int64(p.repent.pet.levels[initial]["next"]) - s.pet.xp, GainSp: 12})
			must(e)
			must(tx.Commit())
			action(19)
			talk(blackJudge)
			page(blackJudge, 13)
			s.pathDraw = func(int) int { return 0 }
			answer("Pk")
			page(blackJudge, 15)
			login()
			if s.journal[422] != 0 || s.selected.PkKills != 0 || s.count(spentManacles) != 1 || s.selected.Sp != ownerSP {
				t.Fatal("finish")
			}
			exec("UPDATE interlude_characters SET pk_kills=1 WHERE object_id=$1", c.id)
			login()
			talk(blackJudge)
			page(blackJudge, 18)
			answer("30981-19.htm")
			answer("30981-11.htm")
			summon()
			must(s.process(ctx, packet{0x64}.ints(422)))
			if s.pet.id != 0 || s.count(manacles) != 0 || s.journal[422] != 0 || s.selected.PkKills != 1 {
				t.Fatal("cancel")
			}
		})
	}
}
