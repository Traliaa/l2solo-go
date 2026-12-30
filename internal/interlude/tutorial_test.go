package interlude

import (
	"bytes"
	"database/sql"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestTutorialPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_CT0_REWARD_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with 013")
	}
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	if err != nil {
		t.Fatal(err)
	}
	if p.tutorial == nil {
		t.Fatal("missing tutorial pack")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for class, idx := range map[int32]int{0: 0, 10: 1, 18: 2, 25: 2, 31: 3, 38: 3, 44: 4, 49: 4, 53: 5} {
		t.Run(fmt.Sprint(class), func(t *testing.T) { checkQuest(t, p, db, class, lessons[idx]) })
	}
}

func checkQuest(t *testing.T, p gamePack, db *sql.DB, class int32, v lesson) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	user := fmt.Sprintf("quest%d", class)
	_, err := db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", user)
	must(err)
	defer func() {
		_, e := db.Exec("DELETE FROM interlude_characters WHERE owner_name=$1", user)
		must(e)
		_, e = db.Exec("DELETE FROM player_accounts WHERE username=$1", user)
		must(e)
	}()
	pos := p.classes[class].points[0]
	q := storage.New(db)
	_, err = q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: user, Name: "Tutor" + fmt.Sprint(class), ClassID: class, PosX: pos.x, PosY: pos.y, PosZ: pos.z})
	must(err)
	s := &play{ctx: ctx, user: user, stream: &stream{Conn: &packetSink{}}, game: &Game{db: db, q: q, gamePack: p}, inside: true, visible: map[int32]*npc{}}
	login := func() {
		s.leave()
		s.chars, err = q.InterludeCharacters(ctx, user)
		must(err)
		s.selected = &s.chars[0]
		must(s.loadBags(ctx))
		s.enter()
		must(s.resumeTutorial(ctx))
	}
	login()
	defer s.leave()
	talk := func(id int32) {
		t.Helper()
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID != id {
					continue
				}
				s.target = n.id
				s.visible[n.id] = n
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
				must(s.talk(n, 0))
				return
			}
		}
		t.Fatal("missing npc", id)
	}
	talk(v.helper)
	if s.quest.Stage != 1 || s.page == "" {
		t.Fatal(s.quest)
	}
	now := time.Now()
	n := &npc{data: &npcData{ID: 18342}, point: pos, id: 123}
	n.data.Level = 1
	n.maxHP = 10
	n.hp = 10
	n.respawn = 15 * time.Second
	s.game.ground.items = map[int32]*pile{}
	must(s.land(n, now, 10))
	if s.question != 3 || len(s.game.ground.items) != 0 {
		t.Fatal("first kill", s.quest)
	}
	login()
	now = now.Add(16 * time.Second)
	if n.health(now, 0) != 10 {
		t.Fatal("revive")
	}
	must(s.land(n, now, 10))
	if len(s.game.ground.items) != 1 {
		t.Fatal("second kill", s.quest)
	}
	for id, item := range s.game.ground.items {
		if item.item != 6353 {
			t.Fatal(item)
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = item.x, item.y, item.z
		must(s.pick(id, now))
	}
	if s.question != 5 || s.itemObject(6353) == 0 {
		t.Fatal("pickup")
	}
	must(s.tutorialHint(packet{0x7d}.ints(5)))
	login()
	talk(v.helper)
	if s.quest.Stage != 3 || s.page == "" || s.itemObject(v.letter) == 0 || s.itemObject(6353) != 0 {
		t.Fatal("exchange", s.quest)
	}
	login()
	talk(v.master)
	cmd := packet{}.text(fmt.Sprintf("Script Q00999_T0Tutorial %d_02", v.master))
	must(s.bypass(packet{}.text("Script Q00999_T0Tutorial 99999_02")))
	if s.quest.Stage != 3 {
		t.Fatal("wrong master")
	}
	if err = s.transition(4, 6353); err == nil {
		t.Fatal("missing item accepted")
	}
	stale := s.quest
	must(s.bypass(cmd))
	must(s.bypass(cmd))
	if s.quest.Stage != 4 || s.itemObject(v.letter) != 0 || s.selected.Sp != 50 {
		t.Fatal("master", s.quest, s.selected.Sp)
	}
	s.quest = stale
	if err = s.transition(4, v.letter); err == nil {
		t.Fatal("stale claim")
	}
	login()
	guide := int32(30598)
	if v.race == 2 {
		guide = 30600
		if s.quest.Stage != 4 || s.quest.GuideReward || len(s.restoreGuide(now)) != 2 {
			t.Fatal("missing route after login", s.quest)
		}
		talk(v.helper)
		if s.page != p.tutorial["30575-05"] {
			t.Fatal("helper did not finish")
		}
		talk(v.master)
		if !hasBypass(s.page, "Script") {
			t.Fatal("missing quest button")
		}
		must(s.bypass(packet{}.text("Script")))
		if s.page == "" || s.page != p.stories["noquest"] {
			t.Fatal("missing ScriptLink response")
		}
		must(s.bypass(cmd))
	}
	talk(guide)
	if !s.masterReminder.IsZero() {
		t.Fatal("guide reminder still armed")
	}
	login()
	if len(s.restoreGuide(now)) != 0 {
		t.Fatal("finished tutorial restored")
	}
	talk(guide)
	totals := map[int32]int32{}
	for _, it := range s.bag() {
		totals[it.ItemID] += it.Quantity
	}
	if !s.quest.GuideReward || totals[8542] != 12 || totals[8594] != 2 || s.selected.Sp != 50 {
		t.Fatal("guide", s.quest, totals)
	}
	switch class {
	case 49:
		if totals[5789] != 200 || totals[5790] != 200 {
			t.Fatal(totals)
		}
	case 10, 25, 38:
		if totals[5790] != 300 {
			t.Fatal(totals)
		}
	default:
		if totals[5789] != 600 {
			t.Fatal(totals)
		}
	}
}

