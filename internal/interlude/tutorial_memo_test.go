package interlude

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Exercise the actual exchange and QM packet without booting a world.
// Real creation points inside Gremlin territories. The packet subtest
// starts at land. Ordinary world bots go through the course and attack handlers.
func TestTutorialMemoCT0(t *testing.T) {
	for _, mode := range []string{"ordinary", "packet", "pulse"} {
		t.Run(mode, func(t *testing.T) { checkTutorialMemo(t, mode) })
	}
}
func checkTutorialMemo(t *testing.T, mode string) {
	ordinary := mode != "packet"
	root, dsn := os.Getenv("QA_TUTORIAL_DATA"), os.Getenv("TEST_TUTORIAL_DB")
	if root == "" || dsn == "" {
		t.Skip("requires archived CT0 and disposable ct0_tutorial")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() *sql.DB {
		db, err := sql.Open("pgx", dsn)
		must(err)
		t.Cleanup(func() { must(db.Close()) })
		var name string
		must(db.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&name))
		if name != "ct0_tutorial" {
			t.Fatal("requires isolated tutorial database")
		}
		return db
	}
	db, reader := open(), open()
	classes, err := loadRoster(root, 81)
	must(err)
	curve, err := loadExperience(root)
	must(err)
	var zones spawnList
	must(readDataXML(filepath.Join(root, "data/spawns/Others/Gremlins.xml"), &zones))
	npcAt := func(id int32) *npcData {
		lo := id / 100 * 100
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		must(err)
		for _, r := range rows {
			if r.ID == id {
				return r
			}
		}
		t.Fatal("missing NPC", id)
		return nil
	}
	// Slots mirror world_one_population.sql. Classes without a slot only
	// run the packet checks, never a fictional ordinary population.
	for _, tc := range []struct {
		class, slot, weapon int32
		index               int
		path                string
	}{
		{0, 19, 2369, 0, "TalkingIsland/TalkingIsland"},
		{10, 4, 6, 1, "TalkingIsland/TalkingIsland"},
		{18, 5, 2369, 2, "ElvenTerritory/ElvenVillage"},
		{25, 0, 0, 2, "ElvenTerritory/ElvenVillage"},
		{31, 6, 2369, 3, "DarkElfTerritory/DarkElfVillage"},
		{38, 0, 0, 3, "DarkElfTerritory/DarkElfVillage"},
		{44, 7, 2368, 4, "OrcTerritory/OrcVillage"},
		{49, 0, 0, 4, "OrcTerritory/OrcVillage"},
		{53, 8, 2370, 5, "DwarvenTerritory/DwarvenVillage"},
	} {
		if ordinary && tc.slot == 0 {
			continue
		}
		class, path, lesson := tc.class, tc.path, lessons[tc.index]
		g := &Game{db: db, q: storage.New(db), autoLoot: true}
		g.defs = itemDefs{}
		g.kits = map[int32]json.RawMessage{class: json.RawMessage("[]")}
		base := classes[class]
		base.curve, base.mods = curve, &statMods{}
		g.classes, g.mods = roster{class: base}, base.mods
		if ordinary {
			must(g.loadEquipment(root))
			if len(g.kits[class]) == 0 {
				t.Fatal("missing starter kit", class)
			}
		}
		must(g.loadTutorial(root))
		var spawns spawnList
		must(readDataXML(filepath.Join(root, "data/spawns", path+"NPCs.xml"), &spawns))
		spawn := func(object, id int32) *npc {
			t.Helper()
			for _, group := range spawns.Groups {
				for _, n := range group.NPCs {
					if n.ID == id && n.X != nil {
						return &npc{id: object, data: npcAt(id), point: point{*n.X, *n.Y, *n.Z}}
					}
				}
			}
			t.Fatal("missing spawn", class, id)
			return nil
		}
		helper := spawn(70001, lesson.helper)
		var pos point
		for _, p := range base.points {
			if ordinary && p != base.points[0] || !ordinary && distance3(p, helper.point) > 140 {
				continue
			}
			for _, z := range zones.Groups {
				if z.Zone.includes(p) && len(z.NPCs) > 0 && z.NPCs[0].ID == 18342 && z.NPCs[0].Delay == 15 {
					pos = p
				}
			}
		}
		if pos == (point{}) {
			t.Fatal("missing shared spawn", class, helper.point)
		}
		ctx := t.Context()
		owner := fmt.Sprintf("tutorial_%d", class)
		if ordinary {
			owner = fmt.Sprintf("w1_starter_%d", tc.slot)
			g.server.ID = 1
			geo, e := parseRegion(flatMap(int16(pos.z)))
			must(e)
			g.geo = &region{tiles: map[[2]int32]*region{{(pos.x >> 15) + 20, (pos.y >> 15) + 18}: geo}}
		}
		_, err := db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
		must(err)
		t.Cleanup(func() {
			if _, err := db.Exec("DELETE FROM interlude_characters WHERE owner_name=$1", owner); err != nil {
				t.Error(err)
			}
			if _, err := db.Exec("DELETE FROM player_accounts WHERE username=$1", owner); err != nil {
				t.Error(err)
			}
		})
		created, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: fmt.Sprintf("Lesson%d", class), ClassID: class, PosX: pos.x, PosY: pos.y, PosZ: pos.z, StarterBar: json.RawMessage("[]")})
		must(err)
		if created != 1 {
			t.Fatal("character", class, created)
		}
		var s *play
		var sink *kreedSink
		login := func() {
			t.Helper()
			if s != nil {
				if ordinary {
					must(s.saveSkillState(ctx, time.Now()))
					pos = position(s.selected)
					must(s.savePosition(ctx))
				}
				s.leave()
			}
			sink = &kreedSink{}
			s = &play{game: g, ctx: ctx, user: owner, stream: &stream{Conn: sink}, worldBot: ordinary}
			if ordinary {
				// Follow worldTrio admission, including surface checks and
				// recovery of skills, vitals and tutorial state on EnterWorld.
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if !s.ownsSessionCharacter() || s.selected.ClassID != class || len(s.chars) != 1 {
					t.Fatal("starter admission", class)
				}
				s.publishPeer()
				surface, ok := g.geo.entrySurface(pos)
				if !ok {
					t.Fatal("starter surface", class)
				}
				pos.z = surface.z
				eq := map[int32]int32{}
				for _, item := range s.bag() {
					if item.EquippedSlot >= 0 {
						eq[item.ItemID] += item.Quantity
					}
				}
				shirt, pants := int32(1146), int32(1147)
				if class == 10 {
					shirt, pants = 425, 461
				}
				if eq[shirt] != 1 || eq[pants] != 1 || eq[tc.weapon] != 1 {
					t.Fatal("starter kit", class)
				}
			} else {
				chars, err := g.q.InterludeCharacters(ctx, owner)
				must(err)
				s.inside, s.chars, s.selected, s.target = true, chars, &chars[0], helper.id
				must(s.loadBags(ctx))
				s.enter()
				must(s.resumeTutorial(ctx))
			}
			s.visible = map[int32]*npc{helper.id: helper}
			if position(s.selected) != pos {
				t.Fatal("unexpected movement", class)
			}
		}
		login()
		for _, id := range []int32{30011, 30012, 30056, 30018, 30020, 30021, 30574} {
			page, err := s.firstLesson(id)
			must(err)
			if page != "" || s.quest.Stage != 0 {
				t.Fatal("unregistered helper", class, id)
			}
		}
		if mode == "pulse" {
			checkStarterPulse(t, login, &s, helper, spawn(70003, lesson.master), npcAt(18342), lesson)
			s.leave()
			continue
		}
		if ordinary {
			checkOrdinaryTutorial(t, &s, login, helper, spawn(70003, lesson.master), npcAt(18342), lesson)
			s.leave()
			continue
		}
		must(s.talk(helper, 0))
		if s.quest.Stage != 1 || s.count(6353) != 0 || s.count(5789) != 0 || s.count(5790) != 0 {
			t.Fatal("start", class, s.quest)
		}
		data := npcAt(18342)
		hp := int32(data.Stats.HP.Value)
		mob := &npc{id: 70002, point: pos, data: data, hp: hp, maxHP: hp, respawn: 15 * time.Second}
		g.ground.items = map[int32]*pile{}
		now := time.Now()
		kill := func() {
			s.dropRoll = func() float64 { return .999999 }
			must(s.land(mob, now, hp))
			must(s.syncLoot(now))
		}
		kill()
		login()
		must(s.talk(helper, 0))
		if s.quest.Stage != 2 || s.count(6353) != 0 || s.count(lesson.letter) != 0 || len(s.restoreTutorialMark()) != 0 {
			t.Fatal("premature", class, s.quest)
		}
		// A stale exchange that reaches storage without a gem must roll
		// back the proposed Q255 memo as well as the Q999 transition.
		if err := s.transition(3, 6353); err == nil {
			t.Fatal("accepted missing gem", class)
		}
		var rows int
		must(reader.QueryRowContext(ctx, "SELECT count(*) FROM interlude_quests WHERE character_id=$1 AND quest_id=255", s.selected.ObjectID).Scan(&rows))
		if rows != 0 {
			t.Fatal("memo survived rollback", class)
		}
		now = now.Add(16 * time.Second)
		if mob.health(now, 0) != hp {
			t.Fatal("respawn", class)
		}
		kill()
		if s.count(6353) != 1 {
			t.Fatal("missing gem", class, s.quest, s.count(6353))
		}
		must(s.talk(helper, 0))
		login()
		mark := s.restoreTutorialMark()
		if len(mark) != 3 || !bytes.Equal(mark[0], packet{0xa1}.ints(12)) || !bytes.Equal(mark[1], questSound()) || !bytes.Equal(mark[2], packet{0xa2}.ints(0)) {
			t.Fatal("missing question", class, s.quest, s.tutorialMemo)
		}
		verify := func(memo int32) {
			t.Helper()
			got, err := storage.New(reader).ReadTutorialMemo(ctx, storage.ReadTutorialMemoParams{ObjectID: s.selected.ObjectID, OwnerName: owner})
			must(err)
			if got != memo || s.quest.Stage != 3 || s.count(lesson.letter) != 1 || s.count(6353) != 0 || !hasTutorialShots(s, 1) || s.selected.Xp != 58 || s.selected.Sp != 4 {
				t.Fatal("exchange", class, got, s.quest, s.count(lesson.letter), s.count(5789), s.count(5790), s.selected.Xp, s.selected.Sp)
			}
		}
		verify(3)
		cmd := packet{0x7d}.ints(12)
		must(s.process(ctx, packet{0x7d}.ints(7)))
		must(s.process(ctx, cmd[:4]))
		verify(3)
		login()
		if len(s.restoreTutorialMark()) != 3 {
			t.Fatal("lost unacknowledged mark", class)
		}
		must(s.process(ctx, cmd))
		if len(sink.frames) != 1 || !bytes.Equal(sink.frames[0][2:], packet{0xa0}.text(g.tutorial["tutorial_15"])) {
			t.Fatal("wrong hint", class, len(sink.frames))
		}
		must(s.process(ctx, cmd))
		if len(sink.frames) != 2 || !bytes.Equal(sink.frames[1][2:], packet{37}) {
			t.Fatal("duplicate response", class)
		}
		login()
		must(s.talk(helper, 0))
		verify(4)
		if len(s.restoreTutorialMark()) != 0 || s.question != 0 {
			t.Fatal("replayed hint", class)
		}
		s.leave()
	}
}

