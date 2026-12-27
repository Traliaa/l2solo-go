package interlude

import (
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
	talk(30598)
	login()
	talk(30598)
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
