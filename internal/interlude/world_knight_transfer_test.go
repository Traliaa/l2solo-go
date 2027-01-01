package interlude

import (
	"context"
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

// Train through normal attack packets and persisted rewards. As in the
// first-fight fixture the opponent has one HP, with CT0 identity and rewards.
func trainFirstTransfer(t *testing.T, s *play, dir string) {
	t.Helper()
	if s.selected.Xp != 0 || s.base().level != 1 {
		t.Fatal("expected beginner", s.selected.Xp, s.base().level)
	}
	var doc struct {
		NPCs []npcData `xml:"npc"`
	}
	if err := readDataXML(filepath.Join(dir, "stats/npcs/20300-20399.xml"), &doc); err != nil {
		t.Fatal(err)
	}
	g := s.game
	s.visible = map[int32]*npc{}
	n := lessonMob(s, 810777, 0, 16)
	for i := range doc.NPCs {
		if d := &doc.NPCs[i]; d.ID == 20359 {
			n.data.ID, n.data.Level, n.data.Reward = d.ID, d.Level, d.Reward
			break
		}
	}
	if n.data.ID != 20359 || n.data.Reward.XP <= 0 {
		t.Fatal("missing CT0 reward for 20359")
	}
	n.hp, n.maxHP, n.respawn = 1, 1, time.Second
	g.npcs = cells{cellID(n.point): {n}}
	g.mobiles = []*npc{n}
	defer func() { g.npcs, g.mobiles = nil, nil }()
	now := time.Now()
	for i := 0; s.base().level < 20 && i < 12000 && s.health > 0; i++ {
		now = now.Add(2 * time.Second)
		n.health(now, 0)
		if err := s.engageMob(n, now); err != nil {
			t.Fatal(err)
		}
		if err := s.tick(now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.action(packet{0x37}.short(0), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := s.tick(now.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if s.base().level != 20 {
		t.Fatal("training", s.base().level, s.selected.Xp, s.health)
	}
}

// Exercise actual quest kill hooks, including delayed credits. Keep the
// training fixture's simplified combat stats and local placement. Identity,
// level and XP/SP come from the CT0 template. Q411 uses
// the one-second fixture respawn from the first-fight test.
func fightForTransfer(t *testing.T, party *huntingParty, dir string, now time.Time, mob, item, quota, giver int32) time.Time {
	t.Helper()
	s, m := party.members[0], party.campus
	g := s.game
	lo := mob / 100 * 100
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats/npcs", fmt.Sprintf("%d-%d.xml", lo, lo+99)))
	if err != nil {
		t.Fatal(err)
	}
	var n *npc
	for _, d := range rows {
		if d.ID != mob {
			continue
		}
		n = lessonMob(s, 810000+mob, 0, 24)
		n.data.ID, n.data.Level, n.data.Reward = d.ID, d.Level, d.Reward
		// splitRated excludes a participant dealing only one point.
		n.hp, n.maxHP = 3, 3
		n.respawn = map[int32]time.Duration{20038: 20 * time.Second, 20775: 30 * time.Second, 27024: 180 * time.Second, 20359: 20 * time.Second, 20369: time.Second, 27036: time.Second}[mob]
		break
	}
	if n == nil || n.respawn == 0 || n.data.Reward.XP != map[int32]int64{20038: 704, 20775: 599, 27024: 0, 20359: 678, 20369: 599, 27036: 0}[mob] {
		t.Fatal("missing mob", mob)
	}
	cell := cellID(n.point)
	original := g.npcs[cell]
	g.npcs[cell] = append(original, n)
	g.mobiles = []*npc{n}
	m.byID[mob] = []*npc{n}
	defer func() { g.npcs[cell] = original; g.mobiles = nil; delete(m.byID, mob); delete(s.visible, n.id) }()
	before := s.selected.Xp
	engaged := false
	for i := 0; i < 2400 && s.count(item) < quota; i++ {
		if step := s.careerStep(m); !slices.Contains(step.mobs, mob) {
			t.Fatal("premature switch", mob, item, s.count(item), step.npc)
		}
		now = now.Add(time.Second)
		if n.health(now, 0) <= 0 && (s.knight == nil || len(s.knight.pending) == 0) && len(s.pending) == 0 && s.auto == nil {
			now = now.Add(n.respawn)
			n.health(now, 0)
		}
		if err := party.pulse(now); err != nil {
			t.Fatal("quest fight", mob, err)
		}
		if party.trip != nil && party.trip.target == n && s.auto == n {
			engaged = true
		}
	}
	if !engaged || s.count(item) != quota || s.careerStep(m).npc != giver {
		t.Fatal("quest fight", mob, engaged, s.selected.Xp-before, s.count(item), s.careerStep(m).npc, s.health)
	}
	return now
}

// Other quest defeat events remain fixtures. Never create proof items,
// edit quest state or set a promotion.
func TestOrdinaryTransferCT0(t *testing.T) {
	for _, q := range []int32{402, 404, 405, 406, 407, 410, 411, 414, 418} {
		t.Run(fmt.Sprint(q), func(t *testing.T) { checkTransferCT0(t, q, false, nil) })
	}
	t.Run("402-shadow", func(t *testing.T) { checkTransferCT0(t, 402, true, nil) })
}
func checkTransferCT0WithFollowup(t *testing.T, quest int32, followup func(*play, string)) {
	checkTransferCT0(t, quest, false, followup)
}

func checkTransferCT0(t *testing.T, quest int32, shadow bool, followup func(*play, string)) {
	transferSession(t, quest, shadow, followup, false)
}

func transferSession(t *testing.T, quest int32, shadow bool, followup func(*play, string), generated bool) {
	var parent, child int32
	var className, owner string
	var folders map[int32]string
	switch quest {
	case 402:
		parent, child, className, owner = 0, 4, "HumanKnight", "w1_starter_25"
		folders = map[int32]string{30417: "default", 30332: "guard", 30289: "villagemaster", 30379: "guard", 30288: "villagemaster"}
	case 404:
		parent, child, className, owner = 10, 11, "HumanWizard", "w1_starter_4"
		folders = map[int32]string{30391: "default", 30409: "default", 30410: "default", 30411: "default", 30412: "default", 30413: "default", 30037: "villagemaster"}
	case 405:
		parent, child, className, owner = 10, 15, "Cleric", "w1_starter_9"
		folders = map[int32]string{30022: "healer", 30030: "healer", 30253: "merchant", 30333: "guard", 30408: "default", 30017: "default", 30037: "villagemaster"}
	case 406:
		parent, child, className, owner = 18, 19, "ElvenKnight", "w1_starter_5"
		folders = map[int32]string{30327: "trainer", 30317: "trainer", 30288: "villagemaster"}
	case 410:
		parent, child, className, owner = 31, 32, "PalusKnight", "w1_starter_6"
		folders = map[int32]string{30329: "trainer", 30422: "default", 30290: "villagemaster"}
	case 407:
		parent, child, className, owner = 18, 22, "ElvenScout", "w1_starter_10"
		folders = map[int32]string{30328: "trainer", 30337: "guard", 30426: "default", 30288: "villagemaster"}
	case 411:
		parent, child, className, owner = 31, 35, "Assassin", "w1_starter_11"
		folders = map[int32]string{30416: "default", 30419: "default", 30382: "guard", 30290: "villagemaster"}
	case 418:
		parent, child, className, owner = 53, 56, "Artisan", "w1_starter_8"
		folders = map[int32]string{30527: "trainer", 30317: "trainer", 30298: "trainer", 30499: "villagemaster"}
	case 414:
		parent, child, className, owner = 44, 45, "OrcRaider", "w1_starter_7"
		folders = map[int32]string{30570: "trainer", 30501: "trainer", 30500: "villagemaster"}
	}
	root, dsn := os.Getenv("QA_TUTORIAL_DATA"), os.Getenv("TEST_TUTORIAL_DB")
	wantDB := "ct0_tutorial"
	if generated {
		dsn = os.Getenv("TEST_KNIGHT_DB")
		wantDB = "ct0_knight"
	}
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
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	var name string
	must(db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name))
	if name != wantDB {
		t.Fatal("requires isolated database")
	}
	g := &Game{db: db, q: storage.New(db)}
	g.server.ID = 1
	g.report.KnightQuest = quest == 402
	g.report.FighterPaths = quest == 402
	dir := filepath.Join(root, "data")
	classes, err := loadRoster(root, 81)
	must(err)
	curve, err := loadExperience(root)
	must(err)
	g.experience = curve
	base := classes[parent]
	base.curve, base.mods = curve, &statMods{}
	g.classes, g.mods = roster{parent: base}, base.mods
	must(g.loadEquipment(root))
	if shadow {
		must(g.loadShadowWeapons(root))
		if g.shadow == nil || g.shadow.minutes[8821] != 90 || g.shadow.minutes[8926] != 120 {
			t.Fatal("missing shadow data")
		}
	}
	var doc templateXML
	must(readDataXML(filepath.Join(dir, "stats/players/templates/1stClass/"+className+".xml"), &doc))
	promoted, err := doc.build(template{class: child, race: base.race}, curve.Max)
	must(err)
	promoted.curve, promoted.mods = curve, g.mods
	promoted.points = nil
	g.classes[child] = promoted
	readPages := func(pattern string) map[string]string {
		paths, e := filepath.Glob(pattern)
		must(e)
		if len(paths) == 0 {
			t.Fatal("missing", pattern)
		}
		pages := map[string]string{}
		for _, path := range paths {
			raw, e := os.ReadFile(path)
			must(e)
			pages[filepath.Base(path)] = string(raw)
		}
		return pages
	}
	noQuest, e := os.ReadFile(filepath.Join(dir, "html/noquest.htm"))
	must(e)
	g.stories = stories{"noquest": string(noQuest)}
	// The shared fighter dispatcher also routes Orc dialogue and Bezique's
	// Q402/Q403 choice when the complete profession pack is installed.
	g.pathPages = readPages(filepath.Join(dir, "scripts/quests", rogueName, "*.htm"))
	items := elvenItems[quest]
	switch quest {
	case 402:
		must(g.loadKnightItems(root))
		items = []int32{1161}
		g.knightPages, err = loadKnightPages(filepath.Join(dir, "scripts/quests", knightName))
		must(err)
	case 404:
		g.report.WizardQuest = true
		must(g.loadLevian(root))
		g.wizardPages = readPages(filepath.Join(dir, "scripts/quests", wizardQuest, "*.htm"))
		for id := int32(1280); id <= 1292; id++ {
			items = append(items, id)
		}
	case 405:
		g.report.ClericQuest = true
		g.clericPages = map[string]string{}
		for file, html := range readPages(filepath.Join(dir, "scripts/quests", clericQuest, "*.htm")) {
			g.clericPages[strings.TrimSuffix(file, ".htm")] = html
		}
		must(g.loadLevian(root))
		for id := int32(firstLetter); id <= markOfFate; id++ {
			items = append(items, id)
		}
	case 406, 407:
		g.report.ElvenPaths = true
		g.pathPages = readPages(filepath.Join(dir, "scripts/quests", map[int32]string{406: elfKnightName, 407: elfScoutName}[quest], "*.htm"))
	case 410, 411:
		g.report.DarkFighters = true
		g.pathPages = readPages(filepath.Join(dir, "scripts/quests", map[int32]string{410: palusName, 411: assassinName}[quest], "*.htm"))
		pages := readPages(filepath.Join(dir, "scripts/village_master/DarkElfChange1/30290-*.html"))
		raw, e := os.ReadFile(filepath.Join(dir, "html/villagemaster/30290.htm"))
		must(e)
		pages[""] = string(raw)
		g.darkMasters = map[int32]map[string]string{30290: pages}
	case 418:
		g.report.OrcPaths, g.report.Artisan, g.report.ShamanScavenger = true, true, true
		g.orcPages = map[int32]map[string]string{418: readPages(filepath.Join(dir, "scripts/quests", artisanName, "*.htm"))}
		g.warehouseMasters = map[int32]map[string]string{30499: readPages(filepath.Join(dir, "scripts/village_master/DwarfBlacksmithChange1/30499-*.htm"))}
	case 414:
		g.report.OrcPaths = true
		g.orcPages = map[int32]map[string]string{414: readPages(filepath.Join(dir, "scripts/quests", raiderName, "*.htm"))}
		g.orcMasters = map[int32]map[string]string{30500: readPages(filepath.Join(dir, "scripts/village_master/OrcChange1/30500-*.htm"))}
		rows, e := readXMLNPCBatch(filepath.Join(dir, "stats/npcs/27000-27099.xml"))
		must(e)
		for _, n := range rows {
			if n.ID == 27045 {
				g.kuruka = n
			}
		}
		if g.kuruka == nil {
			t.Fatal("missing Kuruka")
		}
	}
	if quest == 402 || quest == 406 || quest == 407 {
		menu, e := fighterSteps[0].menu(dir, 30288)
		must(e)
		if quest == 406 || quest == 407 {
			menu.pages = readPages(filepath.Join(dir, "scripts/village_master/ElfHumanFighterChange1/30288-*.htm"))
		}
		g.fighters = map[int32]fighterMenu{30288: menu}
	}
	for _, id := range items {
		d, e := g.readItem(root, id)
		must(e)
		g.defs[id] = d
	}
	d, err := g.readItem(root, 8869)
	must(err)
	g.defs[8869] = d
	pos := point{regionX + 128, regionY + 128, -4000}
	if quest == 411 && followup != nil {
		// The training fixture puts the quest monster 24 units east.
		pos = point{moonstone411.x - 24, moonstone411.y, moonstone411.z}
	}
	var actor int32
	if generated {
		must(db.QueryRowContext(ctx, "SELECT r.actor,c.pos_x,c.pos_y,c.pos_z FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE r.slot=25 AND r.username=$1 AND c.class_id=0 AND c.xp=0", owner).Scan(&actor, &pos.x, &pos.y, &pos.z))
		t.Log("generated actor", actor, "class 0 XP 0 spawn", pos)
	}
	g.geo, err = parseRegion(flatMap(int16(pos.z)))
	must(err)
	if quest == 411 && followup != nil {
		g.geo = &region{tiles: map[[2]int32]*region{{19, 20}: g.geo}}
	}
	campus := &courseMap{racial: true, populationSecond: true, knight: true, byID: map[int32][]*npc{}}
	visible := map[int32]*npc{}
	for id, folder := range folders {
		path := filepath.Join(dir, "html", folder, fmt.Sprintf("%d.htm", id))
		if folder == "healer" {
			path = filepath.Join(dir, "scripts/ai/others/HealerTrainer", fmt.Sprintf("%d.html", id))
		}
		page, e := os.ReadFile(path)
		must(e)
		kind := "Folk"
		switch id {
		case 30332, 30379, 30337, 30382:
			kind = "Guard"
		case 30289, 30037:
			kind = "VillageMasterPriest"
		case 30290, 30500, 30499:
			kind = "VillageMaster"
		case 30288:
			kind = "VillageMasterFighter"
		}
		n := &npc{id: 70000 + id, point: pos, data: &npcData{ID: id, Type: kind, pages: map[int]string{0: string(page)}}}
		campus.byID[id] = []*npc{n}
		visible[n.id] = n
	}

	if !generated {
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
		created, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: className, ClassID: parent, PosX: pos.x, PosY: pos.y, PosZ: pos.z, StarterBar: json.RawMessage("[]")})
		must(err)
		if created != 1 {
			t.Fatal("fixture creation")
		}
	}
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
		if generated && (s.selected.ObjectID != actor || !s.worldBot || s.qaPilot) {
			t.Fatal("actor changed", actor, s.selected.ObjectID)
		}
		s.publishPeer()
		s.visible = visible
		party = huntingParty{members: []*play{s}, campus: campus, home: pos}
	}
	login()
	defer func() { s.leave() }()
	trainFirstTransfer(t, s, dir)
	if quest == 418 {
		// Pinter also offers Q118. Use the actual ScriptLink selector.
		g.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{118: {30298: true}}}
	}
	// Temporary spawns join the ordinary cell scan only in a populated world.
	g.npcs = cells{}
	for _, n := range visible {
		cell := cellID(n.point)
		g.npcs[cell] = append(g.npcs[cell], n)
	}
	login()
	if s.base().level != 20 {
		t.Fatal("training not persisted", s.base().level, s.selected.Xp)
	}
	if shadow {
		master := campus.byID[30288][0]
		must(s.action(packet{4}.ints(master.id, 0, 0, 0).bytes(0), time.Now()))
		must(s.talk(master, 0))
		must(s.process(ctx, packet{0x21}.text("Script ShadowWeapons")))
		if s.page != g.shadow.pages["exchange_no.html"] || s.shadowVendor != 0 {
			t.Fatal("no coupon menu")
		}
		must(s.process(ctx, packet{0xa7}.ints(306893001, 1, 1)))
		if s.itemObject(8821) != 0 || s.count(8869) != 0 {
			t.Fatal("free weapon")
		}
		login()
	}
	startXP, startSP := s.selected.Xp, int64(s.selected.Sp)
	now := time.Now()
	visit := func(id int32) {
		t.Helper()
		now = now.Add(12 * time.Second)
		if busy, e := party.coursePulse(now); e != nil || !busy || s.target != 70000+id {
			t.Fatal("visit", id, s.target, s.journal[quest], s.careerStep(campus).npc, e)
		}
	}
	promote := func(master, proof int32) {
		t.Helper()
		wantSP := startSP + map[int32]int64{402: 1500, 404: 2020, 405: 5610, 406: 2280, 407: 1000, 410: 1500, 411: 3930, 414: 2360, 418: 6980}[quest]
		step := s.careerStep(campus)
		if step.npc != master || len(step.commands) != 3 || s.selected.ClassID != parent || s.count(proof) != 1 || s.count(8869) != 0 || s.selected.Xp != startXP+3200 || int64(s.selected.Sp) != wantSP {
			t.Fatal("before transfer", quest, step.npc, s.selected.ClassID, s.count(proof), s.count(8869), s.selected.Xp, s.selected.Sp)
		}
		visit(master)
		if s.selected.ClassID != child || s.count(proof) != 0 || s.count(8869) != 15 {
			t.Fatal("transfer", quest, s.selected.ClassID, s.count(proof), s.count(8869))
		}
		cmd := packet{0x21}.text(step.commands[2])
		must(s.process(ctx, cmd))
		login()
		must(s.process(ctx, cmd))
		login()
		if s.selected.ClassID != child || s.count(proof) != 0 || s.count(8869) != 15 || s.careerStep(campus).npc != 0 || s.selected.Xp != startXP+3200 || int64(s.selected.Sp) != wantSP {
			t.Fatal("transfer replay", quest, s.selected.ClassID, s.count(proof), s.count(8869), s.selected.Xp, s.selected.Sp)
		}
	}
	if quest == 405 {
		// Stage 1 has multiple independent talks. Resume between them and
		// ensure that the detour to Praga does not lose the three books.
		for _, id := range []int32{30022, 30253, 30030, 30333} {
			visit(id)
			login()
		}
		if s.journal[405] != 1 || s.count(1195) != 3 || s.count(1194) != 1 || s.count(1199) != 1 || s.count(1198) != 0 {
			t.Fatal("cleric books", s.journal[405], s.count(1195), s.count(1194), s.count(1199))
		}
		step := s.careerStep(campus)
		if !slices.Equal(step.mobs, []int32{20026, 20029}) {
			t.Fatal("cleric objective", step.mobs)
		}
		for _, id := range step.mobs {
			must(s.clericEvent(id, clericKill, nil))
		}
		login()
		if s.count(1198) != 1 {
			t.Fatal("pendant", s.count(1198))
		}
		for i, id := range []int32{30333, 30022, 30408, 30017, 30408, 30022} {
			if s.journal[405] != int32(i+1) {
				t.Fatal("cleric stage", i, s.journal[405])
			}
			visit(id)
			login()
		}
		if s.journal[405] != 0 {
			t.Fatal("cleric active", s.journal[405])
		}
		for id := int32(firstLetter); id < markOfFate; id++ {
			if s.count(id) != 0 {
				t.Fatal("retained cleric item", id)
			}
		}
		promote(30037, markOfFate)
		return
	}
	if quest >= 406 {
		stages := map[int32][]int32{
			406: {30327, 20035, 30327, 30317, 20782, 30317, 30327},
			410: {30329, 20049, 30329, 30422, 20038, 30422, 30329},
			407: {30328, 30337, 20053, 30337, 30426, 27031, 30426, 30337, 30328},
			411: {30416, 30419, 30382, 20369, 30382, 27036, 30419, 30416},
			414: {30570, 20320, 30570, 27054, 30501},
			418: {30527, 20389, 30527, 30317, 30298, 20017, 30298, 30317},
		}[quest]
		for stage, id := range stages {
			if s.journal[quest] != int32(stage) {
				t.Fatal("stage", quest, stage, s.journal[quest])
			}
			step := s.careerStep(campus)
			if quest == 411 && stage == 3 {
				now = fightForTransfer(t, &party, dir, now, id, 1248, 10, 30382)
				login()
				if s.selected.Xp <= startXP || int64(s.selected.Sp) <= startSP || s.count(1247) != 1 || s.count(1248) != 10 {
					t.Fatal("persisted Leikan note and molars", s.count(1247), s.count(1248), s.selected.Xp, s.selected.Sp)
				}
				startXP, startSP = s.selected.Xp, int64(s.selected.Sp)
				continue
			}
			if quest == 411 && stage == 4 {
				if followup != nil {
					followup(s, root)
					return
				}
				// Neither direct quest dispatch nor a scripted target. The ordinary
				// planner must choose Leikan, then leave him for Calpico.
				calpico := lessonMob(s, 837036, -7, 48)
				calpico.data.ID = 27036
				campus.byID[27036] = []*npc{calpico}
				trip := party.chooseCourse(now)
				if trip == nil || trip.actor != s || !trip.profession || trip.target != visible[70000+30382] || !slices.Equal(trip.step.commands, []string{"Script"}) {
					t.Fatal("Leikan not selected for turn-in")
				}
				visit(id)
				if party.trip == nil || party.trip.back || party.trip.target != calpico || s.journal[411] != 5 || s.count(1247) != 0 || s.count(1248) != 0 {
					t.Fatal("Leikan turn-in", s.journal[411], s.count(1247), s.count(1248))
				}
				delete(campus.byID, 27036)
				delete(s.visible, calpico.id)
			} else if quest == 411 && stage == 5 {
				if s.count(1247) != 0 || s.count(1248) != 0 || !slices.Equal(step.mobs, []int32{27036}) {
					t.Fatal("stale Leikan objective after reconnect")
				}
				now = fightForTransfer(t, &party, dir, now, id, 1250, 1, 30419)
			} else if id >= 30000 {
				visit(id)
			} else {
				if !slices.Contains(step.mobs, id) {
					t.Fatal("objective", quest, stage, step.mobs)
				}
				for i := 0; i < 300 && s.journal[quest] == int32(stage); i++ {
					switch quest {
					case 406, 410:
						// Re-read the live objective on every kill. Q410 changes targets
						// after the predator carapace without changing the journal stage.
						mobs := s.careerStep(campus).mobs
						if len(mobs) == 0 {
							t.Fatal("missing hunt", quest, stage)
						}
						credit := s.knightPathHit(mobs[0])
						if credit == nil {
							t.Fatal("refused credit", quest, stage, mobs)
						}
						before := s.pathState(quest)
						s.queueKnightPath(credit, now)
						s.queueKnightPath(credit, now)
						if len(s.pathKills) != 1 {
							t.Fatal("duplicate queued death", quest)
						}
						now = now.Add(2500 * time.Millisecond)
						must(s.knightTick(now.Add(-time.Millisecond)))
						if s.pathState(quest) != before {
							t.Fatal("early credit", quest, stage)
						}
						must(s.knightTick(now))
						after := s.pathState(quest)
						must(s.knightTick(now))
						if s.pathState(quest) != after {
							t.Fatal("duplicate credit", quest, stage)
						}
					case 407:
						must(s.fighterKill(id))
					case 418:
						mobs := s.careerStep(campus).mobs
						expected := id
						if stage == 1 && s.count(1636) == 10 {
							expected = 20390
						}
						if len(mobs) != 1 || mobs[0] != expected {
							t.Fatal("artisan objective", stage, mobs)
						}
						must(s.northernKill(&npc{point: pos, data: &npcData{ID: expected, Type: "Monster"}}, false))
					case 414:
						must(s.orcKill(&npc{point: pos, data: &npcData{ID: id, Type: "Monster"}}))
						if stage == 1 && s.count(1578) == 0 {
							leader := campus.find(s, step, now)
							if leader == nil || leader.data.ID != 27045 {
								t.Fatal("no summoned leader", i)
							}
							must(s.orcKill(leader))
							g.spirits.mu.Lock()
							delete(g.spirits.live, leader)
							g.spirits.mu.Unlock()
							delete(s.visible, leader.id)
						}
					}
				}
			}
			login()
			if quest == 418 && (stage == 1 && (s.count(1636) != 10 || s.count(1637) != 2) || stage == 5 && s.count(1640) != 1) {
				t.Fatal("artisan trophies", stage, s.count(1636), s.count(1637), s.count(1640))
			}
			if quest == 406 && (stage == 1 && s.count(1205) != 20 || stage == 4 && s.count(1206) != 20) {
				t.Fatal("elven trophies", stage, s.count(1205), s.count(1206))
			}
			if quest == 410 && (stage == 1 && s.count(1238) != 13 || stage == 4 && (s.count(1241) != 1 || s.count(1242) != 5)) {
				t.Fatal("dark trophies", stage, s.count(1238), s.count(1241), s.count(1242))
			}
			if quest == 407 && stage == 2 && (s.count(1208) != 1 || s.count(1209) != 1 || s.count(1210) != 1 || s.count(1211) != 1) || quest == 414 && stage == 1 && s.count(1580) != 10 {
				t.Fatal("trophies", quest, stage)
			}
		}
		proof := items[len(items)-1]
		if s.count(proof) != 1 || s.journal[quest] != 0 {
			t.Fatal("proof", quest, s.count(proof), s.journal[quest])
		}
		promote(map[int32]int32{406: 30288, 407: 30288, 410: 30290, 411: 30290, 414: 30500, 418: 30499}[quest], proof)
		return
	}
	if quest == 404 {
		for stage, id := range []int32{30391, 30411, 20359, 30411, 30412, 30410, 30412, 30413, 27030, 30413, 30409, 20021, 30409, 30391} {
			if s.journal[404] != int32(stage) {
				t.Fatal("wizard stage", stage, s.journal[404])
			}
			switch stage {
			case 2:
				now = fightForTransfer(t, &party, dir, now, id, 1281, 1, 30411)
				login()
				if s.selected.Xp <= startXP || int64(s.selected.Sp) <= startSP || s.count(1281) != 1 {
					t.Fatal("persisted flame key reward", s.selected.Xp-startXP, int64(s.selected.Sp)-startSP)
				}
				startXP, startSP = s.selected.Xp, int64(s.selected.Sp)
			case 8, 11:
				for i := 0; i < 200 && s.journal[404] == int32(stage); i++ {
					step := s.careerStep(campus)
					if len(step.mobs) != 1 || step.mobs[0] != id {
						t.Fatal("wizard objective", stage, step.mobs)
					}
					must(s.wizardKill(id))
				}
			default:
				visit(id)
			}
			login()
			if stage == 3 && (s.count(1280) != 0 || s.count(1281) != 0 || s.count(1282) != 1 || s.count(1283) != 0) {
				t.Fatal("flame key exchange", s.count(1280), s.count(1281), s.count(1282), s.count(1283))
			}
			if stage == 2 && (s.count(1280) != 1 || s.count(1281) != 1) || stage == 4 && (s.count(1282) != 1 || s.count(1283) != 1) || stage == 8 && s.count(1287) != 2 {
				t.Fatal("wizard items", stage, s.journal[404])
			}
		}
		if s.count(1292) != 1 || s.journal[404] != 0 {
			t.Fatal("wizard proof", s.count(1292), s.journal[404])
		}
		promote(30037, 1292)
		return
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
		if generated || j.item == 1169 || j.item == 1171 {
			now = fightForTransfer(t, &party, dir, now, j.mob, j.item, int32(j.quota), j.id)
			login()
			if s.count(j.item) != int32(j.quota) || j.mob == 27024 && (s.selected.Xp != startXP || int64(s.selected.Sp) != startSP) || j.mob != 27024 && (s.selected.Xp <= startXP || int64(s.selected.Sp) <= startSP) {
				t.Fatal("persisted knight reward", j.mob, s.count(j.item), s.selected.Xp-startXP, int64(s.selected.Sp)-startSP)
			}
			if generated {
				t.Log("actor", actor, "mob", j.mob, "trophies", j.item, s.count(j.item), "XP", s.selected.Xp-startXP, "SP", int64(s.selected.Sp)-startSP)
			}
			startXP, startSP = s.selected.Xp, int64(s.selected.Sp)
		}
		for i := 0; !generated && i < 200 && s.count(j.item) < int32(j.quota); i++ {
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
	promote(30288, 1161)
	if followup != nil {
		followup(s, root)
		return
	}
	// Resume ordinary field combat in the same character's restored session.
	// No target, party focus, course or quest state is preselected.
	rows, e := readXMLNPCBatch(filepath.Join(dir, "stats/npcs/20700-20799.xml"))
	must(e)
	var raider *npc
	for _, data := range rows {
		if data.ID != 20775 {
			continue
		}
		hp := int32(float64(float32(data.Stats.HP.Value)) * g.mods.conAt(data.Stats.Con))
		raider = &npc{id: 992775, data: data, point: point{pos.x + 32, pos.y, pos.z}, hp: hp, maxHP: hp, respawn: 30 * time.Second}
		break
	}
	if raider == nil || raider.maxHP < 282 || s.base().level != 20 || s.qaPilot || s.journal[402] != 0 {
		t.Fatal("post-transfer field setup")
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	var sword int32
	remaining := func() int32 {
		t.Helper()
		var left int32
		for _, v := range s.bag() {
			if v.ItemID != 8821 {
				continue
			}
			if left != 0 || v.Quantity != 1 || v.ObjectID != sword {
				t.Fatal("duplicate or replaced shadow sword")
			}
			left = v.ShadowMinutes
			wire := v.appendInventoryItem(nil)
			if int32(le.Uint32(wire[len(wire)-4:])) != left {
				t.Fatal("inventory mana")
			}
		}
		return left
	}
	if generated {
		now = time.Now()
		checkShadowWalk(t, s, campus.byID[30288][0], now)
		for i := 0; i < 8 && s.dutyHand() != 8821; i++ {
			now = now.Add(200 * time.Millisecond)
			must(party.pulse(now))
		}
		sword = s.itemObject(8821)
		if sword <= 0 || s.count(8869) != 14 || s.dutyHand() != 8821 || remaining() != 89 {
			t.Fatal("generated exchange", sword, s.count(8869), s.dutyHand())
		}
		must((&worldTrio{g: g, members: []*play{s}}).close())
		s = nil
		login()
		if s.itemObject(8821) != sword || s.dutyHand() != 8821 || s.count(8869) != 14 {
			t.Fatal("generated reconnect")
		}

		now = knightContinuity(t, &party, root, raider)
		xp, sp, cash := s.selected.Xp, s.selected.Sp, s.count(57)
		sword = s.itemObject(8821)
		coupons := s.count(8869)
		if sword == 0 || coupons > 14 || s.count(2369) != 1 {
			t.Fatal("field equipment", sword, coupons)
		}
		// Same persistence calls as worldTrio.trim, with the simulated
		// pulse time so remaining herb durations cannot include elapsed hours.
		left := remaining()
		must(s.saveSkillState(ctx, now))
		s.leave()
		must(s.savePosition(ctx))
		s = nil
		login()
		if s.base().level != 21 || remaining() != left || s.selected.ClassID != 4 || s.selected.Xp != xp || s.selected.Sp != sp || s.count(57) != cash || s.count(8869) != coupons || s.dutyHand() != 8821 || s.itemObject(8821) != sword || s.count(1097) != 0 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 70 && d.DisplayLevel == 2 }) {
			t.Fatal("continuity after login", actor, s.selected.Xp, s.selected.Sp, s.count(57), s.dutyHand())
		}
		now = knightNextField(t, &party, root, raider, now)
		at := position(s.selected)
		cash = s.count(57)
		must(s.saveSkillState(ctx, now))
		s.leave()
		must(s.savePosition(ctx))
		s = nil
		login()
		if position(s.selected) != at || s.selected.Xp != xp+2034 || s.selected.Sp != sp+90 || s.count(57) != cash || s.selected.ClassID != 4 || s.base().level != 21 {
			t.Fatal("field reconnect", position(s.selected), at, s.selected.Xp, s.selected.Sp, s.count(57))
		}
		for _, goal := range []int32{22, 24} {
			now = knightRenewal(t, &party, root, now, goal)
			at = position(s.selected)
			xp, sp, cash = s.selected.Xp, s.selected.Sp, s.count(57)
			coupons, sword = s.count(8869), s.itemObject(8821)
			left = remaining()
			must(s.saveSkillState(ctx, now))
			s.leave()
			must(s.savePosition(ctx))
			s = nil
			login()
			if s.base().level != goal || s.count(1097) != 0 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 70 && d.DisplayLevel == goal-20 }) || position(s.selected) != at || s.selected.Xp != xp || s.selected.Sp != sp || s.count(57) != cash || s.count(8869) != coupons || s.itemObject(8821) != sword || remaining() != left || s.dutyHand() != 8821 || s.count(2369) != 1 {
				t.Fatal("renewal reconnect", goal, s.selected.Xp, s.selected.Sp, s.count(57), s.count(8869), s.dutyHand())
			}
		}
		return
	}
	if shadow {
		now = time.Now()
		master := campus.byID[30288][0]
		cmd := func(msg string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(msg))) }
		selectSword := packet{0xa7}.ints(306893001, 1, 1)
		must(s.process(ctx, selectSword))
		must(s.action(packet{4}.ints(master.id, 0, 0, 0).bytes(0), now))
		must(s.talk(master, 0))
		cmd("Script ShadowWeapons")
		cmd(fmt.Sprintf("npc_%d_multisell 306893002", master.id))
		must(s.process(ctx, selectSword))
		cmd(fmt.Sprintf("npc_%d_multisell 306893001", master.id))
		if s.shadowVendor != master.id {
			t.Fatal("no shadow list", s.shadowList, s.pageSource == master)
		}
		must(s.process(ctx, packet{0xa7}.ints(306893001, 1, 2)))
		must(s.process(ctx, selectSword))
		if s.count(8869) != 15 || s.itemObject(8821) != 0 {
			t.Fatal("invalid choice accepted")
		}
		cmd(fmt.Sprintf("npc_%d_multisell 306893001", master.id))
		// Fail after coupon debit and weapon INSERT inside ct0_tutorial only.
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items ADD CONSTRAINT test_shadow_write CHECK (item_id<>8821 OR shadow_minutes=0) NOT VALID")
		must(err)
		failure := s.process(ctx, selectSword)
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items DROP CONSTRAINT test_shadow_write")
		must(err)
		if failure == nil || !strings.Contains(failure.Error(), "test_shadow_write") {
			t.Fatal("missing clock write failure", failure)
		}
		login()
		if s.count(8869) != 15 || s.itemObject(8821) != 0 {
			t.Fatal("partial shadow transaction")
		}
		for i := 0; i < 8 && s.dutyHand() != 8821; i++ {
			now = now.Add(200 * time.Millisecond)
			must(party.pulse(now))
		}
		sword = s.itemObject(8821)
		if sword <= 0 || s.count(8869) != 14 || s.dutyHand() != 8821 || s.count(2369) != 1 || remaining() != 89 {
			t.Fatal("ordinary exchange", sword, s.count(8869), s.dutyHand(), s.count(2369), s.shadowList, party.trip != nil)
		}
		must(s.process(ctx, selectSword))
		if s.count(8869) != 14 || remaining() != 89 || s.shadowTrip(campus, now) != nil {
			t.Fatal("repeated exchange")
		}
		disconnected, cancel := context.WithCancel(ctx)
		cancel()
		must(s.saveSkillState(disconnected, s.shadowDue[sword].Add(-23*time.Second)))
		var tick int
		must(g.db.QueryRowContext(ctx, "SELECT shadow_tick_ms FROM interlude_items WHERE object_id=$1", sword).Scan(&tick))
		if tick != 23000 {
			t.Fatal("lost online shadow fraction", tick)
		}
		must((&worldTrio{g: g, members: []*play{s}}).close())
		s = nil
		login()
		if s.dutyHand() != 8821 || s.itemObject(8821) != sword || remaining() != 89 || s.shadowDue[sword].IsZero() {
			t.Fatal("shadow reconnect")
		}
	}
	cell := cellID(raider.point)
	g.npcs[cell] = append(g.npcs[cell], raider)
	g.mobiles = []*npc{raider}
	s.visible[raider.id] = raider
	s.combatRoll = func(k int32) int32 { return k / 2 }
	engaged := false
	for i := 0; i < 1200 && raider.hp > 0 && s.health > 0; i++ {
		now = now.Add(200 * time.Millisecond)
		must(party.pulse(now))
		if party.focus == raider && s.auto == raider {
			engaged = true
		}
	}
	if shadow {
		if !engaged || raider.hp != 0 || s.health <= 0 {
			t.Fatal("shadow fight", engaged, s.health, raider.hp, s.dutyHand())
		}
		must((&worldTrio{g: g, members: []*play{s}}).close())
		s = nil
		login()
		if s.selected.Xp != xp+599 || s.selected.Sp != sp+25 || s.count(1169) != 0 || s.count(8869) != 14 || s.itemObject(8821) != sword {
			t.Fatal("shadow reward", s.selected.Xp-xp, s.selected.Sp-sp, s.count(1169), s.count(8869))
		}
		due := s.shadowDue[sword]
		must(s.saveSkillState(ctx, due.Add(-17*time.Second)))
		login()
		due = s.shadowDue[sword]
		if remaining() != 89 || time.Until(due) > 17*time.Second || time.Until(due) < 10*time.Second {
			t.Fatal("online fraction restored incorrectly", time.Until(due))
		}
		must(s.shadowTick(due))
		if remaining() != 89 {
			t.Fatal("early tick")
		}
		must(s.shadowTick(due.Add(time.Millisecond)))
		if remaining() != 88 {
			t.Fatal("minute tick")
		}
		use := packet{0x14}.ints(sword, 0)
		must(s.process(ctx, use))
		if s.dutyHand() == 8821 {
			t.Fatal("shadow unequip")
		}
		must(s.shadowTick(s.shadowDue[sword].Add(time.Millisecond)))
		if remaining() != 87 || len(s.shadowDue) != 0 {
			t.Fatal("last queued tick")
		}
		must((&worldTrio{g: g, members: []*play{s}}).close())
		s = nil
		login()
		if remaining() != 87 || s.gearUpgrade() != sword || s.shadowTrip(campus, now) != nil {
			t.Fatal("owned weapon ignored", remaining(), s.gearUpgrade())
		}
		must(party.upgradeGear(now))
		if s.dutyHand() != 8821 || remaining() != 86 || s.count(8869) != 14 {
			t.Fatal("re-equip")
		}
		due = s.shadowDue[sword]
		delayed := due.Add(84*time.Minute + time.Millisecond)
		must(s.shadowTick(delayed))
		if remaining() != 85 || !s.shadowDue[sword].Equal(delayed.Add(time.Minute)) {
			t.Fatal("late scheduler tick charged more than once", remaining())
		}
		for range 84 {
			must(s.shadowTick(s.shadowDue[sword].Add(time.Millisecond)))
		}
		if remaining() != 1 {
			t.Fatal("last minute")
		}
		must(s.shadowTick(s.shadowDue[sword].Add(time.Millisecond)))
		if s.dutyHand() == 8821 || s.itemObject(8821) != 0 || s.count(2369) != 1 || len(s.shadowDue) != 0 {
			t.Fatal("expiry")
		}
		login()
		must(s.process(ctx, use))
		if s.itemObject(8821) != 0 || s.count(8869) != 14 || s.selected.Xp != xp+599 || s.selected.Sp != sp+25 {
			t.Fatal("expired item restored")
		}
		return
	}
	// With only the starter sword and no purchases or learned skills the
	// counterattack is lethal. Do not invent a reward or a second attack.
	if !engaged || raider.hp <= 0 || raider.hp >= raider.maxHP || s.health != 0 || s.dutyHand() != 2369 {
		t.Fatal("field retaliation", engaged, s.health, raider.hp, raider.maxHP, s.target, s.dutyHand())
	}
	town := point{pos.x + 1600, pos.y, pos.z}
	g.restart.towns = map[string][]point{"talking_island_town": {town}}
	checkProgress := func() {
		t.Helper()
		if s.selected.ClassID != 4 || s.selected.Xp > xp || s.selected.Sp != sp || s.count(1169) != 0 || s.count(1161) != 0 || s.count(8869) != 15 || s.journal[402] != 0 {
			t.Fatal("field reward", s.selected.ClassID, s.selected.Xp-xp, s.selected.Sp-sp, s.count(1169), s.count(8869), s.journal[402])
		}
	}
	checkProgress()
	xp = s.selected.Xp
	reconnect := func() {
		t.Helper()
		w := &worldTrio{g: g, members: []*play{s}}
		must(w.close())
		s = nil
		login()
	}
	reconnect()
	checkProgress()
	if s.ownsCharacter() || s.health != 0 || s.selected.Xp != xp {
		t.Fatal("dead knight reentry", s.health, s.selected.Xp-xp)
	}
	must(party.pulse(now.Add(time.Second)))
	if !s.ownsCharacter() || s.health != s.base().hp*.65 || distance3(position(s.selected), town) > 75 {
		t.Fatal("town restart", s.health, position(s.selected))
	}
	reconnect()
	checkProgress()
	if !s.ownsCharacter() || s.health != s.base().hp*.65 || s.selected.Xp != xp || distance3(position(s.selected), town) > 75 {
		t.Fatal("revived knight reentry", s.health, s.selected.Xp-xp, position(s.selected))
	}
}
