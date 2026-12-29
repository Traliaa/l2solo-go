//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"l2solo/internal/worlddb"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// The fault driver only stops the current writer and loses its response.
// Leader selection and reconnect are independent of this injection.
type cutConnector struct {
	driver.Connector
	barrier atomic.Pointer[soloBarrier]
	cut     func() error
	after   bool
}
type cutConn struct {
	*stdlib.Conn
	control               *cutConnector
	delivery, goods, solo bool
}
type cutTx struct {
	driver.Tx
	conn *cutConn
}

func (c *cutConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, e := c.Connector.Connect(ctx)
	if e != nil {
		return nil, e
	}
	return &cutConn{Conn: conn.(*stdlib.Conn), control: c}, nil
}
func (c *cutConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	c.delivery, c.goods, c.solo = false, false, false
	tx, e := c.Conn.BeginTx(ctx, o)
	if e != nil {
		return nil, e
	}
	return cutTx{tx, c}, nil
}
func (c *cutConn) ExecContext(ctx context.Context, s string, a []driver.NamedValue) (driver.Result, error) {
	if strings.Contains(s, "UPDATE public.solo_pickups SET result") {
		c.solo = true
	}
	if strings.Contains(s, "UPDATE public.local_loot_journal SET delivered_at") {
		c.delivery = true
	}
	return c.Conn.ExecContext(ctx, s, a)
}
func (c *cutConn) QueryContext(ctx context.Context, s string, a []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(s, "PartyGoodsWrite") {
		c.goods = true
	}
	return c.Conn.QueryContext(ctx, s, a)
}
func (t cutTx) Commit() error {
	c := t.conn.control
	if t.conn.solo {
		if b := c.barrier.Load(); b != nil {
			return b.interrupt(t.Tx)
		}
		return t.Tx.Commit()
	}
	if !t.conn.delivery || !t.conn.goods || c.cut == nil {
		return t.Tx.Commit()
	}
	stop := c.cut
	c.cut = nil
	if c.after {
		if e := t.Tx.Commit(); e != nil {
			return e
		}
	}
	if e := stop(); e != nil {
		return e
	}
	if !c.after {
		return t.Tx.Commit()
	}
	return io.ErrUnexpectedEOF
}

