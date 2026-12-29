//go:build localdev && botworldtest

package interlude

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

// A node's WAL receiver clients and game connections share this link.
// An independent control connection remains available to verify fencing.
type pgLink struct {
	port  int
	close func()
}

func linkPG(t *testing.T, dest int) *pgLink {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			a, e := ln.Accept()
			if e != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = a.Close() }()
				b, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", dest), time.Second)
				if e != nil {
					return
				}
				defer func() { _ = b.Close() }()
				stop := context.AfterFunc(ctx, func() { _ = a.Close(); _ = b.Close() })
				defer stop()
				wg.Go(func() { _, _ = io.Copy(b, a); _ = b.Close() })
				_, _ = io.Copy(a, b)
			})
		}
	})
	return &pgLink{ln.Addr().(*net.TCPAddr).Port, sync.OnceFunc(func() { _ = ln.Close(); cancel(); wg.Wait() })}
}

func verifyPartition(t *testing.T, ctx context.Context, old, next int, password string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	time.Sleep(850 * time.Millisecond)
	for _, p := range []int{old, next} {
		cfg, err := pgx.ParseConfig(fmt.Sprintf("postgres://solo@127.0.0.1:%d/postgres?sslmode=disable", p))
		if err != nil {
			t.Fatal(err)
		}
		cfg.Password = password
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(context.Background()) }()
		var standby, isolated bool
		err = conn.QueryRow(ctx, "SELECT pg_is_in_recovery(),NOT EXISTS(SELECT FROM pg_stat_replication WHERE state='streaming')").Scan(&standby, &isolated)
		if err != nil || standby != (p == next) || p == old && !isolated {
			t.Fatal("partition not established", err, standby, isolated)
		}
	}
	t.Log("isolated writer alive, no WAL stream, successor still in recovery before fencing")
}

type guest struct {
	*stream
	id, coins, coinID int32
	stop              func()
	requested         time.Time
}

func (c *guest) wait(t *testing.T, op byte) []byte {
	t.Helper()
	if e := c.SetReadDeadline(time.Now().Add(6 * time.Second)); e != nil {
		t.Fatal(e)
	}
	for {
		b, e := c.read()
		if e != nil {
			t.Fatalf("guest %d waiting for %x: %v", c.id, op, e)
		}
		if b[0] == op {
			return b
		}
	}
}
func (c *guest) inventory(t *testing.T) {
	t.Helper()
	for {
		b := c.wait(t, 0x1b)
		if len(b) < 5 {
			t.Fatal("short inventory")
		}
		if le.Uint16(b[1:]) == 0 {
			continue
		}
		if len(b) != 5+36*int(le.Uint16(b[3:])) {
			t.Fatal("invalid inventory frame")
		}
		var n int32
		for i := 5; i+36 <= len(b); i += 36 {
			if le.Uint32(b[i+6:]) == 57 {
				object := int32(le.Uint32(b[i+2:]))
				if object <= 0 || c.coinID != 0 && c.coinID != object {
					t.Fatal("adena object changed", object, c.coinID)
				}
				c.coinID = object
				n += int32(le.Uint32(b[i+10:]))
			}
		}
		if n != c.coins {
			t.Fatal("wire inventory", n, c.coins, len(b))
		}
		return
	}
}
func (c *guest) probe(t *testing.T) {
	if e := c.send(packet{15}); e != nil {
		t.Fatal(e)
	}
	c.inventory(t)
}
func (c *guest) offer(t *testing.T, g *Game, round int) packet {
	id := c.id + int32(round)*100000
	g.ground.Lock()
	g.ground.items[id] = &pile{id: id, point: point{0, 0, spawnZ}, owner: c.id, item: 57, count: 17, at: time.Now(), duration: time.Minute}
	g.ground.Unlock()
	for {
		b := c.wait(t, 11)
		if len(b) >= 5 && int32(le.Uint32(b[1:])) == id {
			break
		}
	}
	return packet{4}.ints(id, 0, 0, spawnZ).bytes(0)
}
func (c *guest) request(t *testing.T, pick packet) {
	c.requested = time.Now()
	if e := c.send(pick, pick, packet{15}); e != nil {
		t.Fatal(e)
	}
	c.coins += 17
}
func (c *guest) received(t *testing.T) {
	c.inventory(t)
	t.Logf("guest=%d same TCP session adena=%d after duplicate pickup response=%s", c.id, c.coins, time.Since(c.requested))
}
func joinGuests(t *testing.T, parent context.Context, g *Game) []*guest {
	return connectGuests(t, parent, g, false, 0)
}
func connectGuests(t *testing.T, parent context.Context, g *Game, rejoin bool, coins int32) []*guest {
	t.Helper()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "0")
	var ln net.Listener
	var e error
	for port := 7781; port >= 7777; port-- {
		ln, e = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if e == nil {
			break
		}
	}
	must(e)
	g.ln = ln
	g.server = storage.InterludeServersRow{ID: 1, Address: "127.0.0.1", Port: int32(ln.Addr().(*net.TCPAddr).Port)}
	_, e = g.db.ExecContext(parent, "INSERT INTO game_servers(id,name,address,port,chronicle) VALUES(1,'partition','127.0.0.1',$1,'interlude') ON CONFLICT(id) DO UPDATE SET port=excluded.port", g.server.Port)
	must(e)
	ctx, cancel := context.WithCancel(parent)
	done := make(chan error, 1)
	go func() { done <- g.Host(ctx, ln.Addr(), func() {}) }()
	stop := sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	var out []*guest
	for _, user := range []string{"guestone", "guesttwo"} {
		identity := storage.DirectoryAccessParams{Username: user}
		if rejoin {
			must(g.db.QueryRowContext(ctx, "SELECT revision FROM player_accounts WHERE username=$1", user).Scan(&identity.Revision))
		} else {
			must(g.db.QueryRowContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES($1,'fixture') RETURNING revision", user).Scan(&identity.Revision))
			_, e := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: user, Name: user, PosZ: spawnZ})
			must(e)
		}
		dir, e := login.ResumeDirectory(ctx, g.db, identity)
		must(e)
		lk := []byte{1, 2, 3, 4, 5, 6, 7, 8}
		ticket := g.Issue(user, dir, lk)
		if len(ticket) != 9 {
			t.Fatal("ticket denied")
		}
		conn, e := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
		must(e)
		c := &guest{coins: coins, stream: &stream{Conn: conn}, stop: stop}
		t.Cleanup(func() { _ = c.Close() })
		must(c.send(packet{0}.ints(746)))
		hello := c.wait(t, 0)
		k := gameKey{8: 0xc8, 0x27, 0x93, 0x01, 0xa1, 0x6c, 0x31, 0x97}
		copy(k[:8], hello[2:10])
		c.in, c.out = k, k
		must(c.send(packet{8}.text(user).bytes(ticket[5:]...).bytes(ticket[1:5]...).bytes(lk...)))
		c.wait(t, 0x13)
		must(c.send(packet{13}.ints(0)))
		_, rest := readName(c.wait(t, 0x15)[1:])
		c.id = int32(le.Uint32(rest))
		must(c.send(packet{3}))
		c.probe(t)
		out = append(out, c)
	}
	return out
}
