package interlude

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type extraPath struct {
	quest, parent, child, proof, sp, master int32
	name, script, choice, change            string
}

// Scripted events with ordinary slot names to check the plan before and after transfer.
func TestAdditionalTransferCT0(t *testing.T) {
	for _, tc := range []extraPath{
		{401, 0, 1, 1145, 1500, 30288, "Warrior", "Script ElfHumanFighterChange1", "02.htm", "1"},
		{403, 0, 7, 1190, 1500, 30288, "Rogue", "Script ElfHumanFighterChange1", "08.htm", "7"},
		{408, 25, 26, 1230, 1890, 30037, "ElvenWizard", levianScript, "09.htm", "26"},
		{409, 25, 29, 1235, 1130, 30037, "ElvenOracle", levianScript, "12.htm", "29"},
		{412, 38, 39, 1261, 1650, 30290, "DarkWizard", darkScript, "09.html", "2"},
		{413, 38, 42, 1270, 3120, 30290, "ShillienOracle", darkScript, "12.html", "3"},
		{415, 44, 47, 1615, 1500, 30500, "OrcMonk", orcScript, "04.htm", "47"},
		{416, 49, 50, 1631, 2600, 30500, "OrcShaman", orcScript, "07.htm", "50"},
		{417, 53, 54, 1642, 7080, 30498, "Scavenger", warehouseScript, "02.htm", "54"},
	} {
		t.Run(fmt.Sprint(tc.quest), func(t *testing.T) { tc.check(t) })
	}
}

func (tc extraPath) check(t *testing.T) {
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
	dir := filepath.Join(root, "data")
	classes, err := loadRoster(root, 81)
	must(err)
	curve, err := loadExperience(root)
	must(err)
	g.experience = curve
	base := classes[tc.parent]
	base.curve, base.mods = curve, &statMods{}
	g.classes, g.mods = roster{tc.parent: base}, base.mods
	must(g.loadEquipment(root))
	var doc templateXML
	must(readDataXML(filepath.Join(dir, "stats/players/templates/1stClass/"+tc.name+".xml"), &doc))
	child, err := doc.build(template{class: tc.child, race: base.race}, curve.Max)
	must(err)
	child.curve, child.mods, child.points = curve, g.mods, nil
	g.classes[tc.child] = child
	items := elvenItems[tc.quest]
	if len(items) == 0 {
		first, count := pathRange(tc.quest)
		for i := range count {
			items = append(items, first+int32(i))
		}
	}
	for _, id := range append([]int32{8869}, items...) {
		d, e := g.readItem(root, id)
		must(e)
		g.defs[id] = d
	}
	g.geo, err = parseRegion(flatMap(-4000))
	must(err)
	pos := point{regionX + 128, regionY + 128, -4000}
	n := tc.masterNPC(t, g, dir, pos)
	slot := map[int32]int{401: 4, 403: 22, 408: 10, 409: 19, 412: 11, 413: 20, 415: 17, 416: 12, 417: 9}[tc.quest]
	owner := fmt.Sprintf("w1_starter_%d", slot)
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
	must(err)
	defer func() {
		for _, stmt := range []string{"DELETE FROM interlude_characters WHERE owner_name=$1", "DELETE FROM player_accounts WHERE username=$1"} {
			if _, e := db.ExecContext(ctx, stmt, owner); e != nil {
				t.Error(e)
			}
		}
	}()
	created, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: tc.name, ClassID: tc.parent, PosX: pos.x, PosY: pos.y, PosZ: pos.z, StarterBar: json.RawMessage("[]")})
	must(err)
	if created != 1 {
		t.Fatal("fixture creation")
	}
	var s *play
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
		s.visible = map[int32]*npc{n.id: n}
	}
	login()
	defer func() { s.leave() }()
	campus := &courseMap{racial: true, extended: true, normalPaths: true, byID: map[int32][]*npc{tc.master: {n}}}
	first, second := s.normalProfession(campus)
	if first != tc.child || second == 0 {
		t.Fatal("unexpected initial plan", first, second)
	}
	verifyPlan := func() {
		t.Helper()
		if f, next := s.normalProfession(campus); f != first || next != second || campus.starterFor(next) != tc.parent {
			t.Fatal("lost profession plan after reentry", f, next)
		}
	}
	trainFirstTransfer(t, s, dir)
	login()
	if s.base().level != 20 || s.selected.ClassID != tc.parent || s.count(tc.proof) != 0 || s.count(8869) != 0 {
		t.Fatal("training or initial inventory")
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	step := dialog(tc.master, tc.script, fmt.Sprintf("%s %d-%s", tc.script, tc.master, tc.choice), tc.script+" "+tc.change)
	visit := func() { t.Helper(); must(s.visitCourse(n, step, time.Now())) }
	visit()
	if s.selected.ClassID != tc.parent || s.count(8869) != 0 {
		t.Fatal("early transfer")
	}
	tc.runEvents(t, func() *play { return s }, login)
	login()
	check := func(class, proof, coupons int32) {
		t.Helper()
		if s.journal[tc.quest] != 0 || s.selected.ClassID != class || s.count(tc.proof) != proof || s.count(8869) != coupons || s.selected.Xp != xp+3200 || s.selected.Sp != sp+tc.sp {
			t.Fatal("transfer", tc.quest, s.journal[tc.quest], s.selected.ClassID, s.count(tc.proof), s.count(8869), s.selected.Xp-xp, s.selected.Sp-sp, s.page)
		}
	}
	check(tc.parent, 1, 0)
	planned := s.careerStep(campus)
	if planned.npc != tc.master || !slices.Equal(planned.commands, step.commands) || s.careerObjective(campus, 19).npc != 0 {
		t.Fatal("planner failed to resume hand-in", planned.npc, planned.commands)
	}
	step = planned
	verifyPlan()
	visit()
	check(tc.child, 0, 15)
	verifyPlan()
	cmd := packet{0x21}.text(tc.script + " " + tc.change)
	must(s.process(ctx, cmd))
	login()
	must(s.process(ctx, cmd))
	login()
	check(tc.child, 0, 15)
	verifyPlan()
}

