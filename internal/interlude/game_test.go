package interlude

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func TestOneUsePlayTicket(t *testing.T) {
	g := &Game{pending: map[string]pass{}, active: map[string]bool{}}
	d := new(login.Directory)
	loginKey := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	issue := func() []byte {
		b := g.Issue("alice", d, loginKey)
		if len(b) != 9 || b[0] != 7 {
			t.Fatal(b)
		}
		return packet{}.bytes(b[5:]...).bytes(b[1:5]...).bytes(loginKey...)
	}
	key := issue()
	v := g.pending["alice"]
	v.expires = time.Now().Add(-time.Second)
	g.pending["alice"] = v
	if g.take("alice", key) != nil {
		t.Fatal("expired")
	}
	key = issue()
	if g.take("bob", key) != nil || g.take("alice", key[:8]) != nil {
		t.Fatal("wrong owner or truncated")
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if g.take("alice", key) == d {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 || g.Issue("alice", d, loginKey)[0] != 6 {
		t.Fatal("double admission")
	}
}
func TestCT0Templates(t *testing.T) {
	if len(fixtureRoster().templates()) != 725 {
		t.Fatal("template count or field width")
	}
	for _, v := range starters {
		b := packet{}.text("Tester").ints(v.race, 1, v.class).zero(24).ints(6, 3, 2)
		a, reason := parseCharacter(b)
		if reason != characterOK || a.ClassID != v.class || a.Hair != 6 || a.Face != 2 || a.Color != 3 {
			t.Fatal(a)
		}
		c := character{Name: a.Name, ClassID: v.class, OwnerName: "alice", ObjectID: 123}
		if len(fixtureRoster().userInfo(c, nil)) != 560 || len(fixtureRoster().selected(c, 5, 720)) != 313 || len(fixtureRoster().selection([]character{c}, 5, nil)) != 328 {
			t.Fatal(len(fixtureRoster().userInfo(c, nil)), len(fixtureRoster().selected(c, 5, 720)), len(fixtureRoster().selection([]character{c}, 5, nil)))
		}
		for i := range b {
			if _, reason := parseCharacter(b[:i]); reason == characterOK {
				t.Fatal("truncated", i)
			}
		}
	}
	for _, b := range []packet{
		packet{}.text("bad!").zero(48),
		packet{}.text("Tester").ints(0, 0, -1).zero(36),
		packet{}.text("Tester").ints(0, 0, 1).zero(36),
		packet{}.text("Tester").zero(36).ints(5, 0, 0),
		packet{}.text("Tester").zero(44).ints(-1),
	} {
		if _, reason := parseCharacter(b); reason == characterOK {
			t.Fatal("invalid character")
		}
	}
}
func TestOnlineRequiresExactEndpoint(t *testing.T) {
	r := storage.InterludeServersRow{ID: 1, Address: "192.0.2.1", Port: 7777}
	g := &Game{server: r}
	b, err := encodeList([]storage.InterludeServersRow{r}, map[int32]*route{r.ID: {row: r}})
	if err != nil || !bytes.Equal(b[16:19], []byte{100, 0, 1}) {
		t.Fatal(b, err)
	}
	r.Port++
	if g.available([]storage.InterludeServersRow{r}, 1) {
		t.Fatal("stale endpoint")
	}
}
func TestGameProtocolOrder(t *testing.T) {
	s := &play{chars: []character{{Name: "Tester"}}}
	for _, p := range []packet{{3}, {13}, packet{13}.ints(1), packet{13}.ints(-1)} {
		if s.process(t.Context(), p) == nil {
			t.Fatal("invalid transition")
		}
	}
}
func FuzzCharacter(f *testing.F) {
	f.Add([]byte(packet{}.text("Tester").zero(48)))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = parseCharacter(b) })
}

func TestCreationRules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason int32
	}{
		{"", 3}, {"1", characterOK}, {"9Эльф", characterOK}, {"短", characterOK}, {"A_", 4}, {"Hero!", 4}, {"𐐀", 4}, {"0123456789abcdef", characterOK}, {"0123456789abcdefg", 3},
	} {
		body := packet{}.text(tc.name).ints(99, 2, 53).zero(24).ints(6, 3, 2)
		c, reason := parseCharacter(body)
		if reason != tc.reason {
			t.Fatalf("%q: %d", tc.name, reason)
		}
		if reason == characterOK && (c.Name != tc.name || c.Sex != 1 || c.ClassID != 53) {
			t.Fatal(c)
		}
	}
}

func TestWorldSelection(t *testing.T) {
	rows := []storage.InterludeServersRow{
		{ID: 1, Address: "127.0.0.1", Port: 7777},
		{ID: 2, Address: "127.0.0.1", Port: 7778},
		{ID: 255, Address: "127.0.0.1", Port: 7779},
	}
	var w Worlds
	games := map[int32]*Game{}
	for _, r := range rows[1:] {
		games[r.ID] = &Game{server: r, pending: map[string]pass{}, active: map[string]bool{}}
		if _, err := w.Attach(r, games[r.ID].Issue); err != nil {
			t.Fatal(err)
		}
	}
	b, err := w.List(rows)
	if err != nil || len(b) != 69 || b[2] != 2 || b[18] != 0 || b[39] != 1 || b[60] != 1 {
		t.Fatal(b, err)
	}
	d := new(login.Directory)
	key := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	if w.Ticket(rows, 1, "alice", d, key) != nil {
		t.Fatal("offline world")
	}
	play := w.Ticket(rows, 255, "alice", d, key)
	if len(play) != 9 {
		t.Fatal(play)
	}
	ticket := packet{}.bytes(play[5:]...).bytes(play[1:5]...).bytes(key...)
	if games[2].take("alice", ticket) != nil || games[255].take("alice", ticket) != d || games[255].take("alice", ticket) != nil {
		t.Fatal("ticket accepted outside selected world or replayed")
	}
	rows[1].Port++
	if w.Ticket(rows, 2, "alice", d, key) != nil {
		t.Fatal("stale endpoint")
	}
}

func TestInterludeMapButton(t *testing.T) {
	sink := &packetSink{}
	s := &play{stream: &stream{Conn: sink}, game: &Game{}, selected: &character{ObjectID: 9}, inside: true, target: 77}
	for range 2 {
		if err := s.process(t.Context(), packet{0xcd}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(sink.buf.Bytes(), []byte{8, 0, 0x9d, 0x81, 6, 0, 0, 0}) || s.target != 77 {
			t.Fatalf("map frame %x target %d", sink.buf.Bytes(), s.target)
		}
		sink.buf.Reset()
	}
	if err := s.process(t.Context(), packet{0xcd, 1}); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s, 37)
	s.inside = false
	if err := s.process(t.Context(), packet{0xcd}); err == nil || sink.buf.Len() != 0 {
		t.Fatal("map before EnterWorld")
	}
}