func TestApproachGremlin(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires Living Worlds geodata")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var data *npcData
	for _, m := range p.mobiles {
		if m.data.ID == 18342 {
			data = m.data
			break
		}
	}
	if data == nil {
		t.Fatal("gremlin template")
	}
	n := &npc{data: data, id: 100, point: point{-71453, 258305, -3104}, maxHP: 30, hp: 30}
	s := testFighter(p, 0, n)
	c := s.selected
	c.PosX, c.PosY = -71338, 258271
	now := time.Now()
	s.target = n.id
	act := packet{4}.ints(n.id, 0, 0, 0).bytes(0)
	for i := 0; i < 2; i++ {
		if err = s.action(act, now); err != nil || s.closingOn != n || len(s.pending) != 0 || len(s.move.path) == 0 {
			t.Fatal("approach", err)
		}
		if i == 0 {
			if err = s.action(packet{0x37, 0, 0}, now); err != nil || s.closingOn != nil || len(s.move.path) != 0 {
				t.Fatal("cancel", err)
			}
			s.target = n.id
		}
	}
	now = now.Add(4 * time.Second)
	s.advance(now)
	if err = s.tick(now); err != nil || s.closingOn != nil || len(s.pending) == 0 || n.hp != 30 {
		t.Fatal("delayed strike", err)
	}
	// This line is clipped for walking but visible to CT0 GeoEngine.
	s.leave()
	n.point = point{-71467, 258378, -3104}
	s = testFighter(p, 0, n)
	defer s.leave()
	s.selected.PosX, s.selected.PosY = -71338, 258271
	s.target = n.id
	if err = s.action(act, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Second)
	s.advance(now)
	if err = s.tick(now); err != nil || len(s.pending) == 0 || s.auto != n || !p.geo.canSeeTarget(position(s.selected), n.point) || p.geo.canMoveToTarget(position(s.selected), n.point, geoPolicy{avoidObstructed: true, pathfinding: true}) {
		t.Fatal("visible gremlin refused", err, position(s.selected))
	}
}

func TestDarkStarterReturn(t *testing.T) {
	sink := &kreedSink{}
	s := &play{stream: &stream{Conn: sink}, game: &Game{}, user: "qa", inside: true, visible: map[int32]*npc{}}
	s.actor = &participant{id: 7, owner: s.user}
	s.selected = &character{ObjectID: 7, OwnerName: s.user, ClassID: 31, Sp: 50}
	s.health = 1
	s.game.classes = roster{31: {race: 2}}
	s.game.stories = stories{"noquest": "empty"}
	s.game.tutorial = map[string]string{"30129-04": `<a action="bypass Script">`, "30575-05": "finished", "tutorial_15": "map"}
	s.quest.Stage = 4
	now := time.Unix(100, 0)
	route := s.restoreGuide(now)
	if len(route) != 2 || !bytes.Equal(route[1], packet{0xeb}.ints(0, 1, 12116, 16666, -4610)) || s.journal != (journal{}) {
		t.Fatal(route)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.tutorialTick(now.Add(59 * time.Second)))
	if len(sink.frames) != 0 {
		t.Fatal("early reminder")
	}
	must(s.tutorialTick(now.Add(time.Minute)))
	if s.question != 7 || len(sink.frames) != 3 || !bytes.Equal(sink.frames[0][2:], packet{0xa1}.ints(7)) {
		t.Fatal(sink.frames)
	}
	must(s.tutorialHint(packet{0x7d}.ints(7)))
	if !bytes.Equal(sink.frames[len(sink.frames)-1][2:], packet{0xa0}.text("map")) {
		t.Fatal("missing guide hint")
	}
	for _, id := range []int32{30131, 30404, 30129, 30129} {
		n := &npc{id: id, data: &npcData{ID: id, Type: "Folk"}}
		s.target = n.id
		s.visible[n.id] = n
		must(s.talk(n, 0))
		if id != 30129 {
			if s.page != "finished" {
				t.Fatal(id, s.page)
			}
			continue
		}
		sink.frames = nil
		must(s.process(t.Context(), packet{0x21}.text("Script")))
		if len(sink.frames) != 2 || !bytes.Equal(sink.frames[0][2:], packet{15}.ints(n.id).text("empty").ints(0)) {
			t.Fatal(sink.frames)
		}
		must(s.process(t.Context(), packet{0x21}.text("Script Q00999_T0Tutorial 30129_02")))
		if s.quest.Stage != 4 || s.quest.GuideReward || s.selected.Sp != 50 || s.journal != (journal{}) {
			t.Fatal(s.quest)
		}
	}
	s.quest.GuideReward = true
	if len(s.restoreGuide(now)) != 0 {
		t.Fatal("repeat route after reward")
	}
}
