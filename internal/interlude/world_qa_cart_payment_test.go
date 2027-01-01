package interlude

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"l2solo/internal/storage"
)

// Dedicated disposable cluster only, started with -c l2solo.qa_cart=on.
// pg_temp is the entire search path. A replacement connection cannot
// silently fall through to tables in public.
func qaCartDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("QA_CART_PORT") == "" {
		t.Skip("requires disposable QA cart cluster")
	}
	port, err := strconv.ParseUint(os.Getenv("QA_CART_PORT"), 10, 16)
	if err != nil || port == 0 || os.Getenv("QA_CART_PASSWORD") == "" {
		t.Fatal("invalid cart test configuration")
	}
	dsn := fmt.Sprintf("postgres://%s@127.0.0.1:%d/postgres?sslmode=disable&search_path=pg_temp", url.UserPassword("qa_cart", os.Getenv("QA_CART_PASSWORD")), port)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open cart test database")
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	var isolated bool
	if err = db.QueryRowContext(ctx, "SELECT current_setting('l2solo.qa_cart',true)='on' AND current_setting('search_path')='pg_temp' AND inet_server_addr()='127.0.0.1'::inet").Scan(&isolated); err != nil || !isolated {
		t.Fatal("not an isolated QA cart cluster")
	}
	return db
}

func TestQACartPayment(t *testing.T) {
	db := qaCartDB(t)
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	for _, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			testQACartPayment(t, db, path)
		})
	}
}
func testQACartPayment(t *testing.T, db *sql.DB, path qaPath) {
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL)")
	exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL CHECK(quantity>0),equipped_slot integer NOT NULL DEFAULT -1,enchant_level integer NOT NULL DEFAULT 0,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000,CONSTRAINT reject_shots CHECK(item_id<>1835))")
	defer exec("DROP TABLE pg_temp.interlude_items,pg_temp.interlude_characters")
	s, n := qaMixedCart(t, path, 273)
	s.game.db, s.game.q = db, storage.New(db)
	s.game.kits = map[int32]json.RawMessage{}
	exec("INSERT INTO interlude_characters VALUES (1,$1)", s.user)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES (1,57,50000,-1),(1,7000,1,-1),(1,7001,1,7)")
	check := func(money, potions, shots int32) {
		t.Helper()
		if err := s.loadBags(ctx); err != nil {
			t.Fatal(err)
		}
		if s.count(57) != money || s.count(1060) != potions || s.count(1835) != shots {
			t.Fatal("stored balances", s.count(57), s.count(1060), s.count(1835))
		}
	}
	check(50000, 0, 0)
	quote := func() courseStep {
		k := s.huntShotKind()
		budget := s.supplyBudget(true)
		cart := s.budgetCart(s.offers(n), k, true, budget)
		return courseStep{npc: n.data.ID, list: 3008100, restock: &supplyRun{vendor: n, cart: cart, budget: budget}}
	}
	buy := func(step courseStep) error {
		s.target, s.merchant, s.shop = n.id, n.id, step.list
		return s.buyStock(n, step)
	}
	step := quote()
	if cart := step.restock.cart; cart[0].count != 50 || cart[1].count != 4 {
		t.Fatal(cart)
	}
	s.game.tax[n.id] = 20
	if err := buy(step); err != nil {
		t.Fatal(err)
	}
	check(50000, 0, 0)
	s.game.tax[n.id] = 10
	var pgErr *pgconn.PgError
	if err := buy(step); !errors.As(err, &pgErr) || pgErr.ConstraintName != "reject_shots" {
		t.Fatal("expected second-row refusal", err)
	}
	check(50000, 0, 0)
	exec("ALTER TABLE pg_temp.interlude_items DROP CONSTRAINT reject_shots")
	if err := buy(step); err != nil {
		t.Fatal(err)
	}
	check(45022, 50, 4)
	if err := buy(step); err != nil {
		t.Fatal(err)
	}
	check(45022, 50, 4)
	// A fresh quote can use the new tax. The previous request cannot
	// silently use the old ten-percent allowance after money is spent.
	exec("DELETE FROM pg_temp.interlude_items WHERE item_id IN (1060,1835)")
	exec("UPDATE pg_temp.interlude_items SET quantity=50000 WHERE item_id=57")
	check(50000, 0, 0)
	s.game.tax[n.id] = 20
	s.merchant, s.shop = n.id, 3008100
	fresh := quote()
	if cart := fresh.restock.cart; cart[0].count != 46 || cart[0].price != 108 || cart[1].count != 4 || cart[1].price != 8 {
		t.Fatal("new tax", cart)
	}
	exec("UPDATE pg_temp.interlude_items SET quantity=40000 WHERE item_id=57")
	if err := buy(fresh); err != nil {
		t.Fatal(err)
	}
	check(40000, 0, 0)
	if err := buy(fresh); err != nil {
		t.Fatal(err)
	}
	check(40000, 0, 0)
	s.merchant, s.shop = n.id, 3008100
	fresh = quote()
	if cart := fresh.restock.cart; cart[0].count != 37 || cart[1].count != 0 {
		t.Fatal("reduced budget", cart)
	}
	if err := buy(fresh); err != nil {
		t.Fatal(err)
	}
	check(36004, 37, 0)
	if err := buy(fresh); err != nil {
		t.Fatal(err)
	}
	check(36004, 37, 0)

	// A 50,000 purse paid 100 outbound. Reserve 200 for the return.
	exec("DELETE FROM pg_temp.interlude_items WHERE item_id IN (1060,1835)")
	exec("UPDATE pg_temp.interlude_items SET quantity=49840 WHERE item_id=57")
	check(49840, 0, 0)
	s.game.tax[n.id] = 10
	s.merchant, s.shop = n.id, 3008100
	priced := quote()
	run := priced.restock
	run.out.fare, run.back.fare, run.budget = 100, 200, 4700
	run.cart = s.budgetCart(s.offers(n), 1, true, run.budget)
	if run.cart[0].count != 47 || run.cart[1].count != 6 {
		t.Fatal("fare quote", run.cart)
	}
	if err := buy(priced); err != nil {
		t.Fatal(err)
	}
	check(49840, 0, 0)
	exec("UPDATE pg_temp.interlude_items SET quantity=49900 WHERE item_id=57")
	check(49900, 0, 0)
	if err := buy(priced); err != nil {
		t.Fatal(err)
	}
	check(45205, 47, 6)
	// Existing stacks must grow in place.
	exec("UPDATE pg_temp.interlude_items SET quantity=CASE item_id WHEN 57 THEN 50000 WHEN 1060 THEN 4 WHEN 1835 THEN 2 ELSE quantity END")
	check(50000, 4, 2)
	beforeP, beforeS := s.findItem(1060).ObjectID, s.findItem(1835).ObjectID
	s.merchant, s.shop = n.id, 3008100
	if err := buy(quote()); err != nil {
		t.Fatal(err)
	}
	check(45432, 50, 4)
	if s.findItem(1060).ObjectID != beforeP || s.findItem(1835).ObjectID != beforeS || len(s.bag()) != 5 {
		t.Fatal("duplicated stack")
	}
}
