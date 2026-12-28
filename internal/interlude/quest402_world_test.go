package interlude

import (
	"errors"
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

func TestKnightFourCoinsPostgres(t *testing.T) { testKnightPath(t, fourKnightJobs) }
func TestKnightFiveCoinsPostgres(t *testing.T) { testKnightPath(t, fiveKnightJobs) }
func TestKnightSixCoinsPostgres(t *testing.T)  { testKnightPath(t, allKnightJobs) }

const (
	fourKnightJobs = 4
	fiveKnightJobs = 5
	allKnightJobs  = 6
)

type knightJob struct {
	id, mob, item, coin int32
	quota               int
}

func knightJobs(route int32) []knightJob {
	bathis := knightJob{30332, 20775, 1169, 1162, 10}
	levian := knightJob{30037, 20030, 1175, 1165, 20}
	bezique := knightJob{30379, 20038, 1173, 1164, 20}
	raymond := knightJob{30289, 27024, 1171, 1163, 12}
	biotin := knightJob{30031, 20404, 1179, 1167, 10}
	gilbert := knightJob{30039, 20103, 1177, 1166, 20}
	switch route {
	case fourKnightJobs, fiveKnightJobs, allKnightJobs:
		return []knightJob{bathis, levian, bezique, raymond, biotin, gilbert}[:route]
	case raymond.id:
		return []knightJob{bathis, raymond, bezique}
	case levian.id:
		return []knightJob{bathis, levian, bezique}
	case gilbert.id:
		return []knightJob{gilbert}
	case biotin.id:
		return []knightJob{biotin}
	default:
		panic("unknown knight job")
	}
}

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

func testKnightPath(t *testing.T, route int32) {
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
	jobs := knightJobs(route)
	pages, err := loadKnightPages(dir, jobs)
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
	spiders := [...]int32{20103, 20106, 20108}
	required := map[int32]bool{30417: true, 30332: true}
	for _, job := range jobs {
		required[job.id], required[job.mob] = true, true
		if job.id == 30039 {
			for _, id := range spiders {
				required[id] = true
			}
		}
	}
	original := map[point]bool{}
	if required[27024] {
		var doc spawnList
		must(readDataXML(filepath.Join(root, "data", "spawns", "Others", "19_22.xml"), &doc))
		for _, group := range doc.Groups {
			for _, row := range group.NPCs {
				if row.ID == 27024 && row.X != nil && row.Y != nil && row.Z != nil {
					original[point{*row.X, *row.Y, *row.Z}] = true
				}
			}
		}
	}
	must(p.loadWorldNPCs(root, func(id int32) bool {
		return required[id] && knightHunt(id)
	}))
	actors := map[int32]*npc{}
	approach := map[int32]point{}
	for _, group := range p.npcs {
		for _, n := range group {
			if !required[n.data.ID] {
				continue
			}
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
				if n.data.ID == 30031 || n.data.ID == 30289 || n.data.ID == 30037 {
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
	for id := range required {
		if a, ok := approach[id]; ok {
			t.Logf("NPC %d approach %v to spawn %v", id, a, actors[id].point)
		}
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
	session := func() (*play, *route402) {
		conn := open()
		q := storage.New(conn)
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
		must(s.loadBags(ctx))
		s.enter()
		if s.knight != nil {
			t.Fatal("registered by default")
		}
		saved, e := j.Load(ctx, conn)
		must(e)
		r := &route402{j: j, saved: saved, pages: pages, draw: func() int { return roll }}
		s.knight = r
		return s, r
	}
	login := func() {
		if s != nil {
			s.leave()
		}
		s, r = session()
	}
	login()
	defer func() { s.leave() }()
	place := func(s *play, n *npc) {
		s.target = n.id
		s.visible = map[int32]*npc{n.id: n}
		pos := n.point
		if a, ok := approach[n.data.ID]; ok {
			pos = a
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
		s.actor.here.Store(&presence{position(s.selected), s.base().level})
	}
	near := func(n *npc) { place(s, n) }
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
	for i, h := range jobs {
		checkLimit := h.id == 30031 || h.id == 30039
		if checkLimit {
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
			if h.id != 30332 && h.id != 30379 && k == 0 {
				roll = 5
				if checkLimit {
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
			if (checkLimit && k+1 == h.quota-1) || (h.id == 30289 && k+1 == 10) {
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
		if checkLimit {
			now = now.Add(n.respawn + time.Second)
			near(n)
			must(s.land(n, now, n.health(now, 0)))
		}
		if int(s.count(h.item)) != h.quota || s.count(h.coin) != 0 {
			t.Fatal("incorrect inventory before exchange", h.id)
		}
		visit(h.id, 4+offset)
		if h.id == 30289 || checkLimit {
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
	if len(jobs) == 1 {
		login()
		if s.count(jobs[0].coin) != 1 || s.count(1161) != 0 || s.count(1271) != 1 {
			t.Fatal("invalid persisted coin reward")
		}
		return
	}
	login()
	before := r.saved
	wantSP := int32(1500)
	for _, job := range jobs {
		if s.count(job.coin) != 1 {
			t.Fatal("missing coin", job.coin)
		}
	}
	if s.count(1271) != 1 || s.count(1161) != 0 {
		t.Fatal("invalid pre-exchange inventory")
	}
	switch len(jobs) {
	case allKnightJobs:
		wantSP = 7260
		other, second := session()
		defer other.leave()
		if second.saved != before {
			t.Fatal("sessions saw different quest states")
		}
		for _, player := range []*play{s, other} {
			place(player, actors[30417])
			must(player.talk(actors[30417], 0))
		}
		raceKnightExchange(t, s, other, pages["30417-12.htm"])
	case fourKnightJobs, fiveKnightJobs:
		wantSP = 3420
		if len(jobs) == fiveKnightJobs {
			wantSP = 5340
		}
		// Continue collecting first. Neither this choice nor an old link may settle the quest.
		visit(30417, 11, 15)
		click(knightScript + "30417-13.htm")
		login()
		if r.saved != before {
			t.Fatal("continuation changed the saved quest or reward")
		}
		visit(30417, 11)
		click(knightScript + "30417-14.htm")
		if r.saved != before {
			t.Fatal("accepted the three-coin link")
		}
		visit(30417, 11, 13)
		if s.count(1161) != 1 || r.saved.XP != before.XP+3200 || r.saved.SP != before.SP+wantSP {
			t.Fatal("wrong confirmation payout", r.saved)
		}
		click(knightScript + "30417-13.htm")
	default:
		visit(30417, 10, 14)
		click(knightScript + "30417-14.htm")
	}
	login()
	for coin := int32(1162); coin <= 1167; coin++ {
		if s.count(coin) != 0 {
			t.Fatal("retained coin", coin)
		}
	}
	if s.count(1161) != 1 || s.count(1271) != 0 || r.saved.XP != before.XP+3200 || r.saved.SP != before.SP+wantSP {
		t.Fatal("payout", r.saved)
	}
	visit(30417, 1)
	click(knightScript + "30417-05.htm")
	if s.page != pages["30417-04.htm"] {
		t.Fatal("missing proof dialog")
	}
	click(knightScript + "30417-14.htm")
	click(knightScript + "30417-13.htm")
	after, e := j.Load(ctx, db)
	must(e)
	if after != r.saved {
		t.Fatal("repeat payout")
	}
}

// Both handlers have read the six coins on independent connections before the race.
func raceKnightExchange(t *testing.T, first, second *play, success string) {
	t.Helper()
	start := make(chan struct{})
	type result struct {
		s   *play
		err error
	}
	done := make(chan result, 2)
	for _, s := range []*play{first, second} {
		go func() { <-start; done <- result{s, s.process(s.ctx, packet{0x21}.text("Script"))} }()
	}
	close(start)
	a, b := <-done, <-done
	if a.err != nil {
		a, b = b, a
	}
	if a.err != nil || !errors.Is(b.err, errKnightRejected) || a.s.page != success || b.s.page == success {
		t.Fatalf("expected one successful conversation and one stale request: %v / %v", a.err, b.err)
	}
	if a.s.count(q402.Proof) != 1 || a.s.count(q402.Esquire) != 0 || a.s.selected.Xp != b.s.selected.Xp+3200 || a.s.selected.Sp != b.s.selected.Sp+7260 {
		t.Fatal("incorrect immediate six-coin payout")
	}
	if err := a.s.process(a.s.ctx, packet{0x21}.text("Script")); err != nil {
		t.Fatal(err)
	}
}
