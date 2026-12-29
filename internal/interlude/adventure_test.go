package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestAdventureConditions(t *testing.T) {
	for mask := int32(0); mask < 16; mask++ {
		want := int32(2)
		if mask == 15 {
			want = 3
		}
		if adventureCondition(3|mask<<2) != want {
			t.Fatal(mask)
		}
	}
	for _, v := range []int32{-1, 0, 4, 62, 64, 99, 101} {
		if adventureCondition(v) != 0 {
			t.Fatal(v)
		}
	}
}

func TestAdventureWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_421")
	if root == "" {
		t.Skip("requires private 421 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.BigAdventure || len(p.wing.adventure) != 25 {
		t.Fatal(err)
	}
	for i := int32(0); i < 3; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			ctx, _, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
			flute := 3500 + i
			var control int32
			must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1) RETURNING object_id", c.id, flute).Scan(&control))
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
			talk := func(id int32) { t.Helper(); visitQuestNPC(t, s, id); click("Script") }
			page := func(id, n int32) {
				t.Helper()
				if s.page != p.wing.adventure[wolfFile(id, n)] {
					t.Fatal("expected", id, n, s.journal[421], s.page)
				}
			}
			answer := func(id, n int32) { t.Helper(); click(adventureScript + wolfFile(id, n)) }
			use := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x14}.ints(s.itemObject(id), 0))) }
			action := func(id int32) { t.Helper(); must(s.process(ctx, packet{0x45}.ints(id, 0).bytes(0))) }
			login()
			talk(30610)
			page(30610, 1)
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[45])
			login()
			talk(30610)
			page(30610, 3)
			use(flute)
			if s.pet.level != 35 {
				t.Fatal(s.pet.level)
			}
			xp55 := p.petFor(flute).levels[55]["exp"]
			exec("INSERT INTO interlude_dragons(control_id,xp) VALUES($1,$2)", control, xp55-1)
			login()
			use(flute)
			if s.pet.level != 54 {
				t.Fatal(s.pet.level)
			}
			// An ordinary kill must cross the actual table threshold.
			mob := visitQuestNPC(t, s, 20580)
			mob.mu.Lock()
			mob.hp = 1
			mob.mu.Unlock()
			s.target = mob.id
			s.pet.pos = position(s.selected)
			s.pathDraw = func(int) int { return 0 }
			action(16)
			mob.health(time.Now().Add(time.Hour), 0)
			login()
			use(flute)
			if s.pet.level != 55 {
				t.Fatal("level", s.pet.level)
			}
			before := s.pet.xp
			talk(30610)
			page(30610, 4)
			answer(30610, 6)
			page(30610, 5)
			talk(30747)
			page(30747, 1)
			answer(30747, 2)
			page(30747, 4)
			action(19)
			answer(30747, 5)
			page(30747, 6)
			use(flute)
			talk(30747)
			page(30747, 4)
			answer(30747, 5)
			page(30747, 5)
			must(s.process(ctx, packet{0x64}.ints(421)))
			if s.count(fairyLeaf) != 0 || s.itemObject(flute) != control {
				t.Fatal("abort")
			}
			talk(30610)
			answer(30610, 6)
			talk(30747)
			answer(30747, 2)
			answer(30747, 5)
			answer(30747, 5)
			if s.count(fairyLeaf) != 4 {
				t.Fatal("duplicate")
			}
			for j, id := range []int32{27188, 27185, 27187, 27186} {
				login()
				use(flute)
				tree := visitQuestNPC(t, s, id)
				s.target = tree.id
				s.pet.pos = position(s.selected)
				must(s.land(tree, time.Now(), 1))
				s.pathDraw = func(n int) int {
					if n == 100 {
						return 1
					}
					return 0
				}
				action(16)
				if s.count(fairyLeaf) != int32(4-j) {
					t.Fatal("wrong roll")
				}
				s.pathDraw = func(int) int { return 0 }
				must(s.dragonTick(s.dragonReady))
				must(s.dragonTick(s.dragonReady))
				if s.count(fairyLeaf) != int32(3-j) {
					t.Fatal("leaf", j, s.journal[421], tree.hp, s.dragonTarget != nil)
				}
				action(17)
				if j == 3 {
					now := time.Now()
					must(s.land(tree, now, tree.maxHP))
					if len(p.wing.guards[tree]) != 3 || len(s.game.spirits.snapshot(now)) != 20 || len(s.game.spirits.snapshot(now.Add(5*time.Minute))) != 0 {
						t.Fatal("guardian wave")
					}
					tree.health(now.Add(time.Hour), 0)
				}
			}
			login()
			if p.gludio != nil {
				if s.petControl != control || s.pet.level != 55 {
					t.Fatal("wrong hatchling after reconnect")
				}
				action(19)
			}
			talk(30747)
			page(30747, 12)
			use(flute)
			talk(30747)
			page(30747, 13)
			talk(30747)
			page(30747, 15)
			action(19)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,3500,1)", c.id)
			talk(30747)
			page(30747, 17)
			// Another flute of the same kind at the same level is still a different object.
			exec("UPDATE interlude_items SET item_id=4422 WHERE object_id=$1", control)
			exec("UPDATE interlude_items SET item_id=$2 WHERE character_id=$1 AND item_id=3500", c.id, flute)
			exec("INSERT INTO interlude_dragons(control_id,xp) SELECT object_id,$3 FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, flute, before)
			talk(30747)
			page(30747, 18)
			exec("UPDATE interlude_items SET item_id=3500 WHERE character_id=$1 AND item_id=$2", c.id, flute)
			exec("UPDATE interlude_items SET item_id=$2 WHERE object_id=$1", control, flute)
			exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=3500 AND object_id<>$2", c.id, control)
			login()
			// Refuse the new control item after the old one has been deleted.
			exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT test_strider CHECK (item_id <> %d)", flute+922))
			visitQuestNPC(t, s, 30747)
			if err := s.process(ctx, packet{0x21}.text("Script")); err == nil {
				t.Fatal("expected reward failure")
			}
			exec("ALTER TABLE interlude_items DROP CONSTRAINT test_strider")
			login()
			if s.itemObject(flute) != control || s.journal[421] != 100 {
				t.Fatal("lost original on rollback")
			}
			talk(30747)
			page(30747, 16)
			click("Script")
			login()
			use(flute + 922)
			if s.journal[421] != 0 || s.count(flute) != 0 || s.count(flute+922) != 1 || s.pet.level != 55 || s.pet.xp != before || s.pet.template.npc.ID != 12526+i {
				t.Fatal("evolution", s.pet, s.journal[421])
			}
		})
	}
}

func TestAdventureSharedDamage(t *testing.T) {
	a := &participant{id: 1}
	a.here.Store(&presence{level: 55})
	n := &npc{data: &npcData{Level: 55}}
	n.data.Reward.XP = 1000
	n.data.Reward.SP = 100
	n.damage = map[*participant]int64{a: 100}
	n.dragonHits = map[*participant]map[int32]dragonHit{a: {1: {control: 1, damage: 20, cap: 10000, level: 55}, 2: {control: 2, damage: 50, cap: 10000, level: 55}}}
	shares, _ := n.split()
	if len(shares) != 1 || shares[0].xp != 300 || shares[0].sp != 30 || len(shares[0].dragons) != 2 {
		t.Fatal(shares)
	}
	for _, h := range shares[0].dragons {
		if h.gain != 10*h.damage {
			t.Fatal(h)
		}
	}
}
