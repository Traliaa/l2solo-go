package interlude

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Isolated admission scenario. Only the initial level and the defeat events
// are fixtures. Never create proof items, edit quest state or set a promotion.
func TestOrdinaryKnightTransferCT0(t *testing.T) {
	root, dsn := os.Getenv("QA_TUTORIAL_DATA"), os.Getenv("TEST_TUTORIAL_DB")
	if root == "" || dsn == "" {
		t.Skip("requires disposable CT0 tutorial database")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("pgx", dsn)
	must(err)
	defer db.Close()
	var name string
	must(db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name))
	if name != "ct0_tutorial" {
		t.Fatal("requires isolated database")
	}
	g := &Game{db: db, q: storage.New(db)}
	g.server.ID = 1
	g.report.KnightQuest = true
	g.report.FighterPaths = true
	dir := filepath.Join(root, "data")
	classes, err := loadRoster(root, 81)
	must(err)
	curve, err := loadExperience(root)
	must(err)
	g.experience = curve
	base := classes[0]
	base.curve, base.mods = curve, &statMods{}
	g.classes, g.mods = roster{0: base}, base.mods
	must(g.loadEquipment(root))
	var doc templateXML
	must(readDataXML(filepath.Join(dir, "stats/players/templates/1stClass/HumanKnight.xml"), &doc))
	knight, err := doc.build(template{class: 4}, curve.Max)
	must(err)
	knight.curve, knight.mods = curve, g.mods
	knight.points = nil
	g.classes[4] = knight
	must(g.loadKnightItems(root))
	for _, id := range []int32{1161, 8869} {
		d, e := g.readItem(root, id)
		must(e)
		g.defs[id] = d
	}
	g.knightPages, err = loadKnightPages(filepath.Join(dir, "scripts/quests", knightName))
	must(err)
	menu, err := fighterSteps[0].menu(dir, 30288)
	must(err)
	g.fighters = map[int32]fighterMenu{30288: menu}
	g.geo, err = parseRegion(flatMap(-4000))
	must(err)
	pos := point{regionX + 128, regionY + 128, -4000}
	campus := &courseMap{racial: true, knight: true, byID: map[int32][]*npc{}}
	visible := map[int32]*npc{}
	for id, folder := range map[int32]string{30417: "default", 30332: "guard", 30289: "villagemaster", 30379: "guard", 30288: "villagemaster"} {
		page, e := os.ReadFile(filepath.Join(dir, "html", folder, fmt.Sprintf("%d.htm", id)))
		must(e)
		kind := "Folk"
		switch id {
		case 30332, 30379:
			kind = "Guard"
		case 30289:
			kind = "VillageMasterPriest"
		case 30288:
			kind = "VillageMasterFighter"
		}
		n := &npc{id: 70000 + id, point: pos, data: &npcData{ID: id, Type: kind, pages: map[int]string{0: string(page)}}}
		campus.byID[id] = []*npc{n}
		visible[n.id] = n
	}
	const owner = "w1_starter_25"
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
	must(err)
	defer func() {
		if _, e := db.Exec("DELETE FROM interlude_characters WHERE owner_name=$1", owner); e != nil {
			t.Error(e)
		}
		if _, e := db.Exec("DELETE FROM player_accounts WHERE username=$1", owner); e != nil {
			t.Error(e)
		}
	}()
	created, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: "PathKnight", ClassID: 0, PosX: pos.x, PosY: pos.y, PosZ: pos.z, StarterBar: json.RawMessage("[]")})
	must(err)
	if created != 1 {
		t.Fatal("fixture creation")
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE owner_name=$1 AND class_id=0", owner, curve.ToLevel[20])
	must(err)
	var s *play
	var party huntingParty
	login := func() {
		t.Helper()
		if s != nil {
			s.leave()
		}
		s = &play{game: g, ctx: ctx, user: owner, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.publishPeer()
		s.visible = visible
		party = huntingParty{members: []*play{s}, campus: campus, home: pos}
	}
	login()
	defer func() { s.leave() }()
	now := time.Now()
	visit := func(id int32) {
		t.Helper()
		now = now.Add(12 * time.Second)
		if busy, e := party.coursePulse(now); e != nil || !busy || s.target != 70000+id {
			t.Fatal("visit", id, s.target, s.journal[402], s.careerStep(campus).npc, e)
		}
	}
	visit(30417)
	if s.count(1271) != 1 {
		t.Fatal("no esquire", s.journal[402])
	}
	login()
	for _, j := range knightJobs(30289) {
		visit(j.id)
		if s.count(j.item-1) != 1 {
			t.Fatal("assignment", j.id, s.careerStep(campus).commands)
		}
		for i := 0; i < 200 && s.count(j.item) < int32(j.quota); i++ {
			step := s.careerStep(campus)
			if len(step.mobs) == 0 || step.mobs[0] != j.mob {
				t.Fatal("objective", j.id, step.mobs)
			}
			before := s.count(j.item)
			due := now.Add(2500 * time.Millisecond)
			s.knight.pending = append(s.knight.pending, knightKill{due, j.mob})
			must(s.knightTick(due.Add(-time.Millisecond)))
			if s.count(j.item) != before {
				t.Fatal("early credit", j.id)
			}
			must(s.knightTick(due))
			after := s.count(j.item)
			must(s.knightTick(due))
			if after < before || after > before+1 || after != s.count(j.item) {
				t.Fatal("duplicate defeat", j.id)
			}
			now = due
		}
		if s.count(j.item) != int32(j.quota) {
			t.Fatal("quota", j.id, s.count(j.item))
		}
		login()
		visit(j.id)
		if s.count(j.coin) != 1 || s.count(j.item) != 0 || s.count(j.item-1) != 0 {
			t.Fatal("coin", j.id, s.count(j.coin))
		}
		login()
	}
	visit(30417)
	if s.count(1161) != 1 || s.count(1271) != 0 || s.count(1162)+s.count(1163)+s.count(1164) != 0 {
		t.Fatal("proof", s.count(1161), s.journal[402])
	}
	login()
	visit(30288)
	login()
	if s.selected.ClassID != 4 || s.count(1161) != 0 || s.count(8869) != 15 || s.careerStep(campus).npc != 0 {
		t.Fatal("transfer", s.selected.ClassID, s.count(1161), s.count(8869))
	}
}
