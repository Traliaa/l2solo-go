package interlude

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Exercise the delivery transaction, registration, conversion, purchase
// and recipe handlers. Equipment, training, XP and the purse are fixtures.
// Only the two relevant XML groups are rolled. No preloaded recipe,
// crystal, Soul Ore or final shot stack is present.
func TestQACGradeSupply(t *testing.T) {
	for _, failure := range []string{"none", "recipe removed", "ring equipped", "credit refused", "session lost"} {
		t.Run(failure, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_STOCK", "1")
			t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
			db := qaDropDB(t)
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
			qaSupplyTables(exec)
			s, m, n := qaRingHunt(t)
			g := s.game
			g.db, g.q, g.autoLoot = db, storage.New(db), true
			g.kits = map[int32]json.RawMessage{}
			s.selected.Xp = 4100
			exec("INSERT INTO interlude_characters VALUES(1,$1,57,4100)", s.user)
			exec("INSERT INTO interlude_training VALUES (1,172,4),(1,248,2)")
			for _, v := range s.bag() {
				exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES(1,$1,$2,$3)", v.ItemID, v.Quantity, v.EquippedSlot)
			}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(1,57,50000)")
			must(s.loadBags(ctx))
			now := time.Now()
			deliver := func(source *npc, draws []float64, want int32) {
				t.Helper()
				got := source.data.roll(s.base().level, func() float64 { x := draws[0]; draws = draws[1:]; return x })
				if len(got) != 1 || got[0].ID != want || got[0].Min != 1 || got[0].Max != 1 {
					t.Fatal("unexpected roll", got)
				}
				v := &pile{item: got[0].ID, count: got[0].Min, source: source.id, owner: s.actor.id, at: now, point: source.location(), duration: 5 * time.Minute, token: newDropToken()}
				must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return saveKillDrops(ctx, q, []*pile{v}) }))
				v.saved = true
				s.qaMarkDrop([]*pile{v})
				claim := func() error {
					return s.shareDrop(nil, map[int32]int32{v.item: v.count}, position(s.selected), false, v)
				}
				must(claim())
				if claim() == nil {
					t.Fatal("replayed drop")
				}
				must(s.loadBags(ctx))
			}
			excuro := &npc{id: 72, data: &npcData{Type: "Monster", Level: 41, ID: 20214, Groups: []dropGroup{excuroMaterials()}}, point: position(s.selected)}
			excuro.data.Reward.XP = 1
			s.visible[excuro.id] = excuro
			m.drops[1805] = []int32{20214}
			p := &huntingParty{members: []*play{s}, campus: m}
			if !s.qaSmithSource(m, excuro, p.qaSmithMaterial(), now) {
				t.Fatal("no local recipe target")
			}
			deliver(excuro, []float64{0, .000393}, 1805)
			scroll := s.qaCScroll()
			if scroll == nil {
				t.Fatal("missing C scroll")
			}
			must(s.recipeAction(0x14, 21, scroll))
			s.botBook = nil
			must(s.recipeRequest(packet{0xac}.ints(0)))
			if s.count(1805) != 0 || s.qaCScroll() != nil || p.qaSmithMaterial() != 883 {
				t.Fatal("registration", s.botBook)
			}
			if s.qaSmithSource(m, n, 883, now) {
				t.Fatal("target above level band")
			}
			s.selected.Xp = 4400
			exec("UPDATE pg_temp.interlude_characters SET xp=4400")
			s.qaStartRing(m, n, now)
			if s.qaCrystal.source != n.id {
				t.Fatal("no local ring target")
			}
			deliver(n, []float64{0, .99, 0, .99, 0, .00035}, 883)
			fresh := s.qaCrystal.receipt.ObjectID
			if fresh <= 5 || !s.qaSpareCrystal(s.marketItem(fresh, 1, 0x72)) {
				t.Fatal("missing fresh receipt", fresh)
			}
			switch failure {
			case "recipe removed":
				exec("DELETE FROM pg_temp.interlude_recipes")
			case "ring equipped":
				exec("UPDATE pg_temp.interlude_items SET equipped_slot=CASE WHEN object_id=$1 THEN 4 ELSE -1 END WHERE object_id IN (2,$1)", fresh)
			case "credit refused":
				exec("ALTER TABLE pg_temp.interlude_items ADD CONSTRAINT refuse_credit CHECK(item_id<>1459)")
			case "session lost":
				s.qaCrystal = qaCrystalRun{}
			}
			err := s.qaCrystallize(time.Now())
			if failure == "credit refused" {
				if err == nil {
					t.Fatal("credit unexpectedly succeeded")
				}
			} else {
				must(err)
			}
			must(s.qaCrystallize(time.Now()))
			must(s.loadBags(ctx))
			var old, total int
			must(db.QueryRowContext(ctx, "SELECT count(*) FILTER(WHERE object_id IN(2,3,4)),count(*) FROM pg_temp.interlude_items WHERE item_id=883").Scan(&old, &total))
			if old != 3 {
				t.Fatal("old jewelry lost")
			}
			if failure != "none" {
				if total != 4 || s.count(1459) != 0 || s.count(57) != 50000 {
					t.Fatal("unsafe conversion", total, s.count(1459))
				}
				return
			}
			if total != 3 || s.count(1459) != 41 {
				t.Fatal("wrong yield", total, s.count(1459))
			}
			shop, merchant := qaOreStore(s)
			step := s.qaSupplies(shop, time.Now())
			if step.restock == nil || step.buy != (offer{id: 1785, price: 275, count: 15}) {
				t.Fatal("ore quote", step.buy)
			}
			must(s.buyStock(merchant, step))
			r, v := s.smithOrder()
			if r.ID != 21 || v != nil {
				t.Fatal("missing order", r.ID, v)
			}
			must(s.recipeRequest(packet{0xaf}.ints(r.ID)))
			must(s.loadBags(ctx))
			if s.count(1459) != 40 || s.count(1785) != 0 || s.count(1464) != 476 || s.count(57) != 45875 || s.mp != 0 {
				t.Fatal("final inventory", s.count(1459), s.count(1785), s.count(1464), s.count(57), s.mp)
			}
		})
	}
}

func qaSupplyTables(exec func(string, ...any)) {
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,class_id integer NOT NULL,xp bigint NOT NULL)")
	exec("CREATE TEMP TABLE interlude_items(object_id serial PRIMARY KEY,character_id integer NOT NULL,item_id integer NOT NULL,quantity integer NOT NULL CHECK(quantity>0),equipped_slot integer NOT NULL DEFAULT -1,enchant_level integer NOT NULL DEFAULT 0,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000)")
	exec("CREATE TEMP TABLE interlude_training(character_id integer,skill_id integer,skill_level integer,PRIMARY KEY(character_id,skill_id))")
	exec("CREATE TEMP TABLE interlude_recipes(character_id integer,recipe_id integer,PRIMARY KEY(character_id,recipe_id))")
	exec("CREATE TEMP TABLE interlude_quests(character_id integer,quest_id integer,stage integer,path_counter integer)")
	exec("CREATE TEMP TABLE interlude_shortcuts(character_id integer,kind integer,target_id integer)")
	for _, name := range []string{"interlude_profession_pets", "interlude_dragons", "interlude_sin_eaters"} {
		exec("CREATE TEMP TABLE " + name + "(control_id integer)")
	}
}
