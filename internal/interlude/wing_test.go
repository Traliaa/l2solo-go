package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestWingWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_420")
	if root == "" {
		t.Skip("requires private Little Wing pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || p.wing == nil || len(p.wing.pages) != 77 {
		t.Fatal(err)
	}
	counts := map[int32]int{}
	for _, n := range p.mobiles {
		if wingHunt(n.data.ID) {
			counts[n.data.ID]++
		}
	}
	for id, want := range map[int32]int{20202: 26, 20231: 48, 20233: 39, 20270: 15, 20551: 19, 20580: 35, 20589: 17, 20590: 30, 20591: 25, 20592: 60, 20593: 38, 20594: 36, 20595: 45, 20596: 55, 20597: 45, 20598: 18, 20599: 19} {
		if counts[id] != want {
			t.Fatal(id, counts[id])
		}
	}
	g := &Game{gamePack: p}
	for i := 1; i <= 3; i++ {
		old := g.currentMimyu(nil)
		next := g.currentMimyu(old)
		if next.point != mimyuPositions[i%3] || g.currentMimyu(old) != next {
			t.Fatal("Mimyu", next.point)
		}
		if _, ok := clericApproach(p.geo, next); !ok {
			t.Fatal("Mimyu unreachable", next.point)
		}
	}
	for _, mat := range []int32{1870, 1871, 1873, 1875, 2130, 2131} {
		var drops, shops int
		for _, n := range p.mobiles {
			for _, group := range n.data.Groups {
				for _, d := range group.Items {
					if d.ID == mat {
						drops++
					}
				}
			}
		}
		for _, shop := range p.shops {
			for _, it := range shop.Items {
				if it.ID == mat {
					shops++
				}
			}
		}
		if drops+shops == 0 {
			t.Fatal("unavailable material", mat)
		}
	}
	for i, mob := range eggMobs {
		t.Run(fmt.Sprint(mob), func(t *testing.T) {
			ctx, open, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
			exec("UPDATE interlude_characters SET xp=$2,class_id=4 WHERE object_id=$1", c.id, p.experience.ToLevel[35])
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
				if !s.inside || s.base().level < 35 {
					t.Fatal("login", s.base().level)
				}
			}
			login()
			click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
			answer := func(id, page int32) {
				t.Helper()
				cmd := wingScript + wolfFile(id, page)
				if !hasBypass(s.page, cmd) {
					t.Fatal(cmd, s.journal[420], s.page)
				}
				click(cmd)
			}
			talk := func(id int32, pages ...int32) {
				t.Helper()
				visitQuestNPC(t, s, id)
				click("Script")
				if id == 30829 && hasBypass(s.page, wingScript+"talk") {
					click(wingScript + "talk")
				}
				for _, page := range pages {
					answer(id, page)
				}
			}
			check := func(stage int32) {
				t.Helper()
				if s.journal[420] != stage {
					t.Fatal(stage, s.journal[420], s.page)
				}
			}
			draw := func(v int) {
				s.pathDraw = func(n int) int {
					if n == 20 {
						return i
					}
					return v
				}
			}
			kill := func(id int32, roll int) {
				t.Helper()
				draw(roll)
				n := visitQuestNPC(t, s, id)
				must(s.land(n, time.Now(), n.maxHP))
				n.health(time.Now().Add(time.Hour), 0)
			}
			talk(30829, 2)
			talk(30610, 2, 3, 4, 5)
			must(s.process(ctx, packet{0x64}.ints(420)))
			login()
			check(0)
			if s.count(3818) != 0 {
				t.Fatal("cancel")
			}
			talk(30829, 2)
			check(1)
			deluxe := i != 0
			makeStone := func(repair bool) {
				t.Helper()
				last := int32(5)
				skins := 10
				if deluxe {
					last++
					skins = 20
				}
				if repair {
					talk(30610, last+7)
				} else {
					talk(30610, 2, 3, 4, last)
				}
				kill(20231, 3)
				if s.count(3820) != 0 {
					t.Fatal("30% boundary")
				}
				for range skins + 1 {
					kill(20231, 2)
				}
				if s.count(3820) != int32(skins) {
					t.Fatal("skins", s.count(3820))
				}
				talk(30608)
				if s.page != p.wing.pages["30608-01.htm"] {
					t.Fatal("missing materials")
				}
				for id, n := range wingCost(deluxe) {
					if id == 1871 {
						exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,4)", c.id, id)
						n -= 4
					}
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, id, n)
				}
				login()
				talk(30608)
				page := int32(3)
				if deluxe {
					page = 5
				}
				exec("UPDATE interlude_items SET quantity=9 WHERE character_id=$1 AND item_id=1870", c.id)
				answer(30608, page)
				if s.count(3820) == 0 {
					t.Fatal("stale exchange")
				}
				exec("UPDATE interlude_items SET quantity=10 WHERE character_id=$1 AND item_id=1870", c.id)
				talk(30608, page)
				if s.count(1870) != 0 || s.count(3820) != 0 {
					t.Fatal("materials")
				}
				talk(30610)
				if repair {
					talk(30711)
				} else {
					check(3)
					talk(30711, 2, 3)
				}
				check(4)
			}
			makeStone(false)
			if i == 3 {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,4038,3),($1,4038,2)", c.id)
			}
			if i == 3 {
				kill(20589, 30)
				check(4)
				kill(20589, 29)
				check(wingBroken)
				login()
				makeStone(true)
			}
			if deluxe {
				talk(30747, 4)
			} else {
				talk(30747, 2)
			}
			check(wingPaid)
			login()
			talk(30747, 7)
			check(5)
			id := 30748 + int32(i)
			if i == 3 {
				talk(id, 2, 3)
			} else {
				talk(id, 2)
			}
			check(6)
			kill(mob, 5)
			egg := int32(3823 + i*2)
			if i != 4 && s.count(egg) != 0 {
				t.Fatal("egg threshold")
			}
			for range 21 {
				kill(mob, 4)
			}
			login()
			if s.count(egg) != 20 {
				t.Fatal("eggs", s.count(egg))
			}
			if i == 2 {
				talk(id, 5)
			} else {
				talk(id)
			}
			check(7)
			if s.count(egg) != 1 {
				t.Fatal("last egg")
			}
			login()
			roll := []int{90, 0, 70, 95, 80}[i]
			draw(roll)
			talk(30747, 12)
			if deluxe {
				page := int32(14)
				if i == 2 {
					page = 13
				}
				if i == 4 && p.knightPages != nil {
					state, stock := s.wingState()
					event := wingEvent{30747, wolfFile(30747, page), roll, i}
					r := state.resolve(event, 35, stock)
					raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) { return s.applyWing(ctx, conn, state, event, r) })
				} else {
					answer(30747, page)
					click(wingScript + wolfFile(30747, page))
				}
			}
			login()
			check(0)
			flute := []int32{3502, 3500, 3501, 3502, 3501}[i]
			flutes := 0
			for _, v := range s.bag() {
				if v.ItemID >= 3500 && v.ItemID <= 3502 {
					flutes += int(v.Quantity)
				}
			}
			_, finalStock := s.wingState()
			if flutes != 1 || s.itemObject(flute) == 0 || s.count(egg) != 0 || s.count(3499) != map[bool]int32{true: 1}[i == 2] || s.count(3912) != map[bool]int32{true: 1}[i == 1] || finalStock[4038] != map[int]int32{3: 25, 4: 20}[i] {
				t.Fatal("reward", flute, s.itemObject(flute), s.count(3499), s.count(3912), s.count(4038))
			}
			s.Conn.(*packetSink).buf.Reset()
			must(s.process(ctx, packet{0x14}.ints(s.itemObject(flute), 0)))
			frames := peerPackets(t, s, 0xb1, 0xb2)
			if s.pet.id == 0 || int32(le.Uint32(frames[0][9:])) != 1012311+flute-3500 {
				t.Fatal("wrong hatchling")
			}
			observer := &play{inside: true, game: s.game, selected: &character{ObjectID: 777, Name: "Watcher", ClassID: 0, PosX: s.selected.PosX, PosY: s.selected.PosY, PosZ: s.selected.PosZ}, stream: &stream{Conn: &packetSink{}}}
			observer.enter()
			t.Cleanup(observer.leave)
			syncPlayers(t, observer)
			seen := peerPackets(t, observer, 3, 0x16)
			if le.Uint32(seen[1][5:]) != le.Uint32(frames[0][9:]) {
				t.Fatal("wrong public hatchling")
			}
			must(s.process(ctx, packet{0x45}.ints(19, 0).bytes(0)))
			syncPlayers(t, observer)
			peerPackets(t, observer, 0x12)
			if s.pet.id != 0 {
				t.Fatal("dismiss")
			}
		})
	}
}

