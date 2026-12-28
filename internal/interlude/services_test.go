package interlude

import (
	"database/sql"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"slices"
	"testing"
	"time"
)

func TestServicesPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_CT0_REWARD_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with 014")
	}
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	if err != nil {
		t.Fatal(err)
	}
	if p.teachers == nil {
		t.Fatal("missing services")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, class := range []int32{10, 0, 44, 18, 49} {
		if class != 10 && class != 49 && p.stories == nil {
			continue
		}
		t.Run(fmt.Sprint(class), func(t *testing.T) { checkServices(t, p, db, class) })
	}
}
func checkServices(t *testing.T, p gamePack, db *sql.DB, class int32) {
	var err error
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	user := fmt.Sprintf("service%d", class)
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", user)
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
		must(s.resumeTraining(ctx))
		must(s.resumeStories(ctx))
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
	id := s.selected.ObjectID
	_, err = q.PickInterludeAdena(ctx, storage.PickInterludeAdenaParams{OwnerName: user, ObjectID: id, Amount: 10000})
	must(err)
	gain, err := q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: id, OwnerName: user, GainXp: p.experience.ToLevel[7], GainSp: 500})
	must(err)
	login()
	s.actor.progress.Store(&gain)
	click := func(cmd string) { must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_%s", s.target, cmd)))) }
	send := func(b packet) { must(s.process(ctx, b)) }
	if class == 49 {
		train := func() {
			talk(30571)
			click("SkillList")
			send(packet{0x6c}.ints(1010, 1, 0))
			login()
		}
		talk(30560)
		click("Buy 3056001")
		send(packet{0x1f}.ints(3056001, 1, 1524, 1))
		train()
		if s.selected.Sp != 500 || s.count(1524) != 1 || len(s.learned) != 0 {
			t.Fatal("insufficient SP", s.selected.Sp, s.count(1524), len(s.learned))
		}
		_, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: id, OwnerName: user, GainSp: 20})
		must(err)
		login()
		train()
		train()
		if s.selected.Sp != 0 || s.count(1524) != 0 || len(s.learned) != 1 || s.learned[0].ID != 1010 {
			t.Fatal("Soul Shield after reconnect", s.selected.Sp, s.count(1524), len(s.learned))
		}
		checkSoulShield(t, s)
		return
	}
	if class != 10 {
		if class == 0 || class == 18 {
			checkStories(t, s, talk, login, class == 0)
		}
		if class == 44 {
			t.Run("Paagrio", func(t *testing.T) {
				if p.stories["30578-00"] == "" {
					t.Skip("requires optional CT0 quest 4 pages")
				}
				checkPaagrio(t, s, talk, login)
			})
		}
		if class == 0 || class == 44 {
			checkPhysical(t, s, talk, login)
		}
		return
	}
	talk(30004)
	click("Buy 3000400")
	money := s.count(57)
	send(packet{0x1f}.ints(3000400, 2, 1835, 1, 1835, 1))
	if s.count(57) != money {
		t.Fatal("duplicate row")
	}
	buy := packet{0x1f}.ints(3000400, 3, 1835, 10, 2509, 10, 3947, 10)
	send(buy)
	send(buy)
	if s.count(1835) != 10 || s.count(57) >= money {
		t.Fatal("buy", s.shop, s.count(57), s.page)
	}
	talk(30004)
	click("Sell")
	send(packet{0x1e}.ints(0, 1, s.itemObject(1835), 1835, 1))
	if s.count(1835) != 9 {
		t.Fatal("sell", s.page)
	}
	send(packet{0xd0}.short(5).ints(1835, 1))
	if s.shots.loaded[1] != 1835 || s.count(1835) != 9-s.shotCost(p.defs[1835]) {
		t.Fatal("charge", s.bag())
	}
	must(s.reload(1))
	if s.shots.loaded[1] != 1835 {
		t.Fatal("auto")
	}
	for i, item := range []int32{2509, 3947} {
		send(packet{0x14}.ints(s.itemObject(item), 0))
		if hit, power := s.magicCharge(1000); hit != 700 || power != float64(2+i*2) {
			t.Fatal("magic", hit, power)
		}
		must(s.reload(2))
	}
	talk(30033)
	click("SkillList")
	learn := packet{0x6c}.ints(1177, 2, 0)
	send(learn)
	send(learn)
	send(packet{0x6c}.ints(244, 1, 0)) // insufficient SP, roll back skill insert
	if s.selected.Sp != 260 || s.actor.progress.Load().Sp != 260 {
		t.Fatal("learn", s.selected.Sp, s.trainer, s.page)
	}
	login()
	if len(s.learned) != 1 || s.learned[0].DisplayLevel != 2 {
		t.Fatal("persistence", s.learned)
	}
	_, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: id, OwnerName: user, GainSp: 1000})
	must(err)
	login()
	talk(30033)
	click("SkillList")
	old, _, _ := s.attributes()
	send(packet{0x6c}.ints(244, 1, 0))
	send(packet{0x6c}.ints(249, 1, 0))
	after, _, _ := s.attributes()
	if len(s.learned) != 3 || after.magic <= old.magic || after.attack <= old.attack || after.defence <= old.defence {
		t.Fatal("mastery", len(s.learned), after.magic, after.attack, after.defence)
	}
	talk(30006)
	click("showTeleports")
	money = s.count(57)
	click("teleport NORMAL 0")
	login()
	if distance2(position(s.selected), point{-80749, 149834, -3043}) > 72 || money != s.count(57) {
		t.Fatal("gate", position(s.selected), s.page)
	}
	// Human Mystic, skill tree and Talking Island spellbook shop from CT0.
	award := func(level int, sp int32) {
		t.Helper()
		_, e := q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: id, OwnerName: user, GainXp: p.experience.ToLevel[level] - s.selected.Xp, GainSp: sp})
		must(e)
		login()
	}
	train := func(npcID, skill int32) {
		t.Helper()
		talk(npcID)
		click("SkillList")
		send(packet{0x6c}.ints(skill, 1, 0))
		login()
	}
	check := func(skill, book, sp, count int32, learned bool) {
		t.Helper()
		known := slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
			return d.ID == skill && d.DisplayLevel == 1 && d.Attack != nil && d.Modifier != nil
		})
		if known != learned || s.selected.Sp != sp || s.count(book) != count {
			t.Fatalf("skill %d after login: learned=%t SP=%d books=%d", skill, known, s.selected.Sp, s.count(book))
		}
	}
	award(7, 470-s.selected.Sp)
	train(30033, 1068)
	check(1068, 1048, 470, 0, false)
	talk(30003)
	click("Buy 3000301")
	send(packet{0x1f}.ints(3000301, 3, 1048, 1, 1056, 1, 1058, 1))
	login()
	check(1068, 1048, 470, 1, false)
	train(30010, 1068)
	check(1068, 1048, 470, 1, false)
	train(30033, 1068)
	check(1068, 1048, 0, 0, true)
	train(30033, 1040)
	check(1040, 1058, 0, 1, false)
	award(7, 470)
	train(30033, 1040)
	train(30033, 1040)
	check(1040, 1058, 0, 0, true)
	award(13, 2099)
	train(30033, 1164)
	check(1164, 1056, 2099, 1, false)
	award(14, 0)
	train(30033, 1164) // one SP short, restore the book and roll back the skill
	check(1164, 1056, 2099, 1, false)
	award(14, 1)
	train(30033, 1164)
	train(30033, 1164)
	check(1164, 1056, 0, 0, true)
}
func TestGatePrice(t *testing.T) {
	d := destination{Fee: 101}
	evening := time.Date(2026, 1, 5, 20, 0, 0, 0, time.UTC)
	if d.cost(40, evening) != 0 || d.cost(41, evening) != 50 || d.cost(41, evening.Add(-time.Minute)) != 101 {
		t.Fatal("gate fee")
	}
}

