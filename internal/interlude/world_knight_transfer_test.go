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

// Train through normal attack packets and persisted rewards. As in the
// first-fight fixture the opponent has one HP, with CT0 identity and rewards.
func trainHumanTransfer(t *testing.T, s *play, dir string) {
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

// The quest defeat events remain fixtures. Never create proof items,
// edit quest state or set a promotion.
func TestOrdinaryKnightTransferCT0(t *testing.T) { checkHumanTransfer(t, false) }
func TestOrdinaryWizardTransferCT0(t *testing.T) { checkHumanTransfer(t, true) }

func checkHumanTransfer(t *testing.T, wizard bool) {
	parent, child, quest := int32(0), int32(4), int32(402)
	className, owner := "HumanKnight", "w1_starter_25"
	folders := map[int32]string{30417: "default", 30332: "guard", 30289: "villagemaster", 30379: "guard", 30288: "villagemaster"}
	if wizard {
		parent, child, quest = 10, 11, 404
		className, owner = "HumanWizard", "w1_starter_4"
		folders = map[int32]string{30391: "default", 30409: "default", 30410: "default", 30411: "default", 30412: "default", 30413: "default", 30037: "villagemaster"}
	}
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
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	var name string
	must(db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name))
	if name != "ct0_tutorial" {
		t.Fatal("requires isolated database")
	}
	g := &Game{db: db, q: storage.New(db)}
	g.server.ID = 1
	g.report.KnightQuest = !wizard
	g.report.FighterPaths = !wizard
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
	var doc templateXML
	must(readDataXML(filepath.Join(dir, "stats/players/templates/1stClass/"+className+".xml"), &doc))
	promoted, err := doc.build(template{class: child}, curve.Max)
	must(err)
	promoted.curve, promoted.mods = curve, g.mods
	promoted.points = nil
	g.classes[child] = promoted
	if wizard {
		g.report.WizardQuest = true
		must(g.loadLevian(root))
		noQuest, e := os.ReadFile(filepath.Join(dir, "html/noquest.htm"))
		must(e)
		g.stories = stories{"noquest": string(noQuest)}
		g.wizardPages = map[string]string{}
		paths, e := filepath.Glob(filepath.Join(dir, "scripts/quests", wizardQuest, "*.htm"))
		must(e)
		for _, path := range paths {
			raw, e := os.ReadFile(path)
			must(e)
			g.wizardPages[filepath.Base(path)] = string(raw)
		}
		for id := int32(1280); id <= 1292; id++ {
			d, e := g.readItem(root, id)
			must(e)
			g.defs[id] = d
		}
	} else {
		must(g.loadKnightItems(root))
		for _, id := range []int32{1161} {
			d, e := g.readItem(root, id)
			must(e)
			g.defs[id] = d
		}
		g.knightPages, err = loadKnightPages(filepath.Join(dir, "scripts/quests", knightName))
		must(err)
		menu, err := fighterSteps[0].menu(dir, 30288)
		must(err)
		g.fighters = map[int32]fighterMenu{30288: menu}
	}
	d, err := g.readItem(root, 8869)
	must(err)
	g.defs[8869] = d
	g.geo, err = parseRegion(flatMap(-4000))
	must(err)
	pos := point{regionX + 128, regionY + 128, -4000}
	campus := &courseMap{racial: true, knight: true, byID: map[int32][]*npc{}}
	visible := map[int32]*npc{}
	for id, folder := range folders {
		page, e := os.ReadFile(filepath.Join(dir, "html", folder, fmt.Sprintf("%d.htm", id)))
		must(e)
		kind := "Folk"
		switch id {
		case 30332, 30379:
			kind = "Guard"
		case 30289, 30037:
			kind = "VillageMasterPriest"
		case 30288:
			kind = "VillageMasterFighter"
		}
		n := &npc{id: 70000 + id, point: pos, data: &npcData{ID: id, Type: kind, pages: map[int]string{0: string(page)}}}
		campus.byID[id] = []*npc{n}
		visible[n.id] = n
	}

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
	trainHumanTransfer(t, s, dir)
	login()
	if s.base().level != 20 {
		t.Fatal("training not persisted", s.base().level, s.selected.Xp)
	}
	now := time.Now()
	visit := func(id int32) {
		t.Helper()
		now = now.Add(12 * time.Second)
		if busy, e := party.coursePulse(now); e != nil || !busy || s.target != 70000+id {
			t.Fatal("visit", id, s.target, s.journal[quest], s.careerStep(campus).npc, e)
		}
	}
	if wizard {
		for stage, id := range []int32{30391, 30411, 20359, 30411, 30412, 30410, 30412, 30413, 27030, 30413, 30409, 20021, 30409, 30391} {
			if s.journal[404] != int32(stage) {
				t.Fatal("wizard stage", stage, s.journal[404])
			}
			switch stage {
			case 2, 8, 11:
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
			if stage == 2 && (s.count(1280) != 1 || s.count(1281) != 1) || stage == 4 && (s.count(1282) != 1 || s.count(1283) != 1) || stage == 8 && s.count(1287) != 2 {
				t.Fatal("wizard items", stage, s.journal[404])
			}
		}
		if s.count(1292) != 1 || s.journal[404] != 0 {
			t.Fatal("wizard proof", s.count(1292), s.journal[404])
		}
		visit(30037)
		login()
		if s.selected.ClassID != 11 || s.count(1292) != 0 || s.count(8869) != 15 {
			t.Fatal("wizard transfer", s.selected.ClassID, s.count(1292), s.count(8869))
		}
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
