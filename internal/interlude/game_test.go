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
		b := g.issue("alice", d, loginKey)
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
	if successes.Load() != 1 || g.issue("alice", d, loginKey)[0] != 6 {
		t.Fatal("double admission")
	}
}
func TestCT0Templates(t *testing.T) {
	if len(templates()) != 725 {
		t.Fatal("template count or field width")
	}
	for _, v := range starters {
		b := packet{}.text("Tester").ints(v.race, 1, v.class).zero(24).ints(6, 3, 2)
		a, ok := parseCharacter(b)
		if !ok || a.ClassID != v.class || a.Hair != 6 || a.Face != 2 || a.Color != 3 {
			t.Fatal(a)
		}
		c := character{Name: a.Name, ClassID: v.class, OwnerName: "alice", ObjectID: 123}
		if len(userInfo(c)) != 560 || len(selected(c, 5)) != 313 || len(selection([]character{c}, 5)) != 328 {
			t.Fatal(len(userInfo(c)), len(selected(c, 5)), len(selection([]character{c}, 5)))
		}
		for i := range b {
			if _, ok := parseCharacter(b[:i]); ok {
				t.Fatal("truncated", i)
			}
		}
	}
	for _, b := range []packet{
		packet{}.text("bad!").zero(48),
		packet{}.text("Tester").ints(0, 0, 53).zero(36),
		packet{}.text("Tester").ints(0, 0, 1).zero(36),
		packet{}.text("Tester").zero(36).ints(5, 0, 0),
		packet{}.text("Tester").zero(44).ints(-1),
	} {
		if _, ok := parseCharacter(b); ok {
			t.Fatal("invalid character")
		}
	}
}
func TestOnlineRequiresExactEndpoint(t *testing.T) {
	r := storage.InterludeServersRow{ID: 1, Address: "192.0.2.1", Port: 7777}
	g := &Game{server: r}
	b, err := encodeList([]storage.InterludeServersRow{r}, g)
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
