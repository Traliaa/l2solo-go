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

// Isolate the 07a branch between Karukia and Kasman. The earlier leader
// deaths enter at the quest callback. The three 27054 fights run via pulse.
func TestOrcRaiderObjectiveCT0(t *testing.T) {
	root, dsn := os.Getenv("QA_TUTORIAL_DATA"), os.Getenv("TEST_TUTORIAL_DB")
	if root == "" || dsn == "" {
		t.Skip("requires disposable CT0 tutorial database")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	must(err)
	defer func() { must(db.Close()) }()
	var database string
	must(db.QueryRowContext(ctx, "SELECT current_database()").Scan(&database))
	if database != "ct0_tutorial" {
		t.Fatal("requires isolated database")
	}
	g := &Game{db: db, q: storage.New(db)}
	g.server.ID = 1
	g.report.OrcPaths = true
	dir := filepath.Join(root, "data")
	classes, err := loadRoster(root, 81)
	must(err)
	curve, err := loadExperience(root)
	must(err)
	g.experience = curve
	base := classes[44]
	base.curve, base.mods = curve, &statMods{}
	g.classes, g.mods = roster{44: base}, base.mods
	must(g.loadEquipment(root))
	var doc templateXML
	must(readDataXML(filepath.Join(dir, "stats/players/templates/1stClass/OrcRaider.xml"), &doc))
	raider, err := doc.build(template{class: 45, race: base.race}, curve.Max)
	must(err)
	raider.curve, raider.mods, raider.points = curve, g.mods, nil
	g.classes[45] = raider
	for _, id := range elvenItems[414] {
		d, e := g.readItem(root, id)
		must(e)
		g.defs[id] = d
	}
	g.geo, err = parseRegion(flatMap(spawnZ))
	must(err)
	pos := point{spawnX, spawnY, spawnZ}
	read := func(file string) string { b, e := os.ReadFile(file); must(e); return string(b) }
	g.stories = stories{"noquest": read(filepath.Join(dir, "html/noquest.htm"))}
	g.pathPages = map[string]string{}
	g.orcPages = map[int32]map[string]string{414: {}}
	files, err := filepath.Glob(filepath.Join(dir, "scripts/quests", raiderName, "*.htm"))
	must(err)
	for _, file := range files {
		g.orcPages[414][filepath.Base(file)] = read(file)
	}
	const owner = "w1_starter_23"
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
	must(err)
	defer func() {
		for _, stmt := range []string{"DELETE FROM interlude_characters WHERE owner_name=$1", "DELETE FROM player_accounts WHERE username=$1"} {
			if _, e := db.ExecContext(ctx, stmt, owner); e != nil {
				t.Error(e)
			}
		}
	}()
	created, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: "RaiderRoute", ClassID: 44, PosX: pos.x, PosY: pos.y, PosZ: pos.z, StarterBar: json.RawMessage("[]")})
	must(err)
	if created != 1 {
		t.Fatal("fixture creation")
	}
	var s *play
	var party huntingParty
	campus := &courseMap{racial: true, populationSecond: true, byID: map[int32][]*npc{}}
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
		party = huntingParty{members: []*play{s}, campus: campus, home: pos}
	}
	login()
	defer func() { s.leave() }()
	trainFirstTransfer(t, s, dir)
	login()
	must(s.fighterEvent(414, pathEvent{30570, raiderScript + "30570-05.htm", 0}, nil))
	for range 10 {
		must(s.fighterEvent(414, pathEvent{27045, pathKill, 0}, nil))
	}
	if s.journal[414] != 2 || s.count(1580) != 10 {
		t.Fatal("leader credit")
	}
	g.npcs = cells{}
	s.visible = map[int32]*npc{}
	register := func(n *npc) {
		campus.byID[n.data.ID] = append(campus.byID[n.data.ID], n)
		k := cellID(n.point)
		g.npcs[k] = append(g.npcs[k], n)
	}
	for _, id := range []int32{30570, 30501} {
		html := read(filepath.Join(dir, "html/trainer", fmt.Sprintf("%d.htm", id)))
		register(&npc{id: 70000 + id, point: pos, data: &npcData{ID: id, Type: "Folk", pages: map[int]string{0: html}}})
	}
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats/npcs/27000-27099.xml"))
	must(err)
	for _, d := range rows {
		if d.ID != 27054 {
			continue
		}
		for i := range int32(3) {
			n := lessonMob(s, 810900+i, 0, 1100+i*100)
			n.data.ID, n.data.Level, n.data.Reward = d.ID, d.Level, d.Reward
			n.hp, n.maxHP = 1, 1
			g.mobiles = append(g.mobiles, n)
			register(n)
		}
	}
	targets := campus.byID[27054]
	if len(targets) != 3 {
		t.Fatal("missing CT0 target")
	}
	login()
	now := time.Now()
	party.trip = party.chooseCourse(now)
	if party.trip == nil || !party.trip.profession || party.trip.target.data.ID != 30570 || len(party.trip.step.commands) != 2 || party.trip.step.commands[1] != raiderScript+"30570-07a.htm" {
		t.Fatal("wrong branch", party.trip)
	}
	pulse := func() { t.Helper(); now = now.Add(250 * time.Millisecond); must(party.pulse(now)) }
	pulse()
	if s.journal[414] != 3 || s.count(1589) != 1 || s.count(1590) != 1 || party.trip == nil || party.trip.target != targets[0] {
		t.Fatal("07a did not lead to first target", s.journal[414], party.trip)
	}
	for i, roll := range []int{2, 1, 0} {
		calls := 0
		s.pathDraw = func(limit int) int {
			if limit != 10 {
				t.Fatal("wrong roll", limit)
			}
			calls++
			return roll
		}
		for j := 0; j < 240 && targets[i].hp > 0; j++ {
			pulse()
			if party.trip == nil || party.trip.back {
				break
			}
		}
		if calls != 1 || targets[i].hp != 0 || s.count(1591) != int32(i) || position(s.selected) == pos {
			t.Fatal("hunt", i, calls, targets[i].hp, s.count(1591), position(s.selected), party.trip)
		}
		wanted := campus.byID[30501][0]
		if i < 2 {
			wanted = targets[i+1]
		}
		for j := 0; j < 30 && party.trip != nil && party.trip.target != wanted; j++ {
			pulse()
		}
		if party.trip == nil || party.trip.back || party.trip.target != wanted {
			t.Fatal("next target", i, party.trip)
		}
		if i == 1 {
			must(s.savePosition(ctx))
			login()
			party.trip = party.chooseCourse(now)
			if s.journal[414] != 3 || s.count(1591) != 1 || party.trip == nil || party.trip.target != wanted {
				t.Fatal("resume", party.trip)
			}
		}
	}
	if s.journal[414] != 4 || s.count(1592) != 0 {
		t.Fatal("early proof")
	}
	for j := 0; j < 240 && s.count(1592) == 0; j++ {
		pulse()
	}
	if s.journal[414] != 0 || s.count(1592) != 1 || s.count(1591) != 0 || distance3(position(s.selected), pos) > 220 {
		t.Fatal("Kasman return", s.journal[414], position(s.selected))
	}
}
