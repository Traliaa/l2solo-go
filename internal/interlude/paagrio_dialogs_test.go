package interlude

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"l2solo/internal/storage"
)

// scripts/check_paagrio.py supplies an empty PostgreSQL cluster and a fresh pack.
func TestPaagrioDialogsPostgres(t *testing.T) {
	stand := os.Getenv("TEST_CT0_PAAGRIO_STAND")
	if stand == "" {
		t.Skip("requires disposable quest 4 stand")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if !regexp.MustCompile(`^/tmp/paagrio-[a-zA-Z0-9_]+$`).MatchString(stand) {
		t.Fatal("expected local temporary cluster")
	}
	dsn := "host=" + stand + " user=postgres dbname=postgres sslmode=disable"
	root := filepath.Join(stand, "game")
	p, err := loadGamePack(root, "")
	must(err)
	folder := filepath.Join(root, "data", "scripts", "quests", paagrio)
	pages := map[string]string{}
	for _, key := range []string{"30578-00", "30578-01", "30578-02", "30578-03", "30578-04", "30578-05", "30578-06", "30585-01", "30585-02", "alreadycompleted"} {
		path := filepath.Join(folder, key+".htm")
		if key == "alreadycompleted" {
			path = filepath.Join(root, "data", "html", key+".htm")
		}
		b, err := os.ReadFile(path)
		must(err)
		if len(b) == 0 || p.stories[key] != string(b) {
			t.Fatalf("loader mismatch for %s", key)
		}
		pages[key] = string(b)
	}
	db, err := sql.Open("pgx", dsn)
	must(err)
	defer func() { _ = db.Close() }()
	const user = "paagriotest"
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", user)
	must(err)
	q := storage.New(db)
	pos := p.classes[44].points[0]
	created, err := q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: user, Name: "GiftTest", ClassID: 44, PosX: pos.x, PosY: pos.y, PosZ: pos.z})
	must(err)
	if created != 1 {
		t.Fatal("missing orc")
	}
	g := &Game{db: db, q: q, gamePack: p}
	var s *play
	sink := &packetSink{}
	send := func(b packet) { t.Helper(); must(s.process(ctx, b)) }
	login := func() {
		t.Helper()
		if s != nil {
			s.leave()
		}
		s = &play{game: g, user: user, ctx: ctx, stream: &stream{Conn: sink}}
		must(s.list(ctx))
		send(packet{13}.ints(0))
		send(packet{3})
		if !s.inside {
			t.Fatal("EnterWorld")
		}
	}
	login()
	defer func() { s.leave() }()
	dialog := func(cmd, key string) {
		t.Helper()
		sink.buf.Reset()
		send(packet{0x21}.text(cmd))
		want := packet{15}.ints(s.target).text(pages[key]).ints(0)
		matches := 0
		for sink.buf.Len() > 0 {
			header := sink.buf.Next(2)
			if len(header) != 2 {
				t.Fatal("short header")
			}
			n := int(le.Uint16(header)) - 2
			if n < 1 || n > sink.buf.Len() {
				t.Fatal("bad frame")
			}
			b := sink.buf.Next(n)
			if b[0] == 15 {
				if !bytes.Equal(b, want) {
					t.Fatalf("wrong dialog for %s", key)
				}
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("expected one %s dialog, got %d", key, matches)
		}
	}
	visit := func(id int32, key string) {
		t.Helper()
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID != id {
					continue
				}
				// Position at the loaded spawn. Visibility and both clicks go through the server.
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
				must(s.syncNPCs())
				click := packet{4}.ints(n.id, n.x, n.y, n.z).bytes(0)
				if s.target != n.id {
					send(click)
				}
				send(click)
				if s.target != n.id {
					t.Fatalf("wrong target for %d", id)
				}
				dialog("Script", key)
				return
			}
		}
		t.Fatalf("missing spawn %d", id)
	}
	clubs := func() int32 {
		var total int32
		for _, v := range s.bag() {
			if v.ItemID == 4 {
				total += v.Quantity
			}
		}
		return total
	}
	before := clubs()
	visit(30578, "30578-01")
	_, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: s.selected.ObjectID, OwnerName: user, GainXp: p.experience.ToLevel[2]})
	must(err)
	login()
	visit(30578, "30578-02")
	dialog("Script "+paagrio+" 30578-03.htm", "30578-03")
	visit(30578, "30578-04")
	dialog("Script "+paagrio+" 30578-05.htm", "30578-05")
	for i, id := range []int32{30566, 30585, 30562, 30560, 30559, 30587} {
		visit(id, "30585-01")
		visit(id, "30585-02")
		if i == 2 {
			login()
		}
		if s.count(int32(1541+i)) != 1 || clubs() != before {
			t.Fatalf("gift %d", id)
		}
	}
	login()
	if s.journal[4] != 2 {
		t.Fatal("incomplete after reconnect")
	}
	visit(30578, "30578-06")
	login()
	if clubs() != before+1 || s.journal[4] != -1 {
		t.Fatal("missing persisted first reward")
	}
	visit(30578, "alreadycompleted")
	login()
	if clubs() != before+1 || s.journal[4] != -1 {
		t.Fatal("wrong reward or stage after replay")
	}
	for id := int32(1541); id <= 1546; id++ {
		if s.count(id) != 0 {
			t.Fatal("retained gift", id)
		}
	}
}
