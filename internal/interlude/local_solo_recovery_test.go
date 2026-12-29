//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func TestSoloRecovery(t *testing.T) {
	db := botWorldDB(t, "TEST_SOLO_RECOVERY_DB")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	world := huntFixture(t, db, 1, false)
	const owner = "localbot1dps"
	loginAgain := func() *play {
		g := world()
		configureHunt(g, 1)
		g.defs[1870] = itemDef{slot: -1, stackable: true}
		g.defs[1] = itemDef{slot: 7, weaponType: "SWORD"}
		s := &play{ctx: ctx, game: g, user: owner, dir: new(login.Directory), stream: &stream{Conn: botSink{}}}
		must(s.list(ctx))
		s.selected = &s.chars[0]
		return s
	}
	s := loginAgain()
	g := s.game
	p := soloPickup{Token: "material", OwnerName: owner, CharacterID: s.selected.ObjectID, ItemID: 1870, Amount: 3}
	must(goose.Down(db, "migrations"))
	must(goose.Down(db, "migrations"))
	must(g.stageSolo(ctx, p))
	must(g.stageSolo(ctx, p))
	invalid := p
	invalid.Amount++
	if g.stageSolo(ctx, invalid) == nil {
		t.Fatal("token accepted with different amount")
	}
	if _, err := g.deliverSolo(ctx, "localbot1tank", p.Token); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cross-account pickup", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "CREATE SCHEMA other_world;SET LOCAL search_path=other_world")
	must(err)
	if _, err = g.q.WithTx(tx).NextSoloPickup(ctx, owner); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cross-world pending pickup", err)
	}
	must(tx.Rollback())
	if err := goose.Down(db, "migrations"); err == nil || !strings.Contains(err.Error(), "Recover pending") {
		t.Fatal("unsafe downgrade", err)
	}
	// A fresh Game has no old session, pile or in-memory receipt.
	s = loginAgain()
	if s.count(1870) != 3 {
		t.Fatal("undelivered material")
	}
	p.StackID = s.findItem(1870).ObjectID
	p.Token = "stack"
	p.Amount = math.MaxInt32
	if g.stageSolo(ctx, p) == nil {
		t.Fatal("accepted overflow")
	}
	p.Amount = 5
	must(g.stageSolo(ctx, p))
	var wg sync.WaitGroup
	type outcome struct {
		row storage.InterludeItem
		err error
	}
	replay := func(p soloPickup) {
		t.Helper()
		ch := make(chan outcome, 16)
		for range cap(ch) {
			wg.Go(func() { row, err := g.deliverSolo(ctx, owner, p.Token); ch <- outcome{row, err} })
		}
		wg.Wait()
		close(ch)
		var first storage.InterludeItem
		for v := range ch {
			must(v.err)
			if first.ObjectID == 0 {
				first = v.row
			}
			if first != v.row || v.row.ItemID != p.ItemID {
				t.Fatal("unstable receipt", first, v.row)
			}
		}
	}
	replay(p)
	p.Token, p.ItemID, p.Amount, p.StackID = "sword", 1, 1, 0
	must(g.stageSolo(ctx, p))
	replay(p)
	s = loginAgain()
	if s.count(1870) != 8 || s.count(1) != 1 {
		t.Fatal("duplicate goods")
	}
	_, err = db.ExecContext(ctx, "UPDATE public.solo_pickups SET delivered_at=now()-interval '25 hours'")
	must(err)
	p.Token, p.ItemID, p.Amount = "pending", 57, 19
	must(g.stageSolo(ctx, p))
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM public.solo_pickups").Scan(&count))
	if count != 1 {
		t.Fatal("expired receipts", count)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = g.deliverSolo(canceled, owner, p.Token); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Lost response to the reservation itself, followed by another login.
	g.ground.uncertain = map[string]soloPickup{owner: p}
	must(g.resumeSolo(ctx, owner))
	if len(g.ground.uncertain) != 0 {
		t.Fatal("unconfirmed reservation retained")
	}
	s = loginAgain()
	if s.count(57) != 19 || s.count(1870) != 8 || s.count(1) != 1 {
		t.Fatal("wrong inventory on reentry")
	}
	if _, reserved, e := g.reserveAndDeliver(canceled, p, ""); !errors.Is(e, context.Canceled) || reserved {
		t.Fatal("canceled before reservation", reserved, e)
	}
	// The real database commits both stages. The driver hides both replies.
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_SOLO_RECOVERY_DB"))
	must(err)
	masked := sql.OpenDB(lostReply{Connector: stdlib.GetConnector(*cfg)})
	defer func() { _ = masked.Close() }()
	proxy := &Game{db: masked, q: storage.New(masked)}
	p.Amount = 7
	row, reserved, err := proxy.reserveAndDeliver(ctx, p, "")
	must(err)
	if !reserved || row.Quantity != 26 || loginAgain().count(57) != 26 {
		t.Fatal("lost reply on reservation and delivery", row, reserved)
	}
	must(goose.Down(db, "migrations"))
	must(goose.Up(db, "migrations"))
	// A failed claim must leave the entire original snapshot recoverable.
	now := time.Now().UTC()
	s = loginAgain()
	pos := point{100, 200, 300}
	s.cell = cellID(pos)
	s.game.ground.items = map[int32]*pile{
		1: {id: 1, owner: p.CharacterID, point: pos, item: 1870, stack: 1, count: 4, at: now, duration: time.Minute, raidDrop: true},
		2: {id: 2, owner: p.CharacterID, point: pos, item: 1, count: 1, at: now, duration: time.Minute},
	}
	must(s.saveVisible(now))
	must(s.saveVisible(now))
	fresh := loginAgain()
	must(fresh.game.restoreVisible(ctx))
	if len(fresh.game.ground.items) != 2 {
		t.Fatal("missing snapshots")
	}
	for _, v := range fresh.game.ground.items {
		if v.owner != p.CharacterID || v.point != pos || !v.at.Equal(now) || v.duration != time.Minute || v.raidDrop != (v.item == 1870) {
			t.Fatal("changed snapshot")
		}
		plan := soloPickup{OwnerName: owner, CharacterID: v.owner, Token: v.token, ItemID: v.item, Amount: v.count + 1}
		if v.stack == 1 {
			plan.StackID = fresh.findItem(1870).ObjectID
		}
		if fresh.game.stageSolo(ctx, plan) == nil {
			t.Fatal("wrong quantity consumed")
		}
		plan.Amount = v.count
		must(fresh.game.stageSolo(ctx, plan))
		must(fresh.game.stageSolo(ctx, plan))
	}
	recovered := loginAgain()
	must(recovered.game.restoreVisible(ctx))
	swords := map[int32]bool{}
	for _, v := range recovered.bag() {
		if v.ItemID == 1 {
			if v.Quantity != 1 || swords[v.ObjectID] {
				t.Fatal("duplicate sword", v.ObjectID)
			}
			swords[v.ObjectID] = true
		}
	}
	if len(recovered.game.ground.items) != 0 || recovered.count(1870) != 12 || len(swords) != 2 || !swords[s.findItem(1).ObjectID] {
		t.Fatal("restored inventory mismatch", len(recovered.game.ground.items), recovered.count(1870), swords)
	}
	t.Log("restored material and sword exactly once, metadata and failed claim rollback verified")
	t.Log("recovered on login, 16 concurrent retries per item, stable object IDs, cleanup and downgrade checks passed")
}
