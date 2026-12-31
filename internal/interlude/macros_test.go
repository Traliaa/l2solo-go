package interlude

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func macroPacket(id int32, name string) packet {
	return packet{0xc1}.ints(id).text(name).text("desc").text("AB").bytes(7, 2, 0, 3).ints(0).bytes(0).text("//admin").bytes(1, 4).ints(5).bytes(9).text("")
}

func TestMacroWire(t *testing.T) {
	b := macroPacket(1000, "Тест")
	for i := range len(b) {
		if _, msg := parseMacro(b[:i]); msg == 0 {
			t.Fatal("truncated", i)
		}
	}
	m, msg := parseMacro(b)
	if msg != 0 || m.Name != "Тест" || len(m.Commands) != 2 || m.Commands[0].Text != "//admin" {
		t.Fatal(m, msg)
	}
	s := &play{}
	if got := s.macroList(macroBook{}); len(got) != 1 || !bytes.Equal(got[0], packet{0xe7}.ints(2).bytes(0, 0, 0)) {
		t.Fatal(got)
	}
	got := s.macroList(macroBook{entries: []clientMacro{m, m}})
	want := packet{0xe7}.ints(3).bytes(0, 2, 1).ints(1000).text("Тест").text("desc").text("AB").bytes(7, 2, 1, 3).ints(0).bytes(0).text("//admin").bytes(2, 4).ints(5).bytes(9).text("")
	if len(got) != 2 || !bytes.Equal(got[0], want) || !bytes.Equal(got[1], want) {
		t.Fatalf("wire %x", got)
	}
	base := func(desc, abbr string, n byte) packet {
		return packet{0xc1}.ints(0).text("A").text(desc).text(abbr).bytes(1, n)
	}
	commands := func(text string) packet {
		return base("", "", 2).bytes(0, 1).ints(12).bytes(0).text(strings.Repeat("x", 253)).bytes(1, 6).ints(1).bytes(0).text(text)
	}
	full := base(strings.Repeat("a", 32), "1234", 12)
	for i := range byte(12) {
		full = full.bytes(i, 3).ints(0).bytes(0).text("")
	}
	for _, tc := range []struct {
		b   packet
		msg int32
	}{
		{full, 0}, {base("", "", 13), 810}, {base("", "12345", 0), 810}, {base(strings.Repeat("a", 33), "", 0), 837},
		{macroPacket(0, ""), 838}, {macroPacket(-1, "x"), 810}, {macroPacket(0, strings.Repeat("a", 41)), 810},
		{packet{0xc1}.ints(0).short(0xd800).short(0), 810}, {base("", "", 1).bytes(0, 7).ints(0).bytes(0).text(""), 810},
		{commands("🙂"), 0}, {commands("🙂x"), 810}, {b.bytes(1), 810},
	} {
		if _, msg := parseMacro(tc.b); msg != tc.msg {
			t.Fatal("validation", msg, tc.msg)
		}
	}
}