func checkOrdinaryTutorial(t *testing.T, current **play, login func(), helper, master *npc, data *npcData, v lesson) {
	t.Helper()
	s := *current
	now := time.Now()
	pos := position(s.selected)
	hp := int32(data.Stats.HP.Value)
	mob := &npc{id: 70002, point: pos, data: data, hp: hp, maxHP: hp, respawn: 15 * time.Second}
	s.game.ground.items = map[int32]*pile{}
	m := &courseMap{racial: true, byID: map[int32][]*npc{helper.data.ID: {helper}, 18342: {mob}}}
	var party huntingParty
	reset := func() {
		s = *current
		s.visible[mob.id] = mob
		s.dropRoll = func() float64 { return .999999 }
		s.combatRoll = func(k int32) int32 { return k / 2 }
		party = huntingParty{members: []*play{s}, campus: m, home: pos}
	}
	reset()
	delete(s.visible, helper.id)
	if s.nearbyTutorial(m, now) != nil {
		t.Fatal("invisible helper")
	}
	s.visible[helper.id] = helper
	course := func() {
		t.Helper()
		_, err := party.coursePulse(now)
		if err != nil {
			t.Fatal("course", err)
		}
	}
	if v.race == 3 && distance3(pos, helper.point) <= 220 {
		t.Fatal("expected walk from Orc spawn", pos)
	}
	for i := 0; i < 30 && s.quest.Stage == 0; i++ {
		s.advance(now)
		course()
		now = now.Add(200 * time.Millisecond)
	}
	if v.race == 3 && position(s.selected) == pos {
		t.Fatal("no approach to Orc helper")
	}
	if s.quest.Stage != 1 || s.qaPilot || s.count(6353) != 0 {
		t.Fatal("ordinary start", s.user, s.quest, s.target, party.trip != nil)
	}
	for fight := 1; fight <= 2; fight++ {
		login()
		reset()
		now = now.Add(16 * time.Second)
		if mob.health(now, 0) != hp {
			t.Fatal("respawn", s.user)
		}
		hits := 0
		for i := 0; i < 300 && mob.hp > 0; i++ {
			before := mob.hp
			s.advance(now)
			course()
			now = now.Add(200 * time.Millisecond)
			if err := s.tick(now); err != nil {
				t.Fatal("combat", s.user, err)
			}
			if mob.hp < before {
				hits++
			}
		}
		if hits < 1 || mob.hp != 0 || s.health <= 0 {
			t.Fatal("ordinary hunt", fight, s.user, mob.hp, hits, s.health, s.target, s.quest)
		}
		if err := s.syncLoot(now); err != nil {
			t.Fatal(err)
		}
		if s.count(6353) != int32(fight-1) {
			t.Fatal("auto pickup", fight, s.user, s.count(6353))
		}
	}
	login()
	reset()
	for i := 0; i < 30 && s.quest.Stage == 2; i++ {
		s.advance(now)
		course()
		now = now.Add(200 * time.Millisecond)
	}
	login()
	reset()
	if s.quest.Stage != 3 || s.count(6353) != 0 || s.count(v.letter) != 1 || !hasTutorialShots(s, 1) || s.selected.Xp != 58 || s.selected.Sp != 4 || s.nearbyTutorial(m, now) != nil || len(s.restoreTutorialMark()) != 3 {
		t.Fatal("ordinary exchange", s.user, s.quest, s.count(6353), s.count(v.letter), s.count(5789), s.count(5790), s.selected.Xp, s.selected.Sp)
	}
	// Reconnect with the letter but without the master in sight. No remote
	// exchange, even when the expected command is replayed by the caller.
	cmd := packet{0x21}.text(fmt.Sprintf("Script Q00999_T0Tutorial %d_02", master.data.ID))
	replay := func() {
		t.Helper()
		if err := s.process(s.ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}
	replay()
	if s.quest.Stage != 3 || s.count(v.letter) != 1 || s.selected.Sp != 4 {
		t.Fatal("remote exchange", s.user)
	}
	s.visible[master.id] = master
	m.byID[v.master] = []*npc{master}
	for i := 0; i < 30 && s.quest.Stage == 3; i++ {
		s.advance(now)
		course()
		now = now.Add(200 * time.Millisecond)
	}
	if s.quest.Stage != 4 || s.target != master.id {
		t.Fatal("master hand-in", s.user, s.quest, s.target, position(s.selected), master.point)
	}
	replay()
	login()
	reset()
	s.visible[master.id] = master
	replay()
	if s.quest.Stage != 4 || s.count(v.letter) != 0 || s.selected.Sp != 54 || s.selected.Xp != 58 || !hasTutorialShots(s, 2) || s.nearbyTutorial(m, now) != nil {
		t.Fatal("master persistence", s.user, s.quest, s.count(v.letter), s.selected.Sp, s.selected.Xp, s.count(5789), s.count(5790))
	}
}

// Q00999 helper exchange, distinct from the later village guide bonus.
func hasTutorialShots(s *play, grants int32) bool {
	switch s.selected.ClassID {
	case 10, 25, 38, 49:
		return s.count(5790) == 100*grants && s.count(5789) == 0
	default:
		return s.count(5789) == 200*grants && s.count(5790) == 0
	}
}

// Start with the nearby NPCs already visible. The scheduler alone must
// talk, fight, wait for the real respawn, collect and hand in the letter.
func checkStarterPulse(t *testing.T, login func(), current **play, helper, master *npc, data *npcData, v lesson) {
	t.Helper()
	s := *current
	pos := position(s.selected)
	hp := int32(data.Stats.HP.Value)
	mob := &npc{id: 70002, point: pos, data: data, hp: hp, maxHP: hp, respawn: 15 * time.Second}
	s.game.ground.items = map[int32]*pile{}
	m := &courseMap{racial: true, byID: map[int32][]*npc{helper.data.ID: {helper}, master.data.ID: {master}, 18342: {mob}}}
	start := func() huntingParty {
		s.cell = cellID(pos)
		s.visible[master.id] = master
		s.visible[mob.id] = mob
		s.dropRoll = func() float64 { return .999999 }
		s.combatRoll = func(k int32) int32 { return k / 2 }
		return huntingParty{members: []*play{s}, campus: m, home: position(s.selected)}
	}
	party := start()
	now := time.Now()
	kills := 0
	for i := 0; i < 750 && s.quest.Stage < 4; i++ {
		before := mob.hp
		if err := party.pulse(now); err != nil {
			t.Fatal("starter pulse", s.user, s.quest, i, err)
		}
		if before > 0 && mob.hp == 0 {
			kills++
		}
		now = now.Add(200 * time.Millisecond)
	}
	if s.quest.Stage != 4 || kills != 2 || s.health <= 0 || s.qaPilot {
		t.Fatal("pulse progress", s.user, s.quest, kills, s.health, s.selected.Xp, s.target, s.count(6353), s.count(v.letter), party.trip != nil)
	}
	login()
	s = *current
	if s.quest.Stage != 4 || s.count(6353) != 0 || s.count(v.letter) != 0 || s.selected.Xp != 58 || s.selected.Sp != 54 || !hasTutorialShots(s, 2) {
		t.Fatal("pulse saved", s.user, s.quest, s.selected.Xp, s.selected.Sp, s.count(5789), s.count(5790))
	}
	// A new party must return to ordinary combat after the script ends.
	// Keep the same dead gremlin and its respawn clock across EnterWorld.
	if s.base().level != 1 || s.base().curve.ToLevel[2] != 68 {
		t.Fatal("wrong level before third fight", s.user)
	}
	party = start()
	for i := 0; i < 750 && s.selected.Xp == 58; i++ {
		before := mob.hp
		if err := party.pulse(now); err != nil {
			t.Fatal("after hand-in", s.user, i, err)
		}
		if before > 0 && mob.hp == 0 {
			kills++
		}
		now = now.Add(200 * time.Millisecond)
	}
	if kills != 3 || s.health <= 0 || s.base().level != 2 {
		t.Fatal("ordinary third fight", s.user, kills, s.health, s.selected.Xp, s.target, mob.hp, party.trip != nil, party.resting)
	}
	// Each successful charge sends MagicSkillUse, including auto-reload
	// before logout. Price those events using the actual equipped weapon.
	shot, other, remaining := int32(5789), int32(5790), int32(400)
	if s.selected.ClassID == 10 {
		shot, other, remaining = 5790, 5789, 200
	}
	d := s.game.defs[shot]
	cost := s.shotCost(d)
	id := s.selected.ObjectID
	prefix := packet{0x48}.ints(id, id, d.shotSkill, d.shotLevel)
	for _, frame := range s.stream.Conn.(*kreedSink).frames {
		if len(frame) > 2 && bytes.HasPrefix(frame[2:], prefix) {
			remaining -= cost
		}
	}
	if cost <= 0 || remaining <= 0 || s.count(shot) != remaining || s.count(other) != 0 {
		t.Fatal("shot accounting", s.user, cost, remaining, s.count(shot), s.count(other))
	}
	login()
	s = *current
	if s.base().level != 2 || s.selected.Xp != 87 || s.selected.Sp != 56 || s.quest.Stage != 4 || s.count(6353) != 0 || s.count(v.letter) != 0 || s.count(shot) != remaining || s.count(other) != 0 {
		t.Fatal("level two saved", s.user, s.quest, s.selected.Xp, s.selected.Sp, s.count(5789), s.count(5790))
	}
}
