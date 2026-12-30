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
	t.Setenv("CT0_QUEST402_DIR", dir)
	p, err := loadGamePack(root, "")
	must(err)
	pages := p.knightPages
	spiders := [...]int32{20103, 20106, 20108}
	required := map[int32]bool{30653: true, 30417: true, 30332: true, 30066: true, 30010: true}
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
			default:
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
	initialXP := p.experience.ToLevel[19]
	if route == allKnightJobs {
		initialXP = p.experience.ToLevel[20]
	}
	if route == fiveKnightJobs {
		// Enter one XP below 20; the threshold must be crossed by combat.
		initialXP = p.experience.ToLevel[20] - 1
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=0 WHERE object_id=$1", c.id, initialXP)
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
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0]}
		must(s.loadBags(ctx))
		must(s.process(ctx, packet{3}))
		r := s.knight
		if r == nil || s.journal[402] != int32(s.count(1271)) {
			t.Fatal("missing live knight journal")
		}
		r.draw = func() int { return roll }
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
		if s.page == beziqueMenu {
			click("Script")
		}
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
	promote := func() {
		near(actors[30066])
		must(s.talk(actors[30066], 0))
		click("Script ElfHumanFighterChange1")
		click("Script ElfHumanFighterChange1 30066-05.htm")
		click("Script ElfHumanFighterChange1 4")
	}
	if route == fiveKnightJobs && s.base().level != 19 {
		t.Fatal("expected Human Fighter 19")
	}
	if route == allKnightJobs {
		promote()
		if s.selected.ClassID != 0 || s.count(8869) != 0 || s.page != p.fighters[30066].pages["30066-28.htm"] {
			t.Fatal("missing proof check")
		}
		visit(30417, 1, 5, 6, 7, 8)
		visit(30332, 1, 2)
		must(s.process(ctx, packet{0x64}.ints(402)))
		login()
		if s.count(1271) != 0 || s.count(1168) != 0 || s.journal[402] != 0 {
			t.Fatal("abandoned quest retained")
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
	if s.count(1271) != 1 || s.journal[402] != 1 {
		t.Fatal("missing mark")
	}
	visit(30653, 1)
	land := func(n *npc, damage int32) {
		t.Helper()
		must(s.land(n, now, damage))
		before := r.saved
		must(s.knightTick(now.Add(2499 * time.Millisecond)))
		if r.saved != before {
			t.Fatal("early quest kill")
		}
		now = now.Add(2500 * time.Millisecond)
		if route == fiveKnightJobs && n.data.ID == 20775 && len(r.pending) > 0 && before.Count(1169) == 0 {
			// Simulate death during the delay after the first killing blow.
			hp := s.health
			defer func() { s.health = hp }()
			s.health = 0
		}
		must(s.knightTick(now))
	}
	for i, h := range jobs {
		checkLimit := h.id == 30031 || h.id == 30039
		if checkLimit {
			n := actors[h.mob]
			near(n)
			land(n, n.health(now, 0))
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
				land(n, hp)
				roll--
				if s.count(h.item) != 0 {
					t.Fatal("failed roll awarded item")
				}
				now = now.Add(n.respawn + time.Second)
				hp = n.health(now, 0)
			}
			land(n, hp-1)
			if int(s.count(h.item)) != k {
				t.Fatal("nonlethal hit")
			}
			land(n, 1)
			land(n, 1)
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
			if route == fiveKnightJobs && h.id == 30332 && k == 0 {
				login()
				if s.base().level != 20 || s.journal[402] != 1 || s.count(1168) != 1 || s.count(1169) != 1 || r.saved.Count(1169) != 1 {
					t.Fatal("Bathis progress at level 20", s.base().level, r.saved)
				}
				visit(30332, 3)
			}
			if k == 4 {
				login()
				if s.count(h.item) != 5 {
					t.Fatal("relogin")
				}
			}
		}
		if checkLimit || route == fiveKnightJobs && h.id == 30332 {
			now = now.Add(n.respawn + time.Second)
			near(n)
			land(n, n.health(now, 0))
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
	if route == fiveKnightJobs {
		if s.base().level < 20 {
			t.Fatal("combat did not reach level 20")
		}
		promote()
		login()
		if s.selected.ClassID != 4 || s.count(1161) != 0 || s.count(8869) != 15 {
			t.Fatal("level 19 to Knight failed")
		}
	}
	if route == allKnightJobs {
		promote()
		if s.knight.saved.Count(q402.Proof) != 0 || s.knight.saved.Class != 4 {
			t.Fatal("stale knight snapshot after transfer")
		}
		if s.selected.ClassID != 4 || s.count(1161) != 0 || s.count(8869) != 15 || s.page != p.fighters[30066].pages["30066-27.htm"] {
			t.Fatal("failed Knight promotion")
		}
		click("Script ElfHumanFighterChange1 4")
		login()
		if s.selected.ClassID != 4 || s.count(1161) != 0 || s.count(8869) != 15 || s.journal[402] != 0 {
			t.Fatal("promotion not persisted")
		}
		visit(30417, 1)
		click(knightScript + "30417-05.htm")
		if s.page != pages["30417-02a.htm"] {
			t.Fatal("knight may not restart")
		}
		near(actors[30010])
		must(s.talk(actors[30010], 0))
		click(fmt.Sprintf("npc_%d_SkillList", s.target))
		beforeSP := s.selected.Sp
		must(s.learn(packet{0x6c}.ints(153, 1, 0)))
		login()
		if beforeSP-s.selected.Sp != 4700 || len(s.learned) != 1 {
			t.Fatal("knight training")
		}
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
	if a.s.page != success {
		a, b = b, a
	}
	if a.err != nil || b.err != nil || b.s.page != "" || a.s.page != success || b.s.page == success {
		t.Fatalf("expected one successful conversation and one stale request: %v / %v", a.err, b.err)
	}
	if a.s.count(q402.Proof) != 1 || a.s.count(q402.Esquire) != 0 || a.s.selected.Xp != b.s.selected.Xp+3200 || a.s.selected.Sp != b.s.selected.Sp+7260 {
		t.Fatal("incorrect immediate six-coin payout")
	}
	if err := a.s.process(a.s.ctx, packet{0x21}.text("Script")); err != nil {
		t.Fatal(err)
	}
}

func TestKnightIncompletePages(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadKnightPages(dir); err == nil {
		t.Fatal("accepted missing pages")
	}
}

func TestKnightDelayAndOwnership(t *testing.T) {
	now := time.Now()
	r := &route402{j: q402.Journal{Owner: "fighter", Character: 1}, pending: []knightKill{{now, 27024}}}
	s := &play{inside: true, user: "fighter", knight: r, selected: &storage.InterludeCharacter{ObjectID: 1, OwnerName: "fighter"}}
	s.actor = &participant{id: 2, owner: s.user}
	s.health = 1
	if err := s.knightTick(now.Add(-time.Millisecond)); err != nil || len(r.pending) != 1 {
		t.Fatal("early delivery", err)
	}
	if r.owns(s) {
		t.Fatal("other character accepted")
	}
	if err := s.knightTick(now); err != nil || len(r.pending) != 0 {
		t.Fatal("foreign event retained", err)
	}
	s.actor.id = 1
	s.health = 0
	if !r.sameSession(s) || r.owns(s) {
		t.Fatal("kill credit and live dialogue must use distinct health checks")
	}
	s.selected.OwnerName = "other"
	if r.sameSession(s) {
		t.Fatal("changed owner accepted")
	}
	s.selected.OwnerName = s.user
	s.knight = &route402{j: r.j}
	if r.sameSession(s) {
		t.Fatal("event survived session replacement")
	}
}
