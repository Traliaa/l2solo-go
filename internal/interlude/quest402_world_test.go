package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	q402 "l2solo/internal/interlude/quest402"
	"l2solo/internal/storage"
)

func TestKnightWorldPostgres(t *testing.T) {
	root, dir, dsn := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_QUEST402_PAGES"), os.Getenv("TEST_CT0_REWARD_DB")
	if root == "" || dsn == "" || dir == "" {
		t.Skip("requires private CT0 pack, original quest pages and temporary database")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pages, err := loadKnightPages(dir)
	must(err)
	p, err := loadGamePack(root, "")
	must(err)
	for _, n := range p.mobiles {
		if knightHunt(n.data.ID) {
			t.Fatal("unexpected preview spawn in standard game")
		}
	}
	p.report.NPCs, p.report.Monsters = 0, 0
	p.mobiles = nil
	must(p.loadWorldNPCs(root, knightHunt))
	actors := map[int32]*npc{}
	for _, group := range p.npcs {
		for _, n := range group {
			switch n.data.ID {
			case 30417, 30332, 30037, 30379, 20775, 20030, 20038:
				if n.data.ID == 30037 {
					if n.data.Type != "VillageMasterPriest" {
						t.Fatal("wrong Levian type")
					}
					must(n.data.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"))
				}
				if actors[n.data.ID] == nil || actors[n.data.ID].id > n.id {
					actors[n.data.ID] = n
				}
			}
		}
	}
	for _, id := range []int32{30417, 30332, 30037, 30379, 20775, 20030, 20038} {
		n := actors[id]
		if n == nil {
			t.Fatal("missing spawn", id)
		}
		if _, ok := p.geo.nearest(n.location()); !ok {
			t.Fatal("missing terrain", id)
		}
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=0 WHERE object_id=$1", c.id, p.experience.ToLevel[19])
	must(err)
	j := q402.Journal{Owner: c.owner, Character: c.id, Level19XP: p.experience.ToLevel[19]}
	now := time.Now()
	var s *play
	var r *route402
	roll := 0
	login := func() {
		if s != nil {
			s.leave()
		}
		conn := open()
		q := storage.New(conn)
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s = &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
		must(s.loadBags(ctx))
		s.enter()
		if s.knight != nil {
			t.Fatal("registered by default")
		}
		saved, e := j.Load(ctx, conn)
		must(e)
		r = &route402{j: j, saved: saved, pages: pages, draw: func() int { return roll }}
		s.knight = r
	}
	login()
	defer func() { s.leave() }()
	near := func(n *npc) {
		s.target = n.id
		s.visible = map[int32]*npc{n.id: n}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
		s.actor.here.Store(&presence{position(s.selected), s.base().level})
	}
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	visit := func(id int32, route ...int) {
		t.Helper()
		n := actors[id]
		near(n)
		must(s.talk(n, 0))
		click("Script")
		for i, page := range route {
			name := fmt.Sprintf("%d-%02d.htm", id, page)
			if i != 0 {
				click(knightScript + name)
			}
			if s.page != pages[name] {
				t.Fatalf("missing original page %s", name)
			}
		}
	}
	visit(30417, 1)
	click(knightScript + "30417-14.htm")
	if s.count(1161) != 0 {
		t.Fatal("early reward")
	}
	visit(30417, 1, 5, 6, 7)
	s.selected.PosX += 251
	click(knightScript + "30417-08.htm")
	near(actors[30332])
	click(knightScript + "30417-08.htm")
	if s.count(1271) != 0 {
		t.Fatal("remote or stale dialog accepted")
	}
	visit(30417, 1, 5, 6, 7, 8)
	if s.count(1271) != 1 {
		t.Fatal("missing mark")
	}
	for i, h := range []struct {
		id, mob, item, coin int32
		quota               int
	}{{30332, 20775, 1169, 1162, 10}, {30037, 20030, 1175, 1165, 20}, {30379, 20038, 1173, 1164, 20}} {
		visit(h.id, 1, 2)
		visit(h.id, 3)
		n := actors[h.mob]
		for k := 0; k < h.quota; k++ {
			near(n)
			now = now.Add(n.respawn + time.Second)
			hp := n.health(now, 0)
			if hp <= 0 {
				t.Fatal("failed respawn", h.mob)
			}
			if i == 1 && k == 0 {
				roll = 5
				must(s.land(n, now, hp))
				roll = 4
				if s.count(h.item) != 0 {
					t.Fatal("failed roll awarded item")
				}
				now = now.Add(n.respawn + time.Second)
				hp = n.health(now, 0)
			}
			must(s.land(n, now, hp-1))
			if int(s.count(h.item)) != k {
				t.Fatal("nonlethal hit")
			}
			must(s.land(n, now, 1))
			must(s.land(n, now, 1))
			if int(s.count(h.item)) != k+1 {
				t.Fatal("bad drop", h.mob, k)
			}
			if k == 4 {
				login()
				if s.count(h.item) != 5 {
					t.Fatal("relogin")
				}
			}
		}
		visit(h.id, 4)
		visit(h.id, 5)
		if s.count(h.coin) != 1 || s.count(h.item) != 0 {
			t.Fatal("coin", i)
		}
	}
	login()
	before := r.saved
	visit(30417, 10, 14)
	click(knightScript + "30417-14.htm")
	login()
	if s.count(1161) != 1 || s.count(1271) != 0 || r.saved.XP != before.XP+3200 || r.saved.SP != before.SP+1500 {
		t.Fatal("payout", r.saved)
	}
	visit(30417, 1)
	click(knightScript + "30417-05.htm")
	if s.page != pages["30417-04.htm"] {
		t.Fatal("missing proof dialog")
	}
	click(knightScript + "30417-14.htm")
	after, e := j.Load(ctx, db)
	must(e)
	if after != r.saved {
		t.Fatal("repeat payout")
	}
}