func (tc extraPath) masterNPC(t *testing.T, g *Game, dir string, pos point) *npc {
	t.Helper()
	read := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	g.stories = stories{"noquest": read(filepath.Join(dir, "html/noquest.htm"))}
	root := read(filepath.Join(dir, "html/villagemaster", fmt.Sprintf("%d.htm", tc.master)))
	script := strings.TrimPrefix(tc.script, "Script ")
	files, err := filepath.Glob(filepath.Join(dir, "scripts/village_master", script, fmt.Sprintf("%d-*.htm*", tc.master)))
	if err != nil || len(files) == 0 {
		t.Fatal("master", tc.master, err)
	}
	pages := map[string]string{"": root}
	for _, f := range files {
		pages[filepath.Base(f)] = read(f)
	}
	menus := map[int32]map[string]string{tc.master: pages}
	kind := "VillageMaster"
	g.pathPages = map[string]string{}
	switch tc.master {
	case 30288:
		kind = "VillageMasterFighter"
		g.report.FighterPaths = true
		menu, e := fighterSteps[0].menu(dir, tc.master)
		if e != nil {
			t.Fatal(e)
		}
		menu.pages = pages
		g.fighters = map[int32]fighterMenu{tc.master: menu}
	case 30037:
		kind = "VillageMasterPriest"
		g.report.ElvenMystics = true
		g.mageMasters = menus
		if tc.quest == 409 {
			rows, e := readXMLNPCBatch(filepath.Join(dir, "stats/npcs/27000-27099.xml"))
			if e != nil {
				t.Fatal(e)
			}
			g.oracleMobs = map[int32]*npcData{}
			for _, d := range rows {
				if d.ID >= 27032 && d.ID <= 27035 {
					g.oracleMobs[d.ID] = d
				}
			}
			if len(g.oracleMobs) != 4 {
				t.Fatal("oracle summons")
			}
		}
	case 30290:
		g.report.DarkFighters, g.report.DarkMystics = true, true
		g.darkMasters = menus
	case 30500:
		g.report.OrcPaths, g.report.ShamanScavenger = true, true
		g.orcMasters = menus
	case 30498:
		g.report.OrcPaths, g.report.ShamanScavenger = true, true
		g.warehouseMasters = menus
	}
	return &npc{id: 70000 + tc.master, point: pos, data: &npcData{ID: tc.master, Type: kind, pages: map[int]string{0: root}}}
}

