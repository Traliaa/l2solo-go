package interlude

import (
	"database/sql"
	"fmt"
	"l2solo/internal/storage"
	"os"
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
	for _, class := range []int32{10, 0, 44, 18} {
		if class != 10 && p.stories == nil {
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
	if class != 10 {
		if class == 0 || class == 18 {
			checkStories(t, s, talk, login, class == 0)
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
