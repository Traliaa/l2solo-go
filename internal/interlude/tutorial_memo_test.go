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
// Each test uses a real creation point inside a Gremlin territory.
// Damage starts at the server's land handler, not a simulated client.
func TestTutorialMemoCT0(t *testing.T) {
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
	for race, path := range []string{"TalkingIsland/TalkingIsland", "ElvenTerritory/ElvenVillage", "DarkElfTerritory/DarkElfVillage", "OrcTerritory/OrcVillage", "DwarvenTerritory/DwarvenVillage"} {
		class := []int32{0, 18, 31, 44, 53}[race]
		lesson := lessons[[]int{0, 2, 3, 4, 5}[race]]
		g := &Game{db: db, q: storage.New(db), autoLoot: true}
		g.defs = itemDefs{}
		g.kits = map[int32]json.RawMessage{class: json.RawMessage("[]")}
		must(g.loadTutorial(root))
		base := classes[class]
		base.curve, base.mods = curve, &statMods{}
		g.classes, g.mods = roster{class: base}, base.mods
		var spawns spawnList
		must(readDataXML(filepath.Join(root, "data/spawns", path+"NPCs.xml"), &spawns))
		helper := &npc{id: 70001, data: npcAt(lesson.helper)}
		for _, group := range spawns.Groups {
			for _, n := range group.NPCs {
				if n.ID == lesson.helper && n.X != nil {
					helper.point = point{*n.X, *n.Y, *n.Z}
				}
			}
		}
		var pos point
		for _, p := range base.points {
			if distance3(p, helper.point) > 140 {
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
				s.leave()
			}
			chars, err := g.q.InterludeCharacters(ctx, owner)
			must(err)
			sink = &kreedSink{}
			s = &play{game: g, ctx: ctx, user: owner, stream: &stream{Conn: sink}, inside: true, chars: chars, selected: &chars[0], visible: map[int32]*npc{helper.id: helper}, target: helper.id}
			must(s.loadBags(ctx))
			s.enter()
			must(s.resumeTutorial(ctx))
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
		must(s.talk(helper, 0))
		if s.quest.Stage != 1 || s.count(6353) != 0 || s.count(5789) != 0 {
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
			if got != memo || s.quest.Stage != 3 || s.count(lesson.letter) != 1 || s.count(6353) != 0 || s.count(5789) != 200 || s.selected.Xp != 58 || s.selected.Sp != 4 {
				t.Fatal("exchange", class, got, s.quest, s.count(lesson.letter), s.count(5789), s.selected.Xp, s.selected.Sp)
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
