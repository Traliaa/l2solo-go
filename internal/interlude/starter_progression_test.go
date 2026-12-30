package interlude

import (
	"bytes"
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
	var fisher *npc
	var teachers []*npc
	merchants := map[int32]*npc{}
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
			if n.data.Type == "Fisherman" && len(n.data.pages[0]) > 0 && (fisher == nil || n.data.ID < fisher.data.ID) {
				fisher = n
			}
			if n.data.Type == "Merchant" && len(n.data.pages[0]) > 0 {
				merchants[n.data.ID] = n
			}
			if len(p.teachers[n.data.ID]) > 0 {
				teachers = append(teachers, n)
			}
		}
	}
	if f := p.fishing; f != nil {
		// CT0 MultiSellList, one page, 17-byte entry header, 22-byte product and 18-byte ingredient.
		if len(f.list) != 21+9*57 || f.list[0] != 0xd0 || le.Uint32(f.list[1:]) != 9 || le.Uint32(f.list[17:]) != 9 {
			t.Fatal("list 009 packet")
		}
		for i, mult := range []uint32{1, 5, 25, 4, 6, 10, 20, 6, 9} {
			row := f.list[21+57*i:]
			if le.Uint32(row) != uint32(i+1) || le.Uint16(row[17:]) != 7609 || le.Uint32(row[25:]) != mult || le.Uint16(row[39:]) != uint16(6908+i) || le.Uint32(row[43:]) != 1 {
				t.Fatal("invalid proof entry", i+1)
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
			exec("UPDATE interlude_items SET quantity=100000 WHERE character_id=$1 AND item_id=57")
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
			// The player put Wind Strike on two pages. Other lessons must
			// leave every empty slot alone, including after manual deletion.
			if base.class == 10 {
				for _, pos := range []int32{7, 25} {
					must(s.shortcutRequest(ctx, packet{0x33}.ints(2, pos, 1177, 1)))
				}
			}
			refreshed := false
			total := 0
			for level := 1; level <= 20; level++ {

				login()
				if s.base().level != int32(level) {
					t.Fatal("level", level)
				}
				visit := func(vendor *npc) {
					s.visible = map[int32]*npc{vendor.id: vendor}
					s.target = vendor.id
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = vendor.x, vendor.y, vendor.z
					must(s.talk(vendor, 0))
				}
				train := func() {
					visit(n)
					must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_SkillList", n.id))))
					if s.trainer != n.id {
						t.Fatal("trainer unavailable")
					}
				}
				train()
				for len(s.available()) > 0 {
					v := s.available()[0]
					if v.Required > int32(level) || v.Cost <= 0 && v.ID != 1368 {
						t.Fatal("invalid rank", v.ID, v.Level)
					}
					for _, b := range v.Books {
						before := s.selected.Sp
						// Exercise one book per mystic. Keep the session balance stale
						// so the server must check the locked row before the missing book.
						check := v.Level == 1 && (v.ID == 1011 || v.ID == 1090)
						refusal := func(id int32) {
							t.Helper()
							frames := peerPackets(t, s, 0x64, 0x8a)
							if !bytes.Equal(frames[0], packet{0x64}.ints(id, 0)) || !slices.ContainsFunc(s.available(), func(r skillLearn) bool { return r.ID == v.ID && r.Level == v.Level }) {
								t.Fatal("wrong training refusal", v.ID, id)
							}
						}
						if check {
							exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", v.Cost-1)
							s.Conn.(*packetSink).buf.Reset()
							must(s.learn(packet{0x6c}.ints(v.ID, v.Level, 0)))
							refusal(278)
							exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", before)
						}
						must(s.learn(packet{0x6c}.ints(v.ID, v.Level, 0)))
						if check {
							refusal(276)
							if v.ID == 1011 {
								// Simulate a stale session with Heal I but no persisted rank.
								saved := s.learned
								s.learned = append(s.learned[:len(saved):len(saved)], v.Def)
								if !slices.ContainsFunc(s.available(), func(r skillLearn) bool { return r.ID == 1011 && r.Level == 2 }) {
									t.Fatal("missing Heal II fixture")
								}
								must(s.learn(packet{0x6c}.ints(1011, 2, 0)))
								peerPackets(t, s, 0x25)
								s.learned = saved
							}
							rows, e := q.InterludeCharacters(ctx, c.owner)
							must(e)
							if rows[0].Sp != before {
								t.Fatal("missing book consumed SP", v.ID)
							}
						}
						if s.selected.Sp != before || len(s.available()) == 0 || s.available()[0].ID != v.ID {
							t.Fatal("missing book accepted")
						}
						if b.ID == 7609 {
							if p.fishing == nil {
								// Baseline pack omits private fishing pages.
								exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", b.ID, b.Count)
								must(s.loadBags(ctx))
								continue
							}
							if fisher == nil || len(p.fishing.entries) != 9 || p.shops[9950].NPCs != nil {
								t.Fatal("fishing guild unavailable or GM list exposed")
							}
							t.Log("guild", fisher.data.ID, "proofs", b.Count)
							oils := b.Count / 25
							exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6910,$2)", oils)
							must(s.loadBags(ctx))
							openMenu := func() { visit(fisher); must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_multisell 009", fisher.id)))) }
							exchange := func(id, amount int32) { must(s.process(ctx, packet{0xa7}.ints(9, id, amount))) }
							visit(fisher)
							exchange(3, oils)
							for _, arg := range [][2]int32{{0, 1}, {10, 1}, {3, 0}, {3, 10001}, {3, oils + 1}} {
								openMenu()
								exchange(arg[0], arg[1])
							}
							openMenu()
							s.selected.PosX += 251
							exchange(3, oils)
							login()
							if s.count(6910) != oils || s.count(b.ID) != 0 {
								t.Fatal("invalid exchange accepted")
							}
							openMenu()
							exchange(3, oils)
							exchange(3, oils)
							login()
							if s.count(6910) != 0 || s.count(b.ID) != b.Count {
								t.Fatal("proof exchange", s.count(6910), s.count(b.ID))
							}
							train()
							continue
						}
						list := int32(3000301)
						if base.class == 49 {
							list = 3056001
						}
						seller := merchants[list/100]
						if seller == nil {
							t.Fatal("merchant missing", list)
						}
						visit(seller)
						must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_Buy %d", seller.id, list))))
						price := int32(0)
						for _, offer := range s.offers(seller) {
							if offer.id == b.ID {
								price = offer.price
							}
						}
						if price <= 0 || s.shop != list {
							t.Fatal("book not offered", list, b.ID)
						}
						cash := s.count(57)
						order := packet{0x1f}.ints(list, 1, b.ID, b.Count)
						must(s.process(ctx, order))
						must(s.process(ctx, order))
						login()
						if s.count(b.ID) != b.Count || cash-s.count(57) != price*b.Count {
							t.Fatal("book purchase", b.ID, price, cash, s.count(57))
						}
						train()
					}
					before := s.selected.Sp
					verify := base.class == 10 && v.ID == 1177 && v.Level == 2
					if verify {
						s.Conn.(*packetSink).buf.Reset()
					}
					must(s.learn(packet{0x6c}.ints(v.ID, v.Level, 0)))
					if verify {
						frames := peerPackets(t, s, 0x8e, 0x1b, 4, 0x58, 0x44, 0x44, 0x8a)
						for i, pos := range []int32{7, 25} {
							if !bytes.Equal(frames[4+i], packet{0x44}.ints(2, pos, 1177, 2).bytes(0).ints(1)) {
								t.Fatal(frames[4+i])
							}
							must(s.shortcutRequest(ctx, packet{0x35}.ints(pos)))
						}
						refreshed = true
					}
					if before-s.selected.Sp != v.Cost {
						t.Fatal("rank cost", v.ID, v.Level)
					}
					for _, b := range v.Books {
						if s.count(b.ID) != 0 {
							t.Fatal("not consumed", b.ID)
						}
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
				if s.craftLimit() != 62 || len(p.recipes) != 736 {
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
			if base.class == 10 && !refreshed {
				t.Fatal("missing Wind Strike upgrade")
			}
			if rows, err := q.ListShortcuts(ctx, storage.ListShortcutsParams{CharacterID: c.id, OwnerName: c.owner}); err != nil || len(rows) != 0 {
				t.Fatal("unexpected automatic shortcuts", rows, err)
			}
			t.Log("trained", total, "ranks", len(s.learned), "skills")
		})
	}
}