func checkMacroWorld(t *testing.T, p gamePack) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pos := p.classes[0].points[0]
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, pos.x, pos.y, pos.z)
	must(err)
	login := func() *play {
		conn := open()
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		s.Conn.(*packetSink).buf.Reset()
		must(s.process(ctx, packet{3}))
		t.Cleanup(s.leave)
		return s
	}
	frame := func(p packet) packet { return append(packet{}.short(uint16(len(p)+2)), p...) }
	s := login()
	if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), frame(packet{0xe7}.ints(2).bytes(0, 0, 0))) {
		t.Fatal("no empty list")
	}
	send := func(b packet) packet {
		t.Helper()
		buf := &s.Conn.(*packetSink).buf
		buf.Reset()
		must(s.process(ctx, b))
		if buf.Len() < 3 {
			t.Fatal("no response")
		}
		return buf.Bytes()[2:]
	}
	check := func(req, want packet) {
		t.Helper()
		if got := send(req); !bytes.Equal(got, want) {
			t.Fatalf("%x got %x want %x", req, got, want)
		}
	}
	bind := func(slot, id int32) packet { return packet{0x33}.ints(4, slot, id, -1) }
	remove := packet{0xc2}.ints(1000)
	check(bind(2, 1000), packet{37})
	check(remove.bytes(0), packet{0x64}.ints(810, 0))
	if got := send(macroPacket(0, "One")); got[0] != 0xe7 || le.Uint32(got[8:]) != 1000 {
		t.Fatalf("create %x", got)
	}
	check(macroPacket(0, "ONE"), packet{0x64}.ints(839, 0))
	check(macroPacket(1001, "unknown"), packet{0x64}.ints(810, 0))
	for _, slot := range []int32{0, 1} {
		s.activeSlot = slot
		check(bind(131, 1000), packet{0x44}.ints(4, 131, 1000, 1))
	}
	s.activeSlot = 0
	for range 2 {
		if got := send(macroPacket(1000, "Edited")); got[0] != 0xe7 || got[6] != 1 {
			t.Fatalf("edit %x", got)
		}
	}
	must(s.process(ctx, packet{0x46}))
	s = login()
	buf := s.Conn.(*packetSink).buf.Bytes()
	m, _ := parseMacro(macroPacket(1000, "Edited"))
	want := (&play{}).macroList(macroBook{entries: []clientMacro{m}})[0]
	if !bytes.Contains(buf, frame(want)) || !bytes.Contains(buf, frame(packet{0x45}.ints(1, 4, 131, 1000, 1))) {
		t.Fatal("missing macro or binding after login")
	}
	// Independent connections to the same character must serialize even when
	// racing a removal against creation of a shortcut in a different slot.
	other := login()
	other.user = "wrong"
	other.selected.OwnerName = other.user
	other.actor.owner = other.user
	must(other.process(ctx, remove))
	other.user = c.owner
	other.selected.OwnerName = c.owner
	other.actor.owner = c.owner
	read := func() macroBook { t.Helper(); book, e := s.readMacros(ctx, s.game.q); must(e); return book }
	if len(read().entries) != 1 {
		t.Fatal("foreign delete")
	}
	race := func(a, b packet) {
		t.Helper()
		var wg sync.WaitGroup
		var first, second error
		wg.Go(func() { first = s.process(ctx, a) })
		wg.Go(func() { second = other.process(ctx, b) })
		wg.Wait()
		must(first)
		must(second)
	}
	// Fail the book write after shortcut deletion. Both class slots must survive.
	_, err = db.ExecContext(ctx, "ALTER TABLE interlude_macros ADD CONSTRAINT test_macro_write CHECK (entries <> '[]'::jsonb) NOT VALID")
	must(err)
	check(remove, packet{37})
	_, err = db.ExecContext(ctx, "ALTER TABLE interlude_macros DROP CONSTRAINT test_macro_write")
	must(err)
	var before int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_shortcuts WHERE character_id=$1 AND kind=4", c.id).Scan(&before))
	if before != 2 || len(read().entries) != 1 {
		t.Fatal("partial delete", before)
	}
	race(remove, bind(3, 1000))
	send(remove)
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_shortcuts WHERE character_id=$1 AND kind=4", c.id).Scan(&count))
	if count != 0 || len(read().entries) != 0 {
		t.Fatal("orphaned binding", count)
	}
	race(macroPacket(0, "abc"), macroPacket(0, "ABC"))
	if book := read(); len(book.entries) != 1 || book.entries[0].ID != 1001 {
		t.Fatal("duplicate or reused ID", book)
	}
	for i := 1; i < 23; i++ {
		send(macroPacket(0, fmt.Sprint(i)))
	}
	race(macroPacket(0, "last"), macroPacket(0, "extra"))
	if book := read(); len(book.entries) != 24 || book.next != 1025 {
		t.Fatal("capacity", book.next)
	}
	check(macroPacket(0, "overflow"), packet{0x64}.ints(797, 0))
	if got := send(macroPacket(1001, "updated")); got[0] != 0xe7 || got[6] != 24 {
		t.Fatal("edit at capacity")
	}
}
