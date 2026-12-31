package interlude

import (
	"context"
	"errors"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestDwarfProfessionsWorld(t *testing.T) {
	root := os.Getenv("TEST_DWARF_PATHS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []int32{54, 56} {
		t.Run(fmt.Sprint(class), func(t *testing.T) {
			ctx, _, db, c := quest404Database(t)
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
			exec("UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", p.experience.ToLevel[39], class)
			exec("UPDATE interlude_items SET quantity=15000 WHERE character_id=$1 AND item_id=57")
			exec("INSERT INTO interlude_training VALUES($1,172,1)")
			give(1458, 80)
			give(1867, 100)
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
			visit := func(id int32) *npc {
				t.Helper()
				for _, n := range g.temporaryNPCs(time.Now()) {
					if n.data.ID != id {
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
						if n.data.ID != id {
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
			talk := func(id int32, steps ...string) {
				t.Helper()
				visit(id)
				prefix := ""
				for _, v := range dwarfQuests {
					if v.id == q {
						prefix = "Script " + v.name + " "
					}
				}
				if id != 31596 && id != 31601 {
					click("Script")
				}
				if hasBypass(s.page, prefix+"talk") {
					click(prefix + "talk")
				}
				for _, a := range steps {
					if q > 200 && q < 600 && a != "TELEPORT" {
						a = fmt.Sprintf("%d-%s.htm", id, a)
					}
					click(prefix + a)
				}
			}
			kill := func(id int32, count int) {
				t.Helper()
				n := visit(id)
				for range count {
					target := n
					if n.dwarfOwner == 0 {
						// Fresh life of the same pack monster, without waiting for respawn.
						target = &npc{id: n.id, data: n.data, point: n.point, hp: n.maxHP, maxHP: n.maxHP}
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
					s.actor.here.Store(&presence{n.location(), s.base().level})
					if id == 27308 || id == 27309 {
						for range 15 {
							must(s.land(target, time.Now(), 1))
						}
					} else {
						now := time.Now()
						must(s.land(target, now, target.maxHP))
						if warsmithTrial(q) {
							must(s.trialKillTick(now.Add(2500 * time.Millisecond)))
						}
					}
				}
			}
			stage := func(k int32) {
				t.Helper()
				if s.journal[q] != k {
					t.Fatalf("quest %d got stage %d want %d, %.100s", q, s.journal[q], k, s.page)
				}
			}
			craft := func(id, num int32) {
				t.Helper()
				r := p.recipes[id]
				if s.findItem(r.Scroll) == nil {
					t.Fatal("missing scroll", id)
				}
				must(s.process(ctx, packet{0x14}.ints(s.findItem(r.Scroll).ObjectID, 0)))
				for range num {
					s.mp = int32(s.base().mp)
					must(s.process(ctx, packet{0xaf}.ints(id)))
				}
				if s.count(r.Output.ID) != num {
					t.Fatal("quest craft", id, s.count(r.Output.ID), s.count(1458))
				}
			}
			// Force rollback after the mark, XP/SP and completed stage have
			// all been written. The next session must still be able to turn in.
			retry := func(npc, mark int32, action string) {
				t.Helper()
				xp, sp, before := s.selected.Xp, s.selected.Sp, s.journal[q]
				reached := false
				step := &dwarfStep{q: q, n: npc, action: action}
				err := s.runDwarfWith(step, func(fn func(context.Context, *storage.Queries) error) error {
					return s.exchange(func(ctx context.Context, tx *storage.Queries) error {
						if err := fn(ctx, tx); err != nil {
							return err
						}
						reached = step.stage == -1 && step.delta[mark] == 1 && step.xp > 0 && step.sp > 0
						return errRefused
					})
				})
				if !reached || !errors.Is(err, errRefused) {
					t.Fatal("turn-in rollback", q, err)
				}
				login()
				stage(before)
				if s.count(mark) != 0 || s.selected.Xp != xp || s.selected.Sp != sp {
					t.Fatal("partial award", q)
				}
			}
			verifyMark := func(npc, mark int32, action string) {
				t.Helper()
				xp, sp := s.selected.Xp, s.selected.Sp
				login()
				stage(-1)
				if err := s.runDwarf(&dwarfStep{q: q, n: npc, action: action}); !errors.Is(err, errRefused) {
					t.Fatal("replayed turn-in", q, err)
				}
				if s.count(mark) != 1 || s.selected.Xp != xp || s.selected.Sp != sp {
					t.Fatal("award changed", q)
				}
			}
			q = 216
			talk(30103, "04", "05", "06")
			if s.count(7562) != 85 {
				t.Fatal("diamonds")
			}
			must(s.process(ctx, packet{0x64}.ints(216)))
			stage(0)
			login()
			talk(30103, "04", "05", "06", "06a", "06b", "06c")
			if s.count(7562) != 85 {
				t.Fatal("duplicate diamonds")
			}
			stage(3)
			kill(20154, 1)
			talk(30283, "03")
			stage(5)
			talk(30210, "02", "03", "04")
			talk(30688, "02")
			kill(20269, 30)
			talk(30688)
			talk(30210, "08", "09", "10")
			kill(20201, 14)
			kill(20083, 10)
			kill(20202, 10)
			kill(20168, 7)
			talk(30210)
			talk(30298, "03", "04")
			kill(20079, 14)
			talk(30298)
			stage(6)
			login()
			stage(6)
			craft(315, 7)
			retry(30103, 3119, "30103-09a.htm")
			talk(30103, "09a")
			stage(-1)
			verifyMark(30103, 3119, "30103-09b.htm")
			q = 221
			talk(30104, "04")
			talk(30531, "02", "03")
			talk(30532)
			talk(30517)
			talk(30532)
			talk(30533)
			talk(30519)
			talk(30553)
			talk(30553)
			talk(30533)
			talk(30534)
			talk(30555, "02")
			talk(30534, "03a")
			talk(30535)
			talk(30554)
			talk(30535)
			talk(30536)
			talk(30556)
			talk(30536)
			talk(30531)
			talk(30597, "02")
			talk(30005, "04")
			talk(30368, "02", "03")
			talk(30466, "02", "03")
			kill(20156, 20)
			kill(20228, 10)
			talk(30466)
			talk(30620, "02", "03")
			stage(2)
			talk(30104, "07")
			stage(4)
			talk(30621, "02", "03", "04")
			talk(30622, "02")
			talk(30621)
			stage(7)
			kill(20234, 20)
			kill(20231, 10)
			kill(20233, 10)
			stage(8)
			login()
			craft(314, 1)
			login()
			talk(30622, "04")
			retry(30104, 3238, "talk")
			talk(30104)
			stage(-1)
			verifyMark(30104, 3238, "talk")
			path, script, third := bountyPath, bountyScript, int32(117)
			if class == 54 {
				q = 225
				talk(30690, "05")
				talk(30291)
				talk(30728)
				kill(20781, 10)
				talk(30728)
				kill(27093, 1)
				talk(30728)
				stage(7)
				talk(30291, "05", "06", "07")
				talk(30729)
				talk(30420, "01a")
				kill(20555, 10)
				talk(30420)
				talk(30729)
				stage(13)
				talk(30730, "01a", "01b", "01c", "01d")
				kill(20551, 4)
				kill(20144, 4)
				talk(30730)
				stage(16)
				talk(30627, "01a")
				login()
				talk(30628, "01a")
				talk(30291)
				talk(30690)
				stage(-1)
			} else {
				q = 231
				path, script, third = warsmithPath, warsmithScript, 118
				talk(30531, "04")
				if p.stories[intoWorld+"/30533-01"] != "" {
					stage(1)
					visit(30533)
					click("Script")
					click("Script " + intoWorld + " talk")
					if s.page != p.stories[intoWorld+"/30533-01"] {
						t.Fatal("missing Into the World offer")
					}
					click("Script " + intoWorld + " 30533-02.htm")
					login()
					stage(1)
					if s.journal[10] != 1 {
						t.Fatal("lost Into the World while Maestro was active")
					}
				}
				talk(30533, "02")
				login()
				if !s.maestroAccepted || s.journal[231] != 1 {
					t.Fatal("lost Balanki acceptance")
				}
				talk(30671, "02")
				kill(27133, 1)
				talk(30671)
				talk(30533)
				talk(30536)
				talk(30556, "02", "04", "TELEPORT")
				login()
				if s.selected.PosX != 140352 || s.count(2916) != 1 || s.count(2871) != 0 {
					t.Fatal("teleport")
				}
				talk(30556)
				talk(30536)
				talk(30535)
				talk(30673)
				kill(20225, 10)
				kill(20229, 10)
				kill(20233, 10)
				talk(30673, "04")
				talk(30535)
				stage(2)
				retry(30531, 2867, "talk")
				talk(30531)
				stage(-1)
				verifyMark(30531, 2867, "talk")
			}
			for _, id := range path.proofs {
				if s.count(id) != 1 {
					t.Fatal("missing proof", id)
				}
			}
			transfer := func(id int32) {
				t.Helper()
				visit(id)
				click(script)
				click(fmt.Sprintf("%s %d-03.htm", script, path.masters[0]))
				click(fmt.Sprintf("%s %d", script, path.class))
			}
			for _, id := range path.masters {
				transfer(id)
				if s.selected.ClassID != class {
					t.Fatal("early transfer")
				}
			}
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[40])
			login()
			transfer(path.masters[0])
			login()
			if s.selected.ClassID != path.class || s.count(8870) != 15 {
				t.Fatal("second transfer")
			}
			q = third - 18
			d := dwarfSagas[q]
			a := d.masters
			talk(a[0], "0-1")
			stage(0)
			exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[76])
			login()
			buySagaKey(t, s, 2)
			q = 624
			talk(31521, "31521-02.htm")
			kill(21319, 50)
			kill(21314, 50)
			kill(21321, 50)
			stage(2)
			talk(31521, "31521-05.htm")
			stage(0)
			q = 605
			mob := int32(21350)
			if class == 56 {
				q = 611
				mob = 21324
			}
			route := routeFor(q)
			talk(route.agent, fmt.Sprint(route.agent, "-04.htm"))
			stage(1)
			kill(mob, 100)
			talk(route.agent, fmt.Sprint(route.agent, "-12.html"))
			stage(2)
			q += 4
			talk(route.agent, fmt.Sprint(route.agent, "-02.html"))
			stage(1)
			talk(route.shaman)
			stage(2)
			kill(mob, 1)
			login()
			talk(route.chest, "open_box")
			stage(2)
			talk(route.shaman)
			talk(route.chest, "open_box")
			stage(3)
			talk(route.shaman)
			stage(0)
			if s.count(7080) != 1 || s.count(7081) != 1 || s.count(1661) != 0 {
				t.Fatal("saga supplies")
			}
			q = third - 18
			talk(a[0], "0-1", "accept")
			talk(a[2], "2-1")
			talk(a[1], "1-3")
			talk(a[1], "1-4")
			talk(a[2], "2-2")
			talk(a[5], "5-1")
			stage(6)
			kill(27214, 5)
			login()
			kill(27215, 5)
			stage(7)
			talk(a[6], "6-1")
			talk(a[7], "7-1")
			kill(d.mobs[0], 1)
			talk(a[7], "7-2")
			talk(a[3], "3-5", "3-6")
			talk(a[3], "3-8")
			talk(a[8], "8-1")
			talk(a[11], "11-9")
			stage(15)
			s.pathDraw = func(n int) int { return n - 1 }
			kill(21646, 176)
			marks := s.count(d.items[3])
			kill(21646, 6)
			if s.count(d.items[3]) != marks+20 {
				t.Fatal("second Archon charged", marks, s.count(d.items[3]))
			}
			kill(d.mobs[1], 1)
			stage(16)
			talk(a[9], "9-1")
			talk(a[10], "10-1")
			kill(d.mobs[2], 1)
			talk(a[4], "4-1", "4-3")
			talk(a[10], "10-2")
			stage(19)
			login()
			before := s.count(57)
			talk(a[0], "0-2")
			stage(-1)
			for _, quest := range dwarfQuests {
				if quest.id == q {
					must(s.process(ctx, packet{0x21}.text("Script "+quest.name+" 0-2")))
				}
			}
			login()
			if s.selected.ClassID != third || s.count(57) != before+5000000 || s.count(6622) != 1 {
				t.Fatal("saga award", s.selected.ClassID, s.count(57), s.count(6622))
			}
		})
	}
}
