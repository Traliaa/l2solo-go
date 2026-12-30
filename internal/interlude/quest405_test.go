package interlude

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestClericConditions(t *testing.T) {
	var s clericState
	for _, tc := range []struct {
		class, level int32
		page         string
	}{{0, 20, "02"}, {15, 20, "02a"}, {10, 18, "03"}, {10, 19, "01"}} {
		if next, page := s.advance(30022, "Script", tc.class, tc.level); next != s || page != tc.page {
			t.Fatal(tc, page)
		}
	}
	s, _ = s.advance(30022, clericAccept, 10, 19)
	for _, cmd := range []struct {
		id     int32
		action string
	}{{30022, clericAccept}, {20026, clericKill}, {30030, "Script"}, {30333, "Script"}, {30253, clericAccept}} {
		if next, _ := s.advance(cmd.id, cmd.action, 10, 19); next != s {
			t.Fatal(cmd)
		}
	}
	s.stage = 6
	if next, _ := s.advance(30022, "Script", 10, 19); next != s {
		t.Fatal("missing covenant")
	}
}

func TestClericWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_CLERIC")
	if root == "" {
		t.Skip("requires private JSON pack with quest 405")
	}
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.ClericQuest || p.classes[15].class != 15 || len(p.kits) != 9 {
		t.Fatal(err, p.report)
	}
	if _, ok := starter(15); ok {
		t.Fatal("Cleric cannot be created")
	}
	for _, mob := range []int32{20026, 20029} {
		ctx, open, db, c := quest404Database(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		exec := func(query string, args ...any) { t.Helper(); _, e := db.ExecContext(ctx, query, args...); must(e) }
		exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[19])
		exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1068,1)", c.id)
		var s *play
		reconnect := func() {
			t.Helper()
			if s != nil {
				s.leave()
			}
			db = open()
			s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(0)))
			must(s.process(ctx, packet{3}))
			if !s.inside || s.count(57) != 123 || len(s.learned) != 1 || s.learned[0].ID != 1068 {
				t.Fatal("login")
			}
			t.Cleanup(s.leave)
		}
		reconnect()
		visit := func(id int32) *npc {
			t.Helper()
			for _, group := range p.npcs {
				for _, n := range group {
					if n.data.ID != id || n.hp <= 0 {
						continue
					}
					a, ok := clericApproach(p.geo, n)
					if !ok {
						continue
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					s.actor.here.Store(&presence{a, s.base().level})
					s.visible = map[int32]*npc{n.id: n}
					s.target = 0
					if !n.monster() {
						click := packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)
						must(s.process(ctx, click))
						must(s.process(ctx, click))
						if s.pageSource != n {
							t.Fatal("menu", id)
						}
					}
					return n
				}
			}
			t.Fatal("missing spawn", id)
			return nil
		}
		click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
		talk := func(id, stage int32) {
			t.Helper()
			visit(id)
			click("Script")
			if s.journal[405] != stage {
				t.Fatal(id, stage, s.journal[405], s.page)
			}
		}
		levian := func(want int) {
			t.Helper()
			visit(30037)
			click(levianScript)
			click(levianScript + " 30037-05.htm")
			click(levianScript + " 15")
			if s.page != p.levian[want] || s.selected.ClassID != 10 || s.count(8869) != 0 {
				t.Fatal("unexpected transfer", want, s.page)
			}
		}
		levian(23)
		start := func() {
			t.Helper()
			visit(30022)
			click(clericAccept)
			if s.journal[405] != 0 {
				t.Fatal("forged acceptance")
			}
			click("Script")
			click(clericAccept)
			click(clericAccept)
			if s.count(firstLetter) != 1 || s.journal[405] != 1 {
				t.Fatal("start", s.page)
			}
			talk(30253, 1)
			talk(30253, 1)
			if s.count(1195) != 3 {
				t.Fatal("duplicate books")
			}
		}
		start()
		must(s.process(ctx, packet{0x64}.ints(405)))
		reconnect()
		if s.count(1195) != 0 || s.count(1191) != 0 || s.journal[405] != 0 {
			t.Fatal("abandon")
		}
		start()
		if mob == 20026 {
			talk(30030, 1)
		}
		talk(30333, 1)
		if s.count(1199) != 1 {
			t.Fatal("necklace", s.page)
		}
		n := visit(mob)
		must(s.land(n, time.Now(), 1))
		if s.count(1198) != 0 {
			t.Fatal("nonlethal")
		}
		must(s.land(n, time.Now(), n.maxHP))
		must(s.land(n, time.Now(), n.maxHP))
		reconnect()
		if s.count(1198) != 1 || s.journal[405] != 1 {
			t.Fatal("pendant")
		}
		if mob == 20026 {
			talk(30333, 2)
		} else {
			talk(30333, 1)
			talk(30030, 2)
		}
		talk(30022, 3)
		talk(30408, 4)
		talk(30017, 5)
		talk(30408, 6)
		reconnect()
		xp, sp := s.selected.Xp, s.selected.Sp
		if mob == 20026 {
			talk(30022, 0)
			click("Script")
		} else {
			before := clericState{stage: 6}
			before.items[orderTwo], before.items[lionelCovenant] = 1, 1

			raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
				return c.applyCleric(ctx, conn, before, 30022, "Script", p.experience.ToLevel[19])
			})
		}
		reconnect()
		if s.selected.Xp != xp+3200 || s.selected.Sp != sp+5610 || s.count(1201) != 1 || s.journal[405] != 0 || len(s.bag()) != 2 {
			t.Fatal("payout")
		}
		talk(30022, 0)
		if s.page != p.clericPages["30022-04"] {
			t.Fatal("restart with proof")
		}
		levian(22)
		// Quest.takeItems(..., -1) consumes a positive stack once. Keep
		// the normal one-item transfer in the other route.
		quantity := int32(1)
		if mob == 20029 {
			quantity = 2
			exec("UPDATE interlude_items SET quantity=$2 WHERE character_id=$1 AND item_id=1201", c.id, quantity)
		}
		exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
		reconnect()
		if mob == 20026 {
			// Both Human Mystic quests can coexist. Only the chosen proof is spent.
			talk(30391, 0)
			click(accept404)
			if s.journal[404] != 1 {
				t.Fatal("missing parallel quest")
			}
		}
		visit(30037)
		click(levianScript)
		click(levianScript + " 30037-02.htm")
		click(levianScript + " 11")
		if s.page != p.levian[21] || s.count(1201) != quantity {
			t.Fatal("Cleric proof accepted for Wizard")
		}
		visit(30037)
		click(levianScript)
		click(levianScript + " 30037-05.htm")
		click(levianScript + " 11")
		if s.selected.ClassID != 10 || s.count(1201) != quantity {
			t.Fatal("wrong profession")
		}
		click(levianScript + " 15")
		if s.page != p.levian[24] || s.actor.profession != 15 {
			t.Fatal("promotion", s.page)
		}
		click(levianScript + " 15")
		reconnect()
		if s.selected.ClassID != 15 || s.count(1201) != 0 || s.count(8869) != 15 || len(s.bag()) != 2 {
			t.Fatal("Cleric login")
		}
		if mob == 20026 {
			if s.journal[404] != 1 {
				t.Fatal("other journal lost")
			}
			must(s.process(ctx, packet{0x64}.ints(404)))
			reconnect()
			if s.journal[404] != 0 || s.selected.ClassID != 15 || s.count(8869) != 15 {
				t.Fatal("abandon after transfer")
			}
		}
		t.Log("Cleric reconnected after", mob)
	}
}

// A merchant across a counter can be in dialogue range without a walkable
// segment onto the merchant's own tile. Combat still requires a melee approach.
func clericApproach(g *region, n *npc) (point, bool) {
	if n.monster() {
		return huntApproach(g, n)
	}
	for r := int32(32); r <= 224; r += 16 {
		for _, d := range []xy{{r, 0}, {-r, 0}, {0, r}, {0, -r}, {r, r}, {r, -r}, {-r, r}, {-r, -r}} {
			a := point{n.x + d.X, n.y + d.Y, n.z}
			h, ok := g.nearest(a)
			if !ok || h.mask == 0 {
				continue
			}
			a.z = h.z
			if distance3(a, n.point) <= 250 && g.canSeeTarget(a, n.point) {
				return a, true
			}
		}
	}
	return point{}, false
}