func TestCedricApproach(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 geodata")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	start := point{-71338, 258271, -3104}
	for i, to := range []point{{-71484, 258259, -3104}, {-71416, 258395, -3056}, {-71430, 258385, -3072}} {
		s := testFighter(p, 0, &npc{point: start})
		if got := len(s.approach(to, 60, true, time.Now())) > 0; got != (i == 0) {
			t.Fatal("route", to, got)
		}
		s.leave()
	}
}

func TestSightObstacle(t *testing.T) {
	for _, h := range []int16{48, 56} {
		b := []byte{1}
		for i := range 64 {
			var z int16
			if i == 8 {
				z = h
			}
			b = cell(b, z, 15)
		}
		r, err := parseRegion(append(b, flatMap(0)[3:]...))
		if err != nil {
			t.Fatal(err)
		}
		from, to := point{regionX + 8, regionY + 8, 0}, point{regionX + 40, regionY + 8, 0}
		if r.canSeeTarget(from, to) != (h == 48) {
			t.Fatal("height", h)
		}
	}
}

func TestModifierTrainingPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator datapack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ class, skill, level, cost, book int32 }{
		{49, 1010, 7, 520, 1524}, {44, 1010, 7, 0, 0}, {10, 1010, 7, 0, 0},
		{10, 1040, 7, 470, 1058}, {25, 1040, 7, 520, 1058}, {38, 1040, 7, 470, 1058}, {0, 1040, 7, 0, 0},
		{10, 1068, 7, 470, 1048}, {25, 1068, 7, 520, 1048}, {38, 1068, 7, 470, 1048},
		{10, 1164, 14, 2100, 1056}, {25, 1164, 14, 2100, 1056},
		{38, 1164, 14, 0, 0}, {0, 1068, 7, 0, 0},
	} {
		s := testFighter(p, tc.class, &npc{})
		for _, level := range []int32{tc.level - 1, tc.level} {
			s.selected.Xp = p.experience.ToLevel[level]
			matches := 0
			for _, v := range s.available() {
				if v.ID != tc.skill {
					continue
				}
				matches++
				if v.Level != 1 || v.Cost != tc.cost || len(v.Books) != 1 || v.Books[0].ID != tc.book || v.Books[0].Count != 1 {
					t.Fatalf("unexpected rank or price for %+v", tc)
				}
			}
			if matches > 1 || (matches == 1) != (level == tc.level && tc.cost > 0) {
				t.Fatalf("%+v at level %d: %d offers", tc, level, matches)
			}
		}
		s.leave()
	}
}
