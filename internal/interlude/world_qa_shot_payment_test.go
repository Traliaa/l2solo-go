package interlude

import (
	"encoding/json"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQASmithShotPayment(t *testing.T) {
	for _, grade := range []string{"D", "C"} {
		t.Run(grade, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_STOCK", "1")
			t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
			db := qaCartDB(t)
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
			exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,class_id integer NOT NULL)")
			exec("CREATE TEMP TABLE interlude_training(character_id integer,skill_id integer,skill_level integer)")
			exec("CREATE TEMP TABLE interlude_recipes(character_id integer,recipe_id integer,PRIMARY KEY(character_id,recipe_id))")
			exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL CHECK(quantity>0),equipped_slot integer NOT NULL DEFAULT -1,enchant_level integer NOT NULL DEFAULT 0,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000)")
			s, r := qaSmithShot(t, grade)
			s.game.db, s.game.q = db, storage.New(db)
			s.game.kits = map[int32]json.RawMessage{}
			exec("INSERT INTO interlude_characters VALUES (1,$1,57)", s.user)
			for _, v := range s.bag() {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES (1,$1,$2,$3)", v.ItemID, v.Quantity, v.EquippedSlot)
			}
			must(s.loadBags(ctx))
			// An obsolete local skill cache cannot authorize a registration.
			must(s.recipeAction(0x14, r.ID, s.findItem(r.Scroll)))
			must(s.loadBags(ctx))
			if s.count(r.Scroll) != 1 || len(s.botBook) != 0 {
				t.Fatal("untrained registration")
			}
			exec("INSERT INTO interlude_training VALUES (1,172,$1)", r.Level)
			m, n := qaOreStore(s)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES (1,57,50000)")
			owned := int32(0)
			if grade == "C" {
				owned = 4
			}
			exec("DELETE FROM pg_temp.interlude_items WHERE item_id=1785")
			if owned != 0 {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES (1,1785,$1)", owned)
			}
			must(s.loadBags(ctx))
			step := s.qaSupplies(m, time.Now())
			need := r.Materials[0].Count - owned
			if step.restock == nil || step.buy != (offer{id: 1785, count: need, price: 275}) {
				t.Fatal("initial quote", step.buy)
			}
			s.game.tax[n.id] = 20
			must(s.buyStock(n, step))
			must(s.loadBags(ctx))
			if s.count(57) != 50000 || s.count(1785) != owned {
				t.Fatal("stale quote charged")
			}
			step = s.qaSupplies(m, time.Now())
			if step.restock == nil || step.buy != (offer{id: 1785, count: need, price: 300}) {
				t.Fatal("revised quote", step.buy)
			}
			must(s.buyStock(n, step))
			s.merchant, s.shop = n.id, step.list
			must(s.buyStock(n, step))
			must(s.loadBags(ctx))
			if s.count(57) != 50000-300*need || s.count(1785) != r.Materials[0].Count {
				t.Fatal("ore payment", s.count(57), s.count(1785))
			}
			order, scroll := s.smithOrder()
			if order.ID != r.ID || scroll == nil {
				t.Fatal("missing order")
			}
			must(s.recipeAction(0x14, r.ID, scroll))
			must(s.recipeAction(0x14, r.ID, scroll))
			// Reconstruct the cache from storage after registration, before crafting.
			s.botBook = nil
			must(s.loadBags(ctx))
			must(s.recipeRequest(packet{0xac}.ints(0)))
			order, scroll = s.smithOrder()
			if order.ID != r.ID || scroll != nil || len(s.botBook) != 1 || s.count(r.Scroll) != 0 {
				t.Fatal("registration recovery", order, scroll, s.botBook)
			}
			craft := packet{0xaf}.ints(r.ID)
			crystal := r.Materials[1].ID
			exec("DELETE FROM pg_temp.interlude_items WHERE item_id=$1", crystal)
			must(s.recipeRequest(craft))
			must(s.loadBags(ctx))
			if s.mp != r.Cost.MP || s.count(1785) != r.Materials[0].Count || s.count(r.Output.ID) != 0 {
				t.Fatal("partial material debit")
			}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(1,$1,1)", crystal)
			must(s.loadBags(ctx))
			must(s.recipeRequest(craft))
			must(s.recipeRequest(craft))
			must(s.loadBags(ctx))
			if s.mp != 0 || s.count(1785) != 0 || s.count(crystal) != 0 || s.count(r.Output.ID) != r.Output.Count {
				t.Fatal("batch payment", s.mp, s.bag())
			}
			on := packet{0xd0}.short(5).ints(r.Output.ID, 1)
			must(s.toggleShot(on))
			must(s.toggleShot(on))
			must(s.loadBags(ctx))
			if s.shots.loaded[1] != r.Output.ID || s.count(r.Output.ID) != r.Output.Count-2 {
				t.Fatal("automatic charge")
			}
			must(s.reload(1))
			must(s.loadBags(ctx))
			if s.shots.loaded[1] != r.Output.ID || s.count(r.Output.ID) != r.Output.Count-4 {
				t.Fatal("automatic reload")
			}
		})
	}
}
