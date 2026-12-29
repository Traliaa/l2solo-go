package interlude

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/time/rate"
	"l2solo/internal/storage"
)

func TestGMWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_GM")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sink := &packetSink{}
	s := &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: sink}, visible: map[int32]*npc{}}
	t.Cleanup(s.leave)
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	s.flood = rate.NewLimiter(rate.Inf, 1)
	check := func(cmd, want string) {
		t.Helper()
		sink.buf.Reset()
		b := packet{0x21}.text(cmd)
		if strings.HasPrefix(strings.TrimSpace(cmd), "//") || strings.HasPrefix(cmd, ".") {
			b = packet{0x38}.text(cmd).ints(0)
		}
		must(s.process(ctx, b))
		data := sink.buf.Bytes()
		if want == "" && (cmd == ".admin" || cmd == "//admin" || cmd == "admin_admin") {
			if len(data) < 3 || data[2] != 0x4a || !bytes.Contains(data, packet{}.text("Панель недоступна. Проверьте права GM этого персонажа на выбранном сервере.")) {
				t.Fatal("missing denial", cmd)
			}
			return
		}
		if want == "" {
			if len(data) != 3 || data[2] != 37 {
				t.Fatal("unexpected access", cmd)
			}
			return
		}
		if len(data) < 9 || data[2] != 15 {
			t.Fatal("no menu", cmd)
		}
		page, _ := readText(data[7:], 1024)
		if !strings.Contains(page, want) {
			t.Fatal(cmd, page)
		}
	}
	board := func(want bool) {
		t.Helper()
		sink.buf.Reset()
		must(s.process(ctx, packet{0x57}.ints(0)))
		data := sink.buf.Bytes()
		if len(data) < 3 || data[2] != 0x6e || bytes.Contains(data, packet{}.text("bypass admin_admin")[:len("bypass admin_admin")*2]) != want {
			t.Fatal("wrong GM link visibility", want)
		}
	}
	setDisabled := func(v bool) {
		_, e := db.ExecContext(ctx, "UPDATE player_accounts SET disabled=$1 WHERE username=$2", v, c.owner)
		must(e)
	}
	setDisabled(false)
	change := func(enable bool, revision int32) {
		n, e := s.game.q.ChangeCharacterGM(ctx, storage.ChangeCharacterGMParams{Actor: "admin", CharacterID: c.id, OwnerName: c.owner, GrantGm: enable, Expected: revision})
		must(e)
		if n != 1 {
			t.Fatal("change failed")
		}
	}
	board(false)
	check(".admin", "")
	check("//admin", "")
	check("admin_status", "")
	check("admin_admin", "")
	change(true, 0)
	s.flood = rate.NewLimiter(0, 0)
	board(true)
	s.flood = rate.NewLimiter(rate.Inf, 1)
	check(".admin", "GM console")
	for _, kind := range []int32{1, 3, 4, 8} {
		sink.buf.Reset()
		must(s.process(ctx, packet{0x38}.text(".AdMiN").ints(kind)))
		if data := sink.buf.Bytes(); len(data) < 3 || data[2] != 15 {
			t.Fatal("menu in chat", kind)
		}
	}
	check(" //ADMIN  ", "GM console")
	check("//admin", "GM console")
	check("admin_admin", "GM console")
	check("admin_status", "World sessions:")
	check("admin_position", fmt.Sprint(c.id))
	check("admin_kill", "")
	check("admin_position 1", "")
	setDisabled(true)
	board(false)
	check(".admin", "")
	check("admin_status", "")
	setDisabled(false)
	change(false, 1)
	board(false)
	check(".admin", "")
	check("admin_admin", "")
	check("admin_position", "")
}
