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

func TestKnightWorldPostgres(t *testing.T)   { testKnightPath(t, 30037) }
func TestKnightGilbertPostgres(t *testing.T) { testKnightPath(t, 30039) }
func TestKnightBiotinPostgres(t *testing.T)  { testKnightPath(t, 30031) }
func TestKnightRaymondPostgres(t *testing.T) { testKnightPath(t, 30289) }

func huntApproach(g *region, n *npc) (point, bool) {
	for _, delta := range []xy{{32, 0}, {-32, 0}, {0, 32}, {0, -32}} {
		a := point{n.x + delta.X, n.y + delta.Y, n.z}
		h, ok := g.nearest(a)
		if !ok || h.mask == 0 {
			continue
		}
		a.z = h.z
		if distance3(a, n.point) <= 40 && g.canMoveToTarget(a, n.point, geoPolicy{}) && g.canSeeTarget(a, n.point) {
			return a, true
		}
	}
	return point{}, false
}

func testKnightPath(t *testing.T, giver int32) {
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
	pages, err := loadKnightPages(dir, giver)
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
	single := giver == 30031 || giver == 30039
	spiders := [...]int32{20103, 20106, 20108}
	hunt := int32(20030)
	if giver == 30039 {
		hunt = spiders[0]
	}
	if giver == 30031 {
		hunt = 20404
	}
	original := map[point]bool{}
	if giver == 30289 {
		hunt = 27024
		var doc spawnList
		must(readDataXML(filepath.Join(root, "data", "spawns", "Others", "19_22.xml"), &doc))
		for _, group := range doc.Groups {
			for _, row := range group.NPCs {
				if row.ID == hunt && row.X != nil && row.Y != nil && row.Z != nil {
					original[point{*row.X, *row.Y, *row.Z}] = true
				}
			}
		}
	}
	must(p.loadWorldNPCs(root, func(id int32) bool {
		return id == 20775 || id == 20038 || id == hunt || giver == 30039 && gilbertSpider(id)
	}))
	actors := map[int32]*npc{}
	approach := map[int32]point{}
	for _, group := range p.npcs {
		for _, n := range group {
			switch n.data.ID {
			case 27024, 20404, 20103, 20106, 20108:
				id := n.data.ID
				if id == 27024 && !original[n.point] {
					continue
				}
				if a, ok := huntApproach(p.geo, n); ok && (actors[id] == nil || n.id < actors[id].id) {
					actors[id] = n
					approach[id] = a
				}
			case 30417, 30039, 30031, 30332, 30289, 30037, 30379, 20775, 20030, 20038:
				if n.data.ID == 30039 && n.data.Type != "Guard" {
					t.Fatal("wrong Gilbert type")
				}
				if n.data.ID == giver && giver != 30039 {
					if n.data.Type != "VillageMasterPriest" {
						t.Fatal("wrong priest type")
					}
					must(n.data.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"))
				}
				if actors[n.data.ID] == nil || actors[n.data.ID].id > n.id {
					actors[n.data.ID] = n
				}
			}
		}
	}
	if giver == 30039 {
		for _, id := range spiders {
			if actors[id] == nil {
				t.Fatal("no visible and reachable spider", id)
			}
			t.Logf("spider %d: approach %v to spawn %v", id, approach[id], actors[id].point)
		}
	}
	if giver == 30289 || giver == 30031 {
		if actors[hunt] == nil {
			t.Fatal("no visible and reachable spawn", hunt)
		}
		t.Logf("approach %v to loaded spawn %v", approach[hunt], actors[hunt].point)
	}
	for _, id := range []int32{30417, 30332, giver, 30379, 20775, hunt, 20038} {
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
		pos := n.point
		if a, ok := approach[n.data.ID]; ok {
			pos = a
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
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
	type job struct {
		id, mob, item, coin int32
		quota               int
	}
	jobs := []job{{30332, 20775, 1169, 1162, 10}, {30037, 20030, 1175, 1165, 20}, {30379, 20038, 1173, 1164, 20}}
	if giver == 30289 {
		jobs[1] = job{30289, 27024, 1171, 1163, 12}
	}
	if giver == 30031 {
		jobs = []job{{30031, 20404, 1179, 1167, 10}}
	}
	if giver == 30039 {
		jobs = []job{{30039, 20103, 1177, 1166, 20}}
	}
	for i, h := range jobs {
		if single {
			n := actors[h.mob]
			near(n)
			must(s.land(n, now, n.health(now, 0)))
			if s.count(h.item) != 0 {
				t.Fatal("trophy without quest mark")
			}
		}
		offset := 0
		if h.id == 30289 {
			visit(h.id, 1, 2, 3)
			offset = 1
		} else {
			visit(h.id, 1, 2)
		}
		visit(h.id, 3+offset)
		n := actors[h.mob]
		for k := 0; k < h.quota; k++ {
			if h.id == 30039 {
				n = actors[spiders[k%len(spiders)]]
			}
			near(n)
			now = now.Add(n.respawn + time.Second)
			hp := n.health(now, 0)
			if hp <= 0 {
				t.Fatal("failed respawn", h.mob)
			}
			if h.id == giver && k == 0 {
				roll = 5
				if h.id == 30031 || h.id == 30039 {
					roll = 4
				}
				must(s.land(n, now, hp))
				roll--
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
				t.Fatal("bad drop", n.data.ID, k)
			}
			if (single && k+1 == h.quota-1) || (h.id == 30289 && k+1 == 10) {
				login()
				visit(h.id, 3+offset)
				if s.count(h.coin) != 0 || s.count(h.item-1) != 1 || int(s.count(h.item)) != k+1 {
					t.Fatal("premature exchange", h.id)
				}
			}
			if k == 4 {
				login()
				if s.count(h.item) != 5 {
					t.Fatal("relogin")
				}
			}
		}
		if single {
			now = now.Add(n.respawn + time.Second)
			near(n)
			must(s.land(n, now, n.health(now, 0)))
		}
		if int(s.count(h.item)) != h.quota || s.count(h.coin) != 0 {
			t.Fatal("incorrect inventory before exchange", h.id)
		}
		visit(h.id, 4+offset)
		if h.id == 30289 || single {
			login()
			// Each quest mark immediately precedes its trophy in the CT0 item table.
			if s.count(h.item-1) != 0 || s.count(h.item) != 0 || s.count(h.coin) != 1 {
				t.Fatal("invalid quest exchange", h.id)
			}
		}
		visit(h.id, 5+offset)
		if s.count(h.coin) != 1 || s.count(h.item) != 0 {
			t.Fatal("coin", i)
		}
	}
	if single {
		login()
		if s.count(jobs[0].coin) != 1 || s.count(1161) != 0 || s.count(1271) != 1 {
			t.Fatal("invalid persisted coin reward")
		}
		return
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
