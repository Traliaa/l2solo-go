package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"os"
	"slices"
	"testing"
	"time"
)

func TestStarterProgression(t *testing.T) {
	if os.Getenv("TEST_QUEST404_DB") == "" || os.Getenv("TEST_CT0_0127") == "" {
		t.Skip("requires disposable PostgreSQL and CT0 pack")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	if err != nil {
		t.Fatal(err)
	}
	var hunt [21]*npc
	var counts [21]int
	var teachers []*npc
	population := map[int32]int{}
	for _, group := range p.npcs {
		for _, n := range group {
			population[n.data.ID]++
			if n.monster() && n.data.Level <= 20 {
				if _, ok := huntApproach(p.geo, n); ok {
					counts[n.data.Level]++
					if n.data.Reward.XP > 0 && hunt[n.data.Level] == nil {
						hunt[n.data.Level] = n
					}
				}
			}
			if len(p.teachers[n.data.ID]) > 0 {
				teachers = append(teachers, n)
			}
		}
	}
	if p.report.ElvenPaths {
		for id, want := range map[int32]int{20782: 10, 20053: 13, 27031: 2, 30426: 1, 20042: 54, 20038: 81, 20043: 94} {
			if population[id] != want {
				t.Fatal("overlapping quest spawns", id, population[id])
			}
		}
	}
	if p.report.ElvenMystics {
		for id, want := range map[int32]int{20466: 52, 20019: 42, 20047: 11} {
			if population[id] != want {
				t.Fatal("overlapping mage spawns", id, population[id])
			}
		}
	}
	if p.report.DarkFighters {
		for id, want := range map[int32]int{20049: 22, 20369: 31, 27036: 1, 20038: 81, 20043: 94} {
			if population[id] != want {
				t.Fatal("overlapping dark fighter spawns", id, population[id])
			}
		}
	}
	if p.report.Artisan {
		for id, want := range map[int32]int{20389: 17, 20390: 16} {
			if population[id] != want {
				t.Fatal("artisan population", id, population[id])
			}
		}
	}
	if p.report.ShamanScavenger {
		for id, want := range map[int32]int{20335: 6, 20403: 26, 20508: 32, 20777: 20, 27319: 5} {
			if population[id] != want {
				t.Fatal("shaman/scavenger population", id, population[id])
			}
		}
	}
	if p.report.OrcPaths {
		for id, want := range map[int32]int{20014: 16, 20017: 33, 20024: 9, 20320: 49, 20415: 5, 20476: 55, 20478: 48, 20479: 74, 21118: 47, 27054: 10, 27320: 2} {
			if population[id] != want {
				t.Fatal("orc population", id, population[id])
			}
		}
	}
	if p.report.DarkMystics {
		for id, want := range map[int32]int{20045: 45, 20015: 24, 20022: 7, 20517: 14, 20518: 6, 20776: 17, 20457: 36, 20458: 14, 20514: 19, 20515: 25} {
			if population[id] != want {
				t.Fatal("overlapping dark mystic spawns", id, population[id])
			}
		}
	}
	t.Log("accessible by level", counts)
	for _, base := range starters {
		t.Run(fmt.Sprint(base.class), func(t *testing.T) {
			ctx, _, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(sql string, args ...any) {
				t.Helper()
				_, e := db.ExecContext(ctx, sql, append([]any{c.id}, args...)...)
				must(e)
			}
			exec("UPDATE interlude_characters SET class_id=$2,sp=1000000 WHERE object_id=$1", base.class)
			q := storage.New(db)
			var s *play
			login := func() {
				if s != nil {
					s.leave()
				}
				rows, e := q.InterludeCharacters(ctx, c.owner)
				must(e)
				s = &play{ctx: ctx, user: c.owner, game: &Game{db: db, q: q, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
				must(s.loadBags(ctx))
				s.enter()
				must(s.resumeTraining(ctx))

			}
			login()
			defer func() { s.leave() }()
			var n *npc
			for _, a := range teachers {
				if slices.Contains(p.teachers[a.data.ID], base.class) && a.data.pages[0] != "" {
					s.visible = map[int32]*npc{a.id: a}
					s.target = a.id
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					must(s.talk(a, 0))
					must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_SkillList", a.id))))
					if s.trainer == a.id {
						n = a
						break
					}
				}
			}
			if n == nil {
				t.Fatal("no teacher")
			}
			tree := p.classes[base.class]
			for _, v := range tree.training {
				if v.Required <= 20 {
					for _, b := range v.Books {
						if _, ok := p.defs[b.ID]; !ok {
							t.Fatal("missing book", v.ID, b.ID)
						}
					}
				}
			}
			total := 0
			for level := 1; level <= 20; level++ {

				login()
				if s.base().level != int32(level) {
					t.Fatal("level", level)
				}
				s.visible = map[int32]*npc{n.id: n}
				s.target = n.id
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
				must(s.trainingMenu(n))
				for len(s.available()) > 0 {
					v := s.available()[0]
					if v.Required > int32(level) || v.Cost <= 0 && v.ID != 1368 {
						t.Fatal("invalid rank", v.ID, v.Level)
					}
					for _, b := range v.Books {
						before := s.selected.Sp
						must(s.learn(packet{0x6c}.ints(v.ID, v.Level, 0)))
						if s.selected.Sp != before || len(s.available()) == 0 || s.available()[0].ID != v.ID {
							t.Fatal("missing book accepted")
						}
						exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", b.ID, b.Count)
						must(s.loadBags(ctx))
					}
					before := s.selected.Sp
					must(s.learn(packet{0x6c}.ints(v.ID, v.Level, 0)))
					if before-s.selected.Sp != v.Cost {
						t.Fatal("rank cost", v.ID, v.Level)
					}
					total++
					if total > 100 {
						t.Fatal("repeated rank")
					}
				}
				if hunt[level] == nil {
					t.Fatal("missing hunting target", level)
				}
				if level == 20 {
					break
				}
				target := hunt[level]
				pos, _ := huntApproach(p.geo, target)
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
				s.actor.here.Store(&presence{pos, int32(level)})
				for hits := 0; s.base().level == int32(level); hits++ {
					if hits > 10000 {
						t.Fatal("no level up", level)
					}
					mob := &npc{data: target.data, id: target.id, point: target.point, hp: target.maxHP, maxHP: target.maxHP, respawn: target.respawn}
					must(s.land(mob, time.Now(), mob.maxHP))
					gain := s.actor.progress.Load()
					if gain == nil || gain.Xp <= s.selected.Xp {
						t.Fatal("no XP", level, target.data.ID)
					}
					s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
				}
			}
			login()
			expected := map[int32]int{0: 36, 10: 36, 18: 40, 25: 34, 31: 40, 38: 36, 44: 28, 49: 28, 53: 14}
			if len(s.available()) != 0 || total != expected[base.class] {
				t.Fatal("relogin")
			}
			if base.class == 53 {
				if s.craftLimit() != 62 || len(p.recipes) != 33 {
					t.Fatal("dwarf book", s.craftLimit(), len(p.recipes))
				}
				insert := func(id, count int32) {
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", id, count)
					must(s.loadBags(ctx))
				}
				// One claim for the registered spoiler, including repeated Sweep.
				now := time.Now()
				corpse := &npc{data: &npcData{Level: 20, Spoil: []dropEntry{{ID: 1864, Min: 4, Max: 4, Chance: 100}}}, revive: now.Add(time.Minute)}
				corpse.spoil = &spoilClaim{owner: c.id + 1}
				corpse.rollSpoil(20, func() float64 { return 0 }, func(int32) int32 { return 0 })
				must(s.sweep(corpse, now))
				if s.count(1864) != 0 {
					t.Fatal("foreign sweep")
				}
				corpse.spoil.owner = c.id
				must(s.sweep(corpse, now))
				must(s.sweep(corpse, now))
				if s.count(1864) != 4 {
					t.Fatal("sweep", s.count(1864))
				}
				insert(1666, 2)
				use := func() { must(s.changeGear(ctx, packet{0x14}.ints(s.findItem(1666).ObjectID, 0))) }
				use()
				use()
				if s.count(1666) != 1 {
					t.Fatal("duplicate registration")
				}
				login()
				request := func(op byte, id int32) { must(s.recipeRequest(packet{op}.ints(id))) }
				request(0xac, 0)
				request(0xae, 1)

				mp := s.mp
				request(0xaf, 1)
				must(s.loadBags(ctx))
				if s.count(1864) != 4 || s.mp != mp {
					t.Fatal("missing second ingredient: partial spend")
				}
				insert(1869, 2)
				s.mp = 29
				request(0xaf, 1)
				if s.count(1864) != 4 || s.mp != 29 {
					t.Fatal("low mana")
				}
				s.mp = mp
				request(0xaf, 1)
				request(0xaf, 1)
				if s.mp != mp-30 || s.count(1864)+s.count(1869) != 0 || s.count(17) != 500 {
					t.Fatal("craft", mp, s.mp, s.count(17))
				}
				request(0xad, 1)
				login()
				insert(1864, 4)
				insert(1869, 2)
				request(0xaf, 1)
				if s.count(17) != 500 || s.count(1864) != 4 {
					t.Fatal("unregistered recipe")
				}
			} else if s.craftLimit() != 0 {
				t.Fatal("wrong class")
			}
			t.Log("trained", total, "ranks", len(s.learned), "skills")
		})
	}
}