// Quest event boundary. Deliberately never set a journal field or grant an item.
// Every listed event must advance the authoritative state, including counters.
func (tc extraPath) runEvents(t *testing.T, current func() *play, login func()) {
	t.Helper()
	q := tc.quest
	emit := func(id int32, cmd string, roll int) {
		t.Helper()
		s := current()
		before := s.pathState(q)
		var err error
		if q == 417 && (id == 27058 || id == 20508) {
			// The death callback supplies Spoil eligibility, not a learned skill.
			n := &npc{data: &npcData{ID: id, Type: "Monster"}, point: position(s.selected)}
			if err = s.northernKill(n, false); err != nil || s.pathState(q) != before {
				t.Fatal("unspoiled death", id, err)
			}
			s.pathDraw = func(int) int { return roll }
			err = s.northernKill(n, true)
			s.pathDraw = nil
		} else {
			err = s.fighterEvent(q, pathEvent{id, cmd, roll}, nil)
		}
		if err != nil {
			t.Fatal(id, cmd, err)
		}
		if s.pathState(q) == before {
			t.Fatal("no progress", q, id, cmd, roll, before)
		}
	}
	resume := func(stage int32) {
		t.Helper()
		before := current().pathState(q)
		login()
		if after := current().pathState(q); after != before || after.stage != stage {
			t.Fatal("resume", stage, before, after)
		}
	}
	talk := func(id int32) { t.Helper(); emit(id, "Script", 0) }
	choose := func(id int32, script, page string) {
		t.Helper()
		emit(id, script+fmt.Sprintf("%d-%s.htm", id, page), 0)
	}
	hunt := func(id int32, count int) {
		t.Helper()
		for range count {
			emit(id, pathKill, 0)
		}
	}
	equip := func(id int32) {
		t.Helper()
		s := current()
		weapon := s.findItem(id)
		if weapon == nil {
			t.Fatal("missing weapon", id)
		}
		if err := s.process(s.ctx, packet{0x14}.ints(weapon.ObjectID, 0)); err != nil {
			t.Fatal(err)
		}
		if s.pathState(q).hand != id {
			t.Fatal("equip", id)
		}
	}
	switch q {
	case 401:
		choose(30010, warriorScript, "06")
		choose(30253, warriorScript, "02")
		hunt(20042, 10)
		talk(30253)
		choose(30010, warriorScript, "11")
		equip(1142)
		hunt(20038, 20)
		resume(6)
		talk(30010)
	case 403:
		choose(30379, rogueScript, "06")
		choose(30425, rogueScript, "05")
		equip(1182)
		hunt(20042, 10)
		talk(30425)
		talk(30379)
		equip(1181)
		for i := range 4 {
			emit(27038, pathKill, i)
		}
		resume(6)
		talk(30379)
	case 408:
		choose(30414, mageScript, "06")
		for _, gem := range gemTasks {
			choose(30414, mageScript, gem.choice)
			if gem.npc == 30423 {
				talk(gem.npc)
			} else {
				choose(gem.npc, mageScript, "02")
			}
			hunt(gem.mob, int(gem.limit))
			talk(gem.npc)
			resume(1)
		}
		talk(30414)
	case 409:
		choose(30293, oracleScript, "05")
		emit(30424, spawnLizards, 0)
		hunt(27032, 1)
		talk(30424)
		resume(4)
		s := current()
		if err := s.fighterEvent(q, pathEvent{30428, spawnTamil, 0}, nil); err != nil {
			t.Fatal(err)
		}
		if len(s.game.spirits.snapshot(time.Now())) != 4 {
			t.Fatal("missing summoned opponents")
		}
		hunt(27035, 1)
		talk(30428)
		talk(30424)
		talk(30293)
	case 412:
		choose(30421, darkWizardScript, "05")
		choose(30415, darkWizardScript, "03")
		choose(30418, darkWizardScript, "02")
		talk(30419)
		hunt(20015, 3)
		hunt(20022, 2)
		hunt(20045, 3)
		resume(1)
		talk(30415)
		talk(30418)
		talk(30419)
		talk(30421)
	case 413:
		choose(30330, shillienScript, "06")
		choose(30377, shillienScript, "02")
		hunt(20776, 5)
		talk(30377)
		resume(4)
		choose(30375, shillienScript, "04")
		hunt(20457, 10)
		talk(30375)
		talk(30330)
	case 415:
		choose(30587, monkScript, "06")
		for _, id := range []int32{20479, 20478, 20415} {
			talk(30590)
			hunt(id, 5)
		}
		talk(30590)
		resume(8)
		choose(30587, monkScript, "09a")
		talk(30501)
		talk(30591)
		for _, id := range []int32{20017, 20359, 20024, 20014} {
			hunt(id, 3)
		}
		talk(30591)
		talk(30501)
	case 416:
		choose(30585, shamanScript, "06")
		for _, id := range []int32{20479, 20478, 20415} {
			hunt(id, 1)
		}
		talk(30585)
		choose(30592, shamanScript, "03")
		choose(30585, shamanScript, "11b")
		talk(30502)
		hunt(20335, 3)
		talk(30502)
		resume(8)
		choose(30593, shamanScript, "03")
		hunt(20038, 6)
		hunt(27056, 1)
		talk(30593)
		choose(30502, shamanScript, "07")
	case 417:
		choose(30524, scavengerScript, "05")
		emit(30519, scavengerScript+"30519_1", 0)
		for i := range 5 {
			talk(30538)
			if i < 4 {
				emit(30519, scavengerScript+"30519_2", 0)
			}
		}
		talk(30519)
		talk(30556)
		for i := range 5 {
			hunt(20777, 21)
			if i == 0 {
				resume(5)
			}
			hunt(20777, 1)
			hunt(27058, 1)
		}
		talk(30556)
		hunt(20508, 20)
		resume(8)
		choose(30556, scavengerScript, "06b")
		choose(31958, scavengerScript, "02")
	}
}