func TestWingOdds(t *testing.T) {
	for route, pairs := range [5][2][3]int{
		{{50, 35, 15}, {45, 30, 25}}, {{100, 0, 0}, {90, 10, 0}}, {{70, 30, 0}, {60, 30, 10}}, {{65, 30, 5}, {55, 30, 15}}, {{85, 15, 0}, {70, 30, 0}},
	} {
		w := wingState{stage: 7}
		w.items[7+2*route] = 1
		for dust, want := range pairs {
			var got [3]int
			for roll := range 100 {
				r := w.resolve(wingEvent{30747, wolfFile(30747, 12+int32(dust)), roll, 0}, 35, map[int32]int32{3499: int32(dust)})
				if r.reward < 3500 || r.reward > 3502 || r.stage != 0 || r.extra != 0 || len(r.cost) > 0 {
					t.Fatal(r)
				}
				got[r.reward-3500]++
			}
			if got != want {
				t.Fatal(route, dust, got, want)
			}
		}
		for bonus := range 20 {
			r := w.resolve(wingEvent{30747, "30747-14.htm", 0, bonus}, 35, map[int32]int32{3499: 1})
			if r.cost[3499] != 1 || bonus == 1 && r.extra != 3912 || bonus != 1 && r.extra != 4038 {
				t.Fatal(r)
			}
		}
	}
}
func TestWingGuards(t *testing.T) {
	w := wingState{}
	if w.resolve(wingEvent{npc: 30829, action: "30829-02.htm"}, 34, nil).stage != 0 {
		t.Fatal("low level")
	}
	for stage := int32(0); stage <= wingBrokenAtCronos; stage++ {
		w.stage = stage
		for _, page := range []int32{12, 13, 14} {
			r := w.resolve(wingEvent{npc: 30747, action: wolfFile(30747, page)}, 35, map[int32]int32{3499: 1})
			if r.reward != 0 || r.extra != 0 {
				t.Fatal("missing egg", r)
			}
		}
	}
	w = wingState{stage: 6}
	w.items[6] = 1
	if w.resolve(wingEvent{npc: 20202, action: pathKill}, 35, nil).wingState != w {
		t.Fatal("wrong egg")
	}
}