func liveHunt(t *testing.T, ctx context.Context, dirs []string, ports []int, password string, links []*pgLink, solo bool) {
	t.Helper()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("L2SOLO_LOCAL_BOT_HA", "1")
	var hosts []string
	for i, p := range ports {
		if i < len(links) {
			p = links[i].port
		}
		hosts = append(hosts, fmt.Sprintf("127.0.0.1:%d", p))
	}
	// Put a read-only cascade first. A plain first-reachable connection would fail.
	slices.Reverse(hosts)
	cfg, e := pgx.ParseConfig("postgres://solo@" + strings.Join(hosts, ",") + "/postgres?sslmode=disable&connect_timeout=2")
	must(e)
	cfg = worlddb.Writer(cfg)
	cfg.Password = password
	control := &cutConnector{Connector: stdlib.GetConnector(*cfg)}
	db := sql.OpenDB(control)
	defer func() { must(db.Close()) }()
	db.SetMaxOpenConns(8)
	g := huntFixture(t, db, 0, false)()
	configureHunt(g, journalGroups)
	flat := g.geo
	g.geo = &region{lookup: func([2]int32) *region { return flat }}
	setupHuntDrops(g, true)
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups), writeTimeout: 10 * time.Second}
	must(w.enter(ctx))
	sessions := slices.Clone(w.owned)
	if len(sessions) != 3000 {
		t.Fatal("missing bots")
	}
	dead := make([]bool, len(g.mobiles))
	kills := 0
	now := time.Now()
	tick := func() {
		now = now.Add(100 * time.Millisecond)
		must(w.pulseWithContext(ctx, now))
		for i, n := range g.mobiles {
			if !dead[i] && n.hp == 0 {
				kills++
			}
			dead[i] = n.hp == 0
		}
	}
	for i := 0; i < 200 && kills == 0; i++ {
		tick()
	}
	if kills == 0 {
		t.Fatal("no combat")
	}
	var guests []*guest
	if links != nil {
		guests = joinGuests(t, ctx, g)
		defer func() {
			for _, c := range guests {
				_ = c.Close()
			}
		}()
	}
	watch, cancel := context.WithCancel(ctx)
	finished := make(chan error, 2)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; i < 2; i++ {
			err := followLocalPrimary(watch, dirs[i], dirs[i+1])
			finished <- err
			if err != nil {
				return
			}
		}
	}()
	defer func() { cancel(); <-stopped }()
	for phase := 0; phase < 2; phase++ {
		checkSync(t, db, ports[phase])
		control.after = phase == 1
		if links != nil {
			for _, c := range guests {
				c.probe(t)
			}
			// Force the normal periodic account check inside the first partition.
			if phase == 0 && !solo {
				time.Sleep(15100 * time.Millisecond)
			}
		}
		var picks []packet
		for _, c := range guests {
			picks = append(picks, c.offer(t, g, phase+1))
		}
		var start time.Time
		if solo {
			b := &soloBarrier{after: phase == 1, ready: make(chan struct{}, 2), release: make(chan struct{})}
			control.barrier.Store(b)
			for i, c := range guests {
				c.request(t, picks[i])
			}
			for range guests {
				select {
				case <-b.ready:
				case <-time.After(4 * time.Second):
					t.Fatal("missing player commit")
				}
			}
			start = time.Now()
			links[phase].close()
			control.barrier.Store(nil)
			close(b.release)
			verifyPartition(t, ctx, ports[phase], ports[phase+1], password)
			verifySoloStandby(t, ctx, ports[phase+1], password, phase)
			must(exec.CommandContext(ctx, "pg_ctl", "-D", dirs[phase], "-w", "-m", "immediate", "stop").Run())
			tick()
		} else {
			control.cut = func() error {
				start = time.Now()
				if links != nil {
					links[phase].close()
					for i, c := range guests {
						c.request(t, picks[i])
					}
					verifyPartition(t, ctx, ports[phase], ports[phase+1], password)
				}
				return exec.CommandContext(ctx, "pg_ctl", "-D", dirs[phase], "-w", "-m", "immediate", "stop").Run()
			}
			for i := 0; i < 250 && control.cut != nil; i++ {
				tick()
			}
		}
		if start.IsZero() {
			t.Fatal("no loot commit intercepted")
		}
		pause := time.Since(start)
		select {
		case err := <-finished:
			must(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		checkSync(t, db, ports[phase+1])
		t.Logf("cut after_commit=%t pulse_resumed=%s kills=%d", control.after, pause, kills)
		for _, c := range guests {
			c.received(t)
		}
		verifyHunt(t, ctx, &w, sessions, ports[phase+1], kills, guests)
	}
	xp := make([]int64, len(sessions))
	coins := make([]int32, len(sessions))
	for i, s := range sessions {
		xp[i] = s.selected.Xp
		if v := s.actor.progress.Load(); v != nil {
			xp[i] = v.Xp
		}
		coins[i] = s.count(57)
	}
	for i := 1; i <= 440; i++ {
		tick()
		if i%20 != 0 {
			continue
		}
		gained := 0
		for j, s := range sessions {
			if s.selected.Xp > xp[j] && s.count(57) > coins[j] {
				gained++
			}
		}
		if gained == 3000 {
			t.Logf("same sessions with new XP and adena=%d ticks=%d", gained, i)
			break
		}
		if i == 440 {
			t.Fatalf("only %d resumed", gained)
		}
	}
	for _, c := range guests {
		c.probe(t)
	}
	verifyHunt(t, ctx, &w, sessions, ports[2], kills, guests)
	if guests != nil {
		for _, c := range guests {
			must(c.send(packet{9}))
			c.wait(t, 0x7e)
		}
		guests[0].stop()
		t.Log("two TCP players completed both partitions and clean logout")
	}
	must(w.close(ctx))
	if len(g.active) != 0 || db.Stats().InUse != 0 {
		t.Fatal("session leak")
	}
}

func verifyHunt(t *testing.T, ctx context.Context, w *localWorld, sessions []*play, port, kills int, guests []*guest) {
	t.Helper()
	g := w.game
	g.mu.Lock()
	active := len(g.active)
	g.mu.Unlock()
	if !slices.Equal(sessions, w.owned) || active != 3000+len(guests) {
		t.Fatal("session replaced")
	}
	snap := readReplica(t, g.db, false, port)
	for _, c := range guests {
		var money int32
		var stacks, potions int
		for id, row := range snap.items {
			if row[0] == c.id {
				if row[1] == 57 {
					if id != c.coinID {
						t.Fatal("adena object differs from TCP inventory", id, c.coinID)
					}
					money += row[2]
					stacks++
				} else if row[1] != 1060 || row[2] != 20 {
					t.Fatal("unexpected guest item", row)
				} else {
					potions++
				}
				delete(snap.items, id)
			}
		}
		var issued int32
		err := g.db.QueryRowContext(ctx, `SELECT coalesce(sum(amount),0) FROM public.solo_pickups
 WHERE character_id=$1 AND item_id=57 AND (result->>'object_id')::integer=$2 AND delivered_at IS NOT NULL`, c.id, c.coinID).Scan(&issued)
		if err != nil || issued != money {
			t.Fatal("solo ledger differs from inventory", issued, money, err)
		}
		if money != c.coins || stacks != 1 || potions != 1 {
			t.Fatal("guest adena mismatch", money, c.coins)
		}
	}
	if len(guests) > 0 {
		var done, open int
		err := g.db.QueryRowContext(ctx, "SELECT count(delivered_at),count(*) FILTER(WHERE delivered_at IS NULL) FROM public.solo_pickups").Scan(&done, &open)
		if err != nil || open != 0 || done != len(guests)*int(guests[0].coins/17) {
			t.Fatal("solo receipts", done, open, err)
		}
		t.Logf("solo delivered=%d pending=%d", done, open)
	}
	var pending int
	if err := g.db.QueryRowContext(ctx, "SELECT count(*) FROM public.local_loot_journal WHERE delivered_at IS NULL").Scan(&pending); err != nil || pending != 0 {
		t.Fatal("pending", pending, err)
	}
	rows, err := g.db.QueryContext(ctx, "SELECT object_id,xp,sp FROM interlude_characters WHERE owner_name LIKE 'localbot%'")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	matched := 0
	for rows.Next() {
		var id, sp int32
		var xp int64
		if err = rows.Scan(&id, &xp, &sp); err != nil {
			t.Fatal(err)
		}
		s := w.owners[id]
		if s == nil {
			t.Fatal("unknown character", id)
		}
		// The owner imports newly published progress at the next tick.
		localXP, localSP := s.selected.Xp, s.selected.Sp
		if current := s.actor.progress.Load(); current != nil {
			localXP, localSP = current.Xp, current.Sp
		}
		if localXP != xp || localSP != sp {
			t.Fatal("XP/SP mismatch", id)
		}
		matched++
	}
	if rows.Err() != nil || matched != len(sessions) {
		t.Fatal("missing characters", matched, rows.Err())
	}
	// Independently account for every delivered delta per character and item.
	plans, err := g.db.QueryContext(ctx, "SELECT plan FROM public.local_loot_journal WHERE delivered_at IS NOT NULL")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plans.Close() }()
	balance := map[[2]int32]int32{}
	for plans.Next() {
		var raw []byte
		var intent lootIntent
		if err = plans.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &intent); err != nil {
			t.Fatal(err)
		}
		for _, c := range intent.Coins {
			balance[[2]int32{c.ObjectID, 57}] += c.Amount
		}
		for _, v := range intent.Goods {
			balance[[2]int32{v.Owner, v.Item}] += v.After - v.Before
		}
	}
	if plans.Err() != nil {
		t.Fatal(plans.Err())
	}
	counts := map[int32]int{}
	for _, s := range sessions {
		g.mu.Lock()
		present := g.active[s.user]
		g.mu.Unlock()
		if !s.inside || !present || w.owners[s.actor.id] != s {
			t.Fatal("inactive session")
		}
		for _, h := range s.bag() {
			if snap.items[h.ObjectID] != [5]int32{s.actor.id, h.ItemID, h.Quantity, h.EquippedSlot, h.EnchantLevel} {
				t.Fatal("bag mismatch", h.ObjectID)
			}
			delete(snap.items, h.ObjectID)
			if h.ItemID != 1060 {
				balance[[2]int32{s.actor.id, h.ItemID}] -= h.Quantity
			}
			counts[h.ItemID] += int(h.Quantity)
		}
	}
	for id, diff := range balance {
		if diff != 0 {
			t.Fatal("journal differs from bag", id, diff)
		}
	}
	if len(snap.items) != 0 {
		t.Fatal("unmatched items", len(snap.items))
	}
	g.ground.Lock()
	defer g.ground.Unlock()
	t.Logf("kills=%d adena=%d materials=%d equipment=%d ground=%d receipts=%d pending=%d", kills, counts[57], counts[1870], counts[1], len(g.ground.items), len(snap.plans), pending)
	for _, p := range g.ground.items {
		if p.claimed {
			t.Fatal("stranded claim", p.id)
		}
		counts[p.item] += int(p.count)
	}
	if counts[57] != kills*30 || counts[1870] != kills*3 || counts[1] != kills || w.expiredAdena != 0 {
		t.Fatal("drop mismatch", counts, kills)
	}
}
