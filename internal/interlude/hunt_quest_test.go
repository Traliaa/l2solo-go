package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestHuntRewards(t *testing.T) {
	for _, tc := range []struct {
		id       int32
		expected [4]huntReward
	}{
		{601, [4]huntReward{{6699, 5, 90000, 120000, 10000}, {6698, 5, 80000, 120000, 10000}, {6700, 5, 40000, 120000, 10000}, {adena: 230000}}},
		{602, [4]huntReward{{6699, 3, 40000, 120000, 20000}, {6698, 3, 60000, 110000, 15000}, {6700, 3, 40000, 150000, 10000}, {0, 0, 100000, 140000, 11250}}},
	} {
		q := huntQuest{id: tc.id}
		for roll := 0; roll < 100; roll++ {
			index := 3
			switch {
			case roll < 20:
				index = 0
			case roll < 40:
				index = 1
			case roll < 50:
				index = 2
			}
			if q.reward(roll) != tc.expected[index] {
				t.Fatal(tc.id, roll)
			}
		}
	}
}

func TestHuntWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_HUNTS")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || len(p.hunts) != 4 {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, level, mob, limit, item, reward int32
		roll                                int
	}{
		{431, 38, 20786, 50, 7540, 7062, 0},
		{432, 31, 21103, 50, 7541, 7061, 0},
		{601, 71, 21306, 100, 7188, 0, 50},
		{602, 68, 21299, 100, 7189, 6698, 20},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			q := p.hunts[tc.id]
			ctx, _, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var s *play
			login := func(level int32) {
				t.Helper()
				if s != nil {
					s.leave()
				}
				if level > 0 {
					_, e := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
					must(e)
				}
				s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
				t.Cleanup(s.leave)
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if !s.inside {
					t.Fatal("login")
				}
			}
			click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
			talk := func() {
				t.Helper()
				visitQuestNPC(t, s, q.npc)
				click("Script")
				if q.npc == 31683 {
					click(q.link("01"))
				}
			}
			kill := func(id int32, roll int) {
				t.Helper()
				mob := visitQuestNPC(t, s, id)
				s.pathDraw = func(int) int { return roll }
				must(s.land(mob, time.Now(), mob.maxHP))
				mob.health(time.Now().Add(time.Hour), 0)
			}
			login(tc.level - 1)
			talk()
			click(q.link(q.start))
			if s.journal[tc.id] != 0 {
				t.Fatal("low level")
			}
			login(tc.level)
			talk()
			click(q.link(q.start))
			click(q.link(q.start))
			if s.journal[tc.id] != 1 {
				t.Fatal("start", s.base().level, s.page)
			}
			kill(tc.mob, q.targets[tc.mob])
			if s.count(tc.item) != 0 {
				t.Fatal("miss")
			}
			for id := range q.targets {
				kill(id, q.targets[id]-1)
			}
			login(0)
			if s.count(tc.item) != int32(len(q.targets)) || s.journal[tc.id] != 1 {
				t.Fatal("progress", s.count(tc.item))
			}
			talk()
			click(q.link(q.finish))
			if s.journal[tc.id] != 1 {
				t.Fatal("early")
			}
			for i := len(q.targets); i <= int(tc.limit); i++ {
				kill(tc.mob, 0)
			}
			login(0)
			if s.count(tc.item) != tc.limit || s.journal[tc.id] != 2 {
				t.Fatal("ready", s.count(tc.item), s.journal[tc.id])
			}
			talk()
			money, xp, sp := s.count(57), s.selected.Xp, s.selected.Sp
			s.pathDraw = func(int) int { return tc.roll }
			if tc.id == 602 {
				// Force the adena credit to fail after the item credit. Neither may persist.
				_, e := db.ExecContext(ctx, "UPDATE interlude_items SET quantity=2147483647 WHERE character_id=$1 AND item_id=57", c.id)
				must(e)
				login(0)
				talk()
				s.pathDraw = func(int) int { return tc.roll }
				click(q.link(q.finish))
				login(0)
				if s.count(tc.reward) != 0 || s.count(tc.item) != tc.limit || s.journal[tc.id] != 2 {
					t.Fatal("partial payout")
				}
				_, e = db.ExecContext(ctx, "UPDATE interlude_items SET quantity=$2 WHERE character_id=$1 AND item_id=57", c.id, money)
				must(e)
				login(0)
				talk()
				s.pathDraw = func(int) int { return tc.roll }
			}
			click(q.link(q.finish))
			click(q.link(q.finish))
			// Replay with stale in-memory state, bypassing the dialog guard.
			s.journal[tc.id] = 2
			if e := s.changeHunt(q, huntFinish); e != errRefused {
				t.Fatal("stale payout", e)
			}
			login(0)
			if s.journal[tc.id] != 0 || s.count(tc.item) != 0 {
				t.Fatal("finish")
			}
			if tc.id < 600 && s.count(tc.reward) != 25 {
				t.Fatal("crystals", s.count(tc.reward))
			}
			if tc.id == 601 && (s.count(57)-money != 230000 || s.selected.Xp != xp || s.selected.Sp != sp) {
				t.Fatal("adena only")
			}
			if tc.id == 602 && (s.count(57)-money != 60000 || s.count(tc.reward) != 3 || s.selected.Xp-xp != 110000 || s.selected.Sp-sp != 15000) {
				t.Fatal("mixed reward")
			}
			talk()
			click(q.link(q.start))
			kill(tc.mob, 0)
			if s.count(tc.item) != 1 {
				t.Fatal("restart")
			}
			must(s.process(ctx, packet{0x64}.ints(tc.id)))
			if s.count(tc.item) != 0 || s.journal[tc.id] != 0 {
				t.Fatal("cancel")
			}
		})
	}
}
