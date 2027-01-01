package interlude

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

// XP and proofs are controlled inputs. Keep one persistent character across
// both transactions and reload it without assigning the promoted class.
func TestQAStoredPromotions(t *testing.T) {
	db := qaCartDB(t)
	for _, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) { checkStoredPromotions(t, db, path) })
	}
}

func checkStoredPromotions(t *testing.T, db *sql.DB, path qaPath) {
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TEMP TABLE interlude_characters(object_id integer primary key,owner_name text,class_id integer,xp bigint);
 CREATE TEMP TABLE interlude_items(object_id serial primary key,character_id integer,item_id integer,quantity integer,equipped_slot integer default -1,enchant_level integer default 0,shadow_minutes integer NOT NULL DEFAULT 0,shadow_tick_ms integer NOT NULL DEFAULT 60000)`)
	defer exec("DROP TABLE pg_temp.interlude_items,pg_temp.interlude_characters")
	exec("INSERT INTO interlude_characters VALUES (1,'probe',$1,0),(2,'other',$1,0)", path.starter)
	g := &Game{db: db, q: storage.New(db)}
	g.experience = &experienceData{ToLevel: make([]int64, 51)}
	g.experience.ToLevel[20], g.experience.ToLevel[40] = 835854, 15422851
	g.defs = itemDefs{}
	reload := func() *play {
		t.Helper()
		c := &character{}
		if err := db.QueryRowContext(ctx, "SELECT object_id,owner_name,class_id,xp FROM interlude_characters WHERE owner_name='probe'").Scan(&c.ObjectID, &c.OwnerName, &c.ClassID, &c.Xp); err != nil || c.ObjectID != 1 {
			t.Fatal(c, err)
		}
		s := &play{game: g, user: c.OwnerName, selected: c, bags: map[int32]bag{}}
		items, err := g.q.ListInterludeItems(ctx, s.user)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			s.bags[c.ObjectID] = append(s.bags[c.ObjectID], held{InterludeItem: item, def: g.defs[item.ItemID]})
		}
		return s
	}
	first := map[int32]fighterStep{4: fighterSteps[0], 19: elfKnightPath, 32: palusPath, 45: raiderPath, 56: artisanPath}[path.first]
	second := warsmithPath
	if path.second != 57 {
		second = fighterStep{}
		for _, route := range pr.Routes(int(path.first)) {
			if route.Class == int(path.second) {
				second = secondFighterStep(route)
			}
		}
	}
	marks := map[int32][]int32{5: {2633, 2734, 2820}, 20: {2633, 3140, 2820}, 33: {2633, 3172, 3307}, 46: {2627, 3203, 3276}, 57: {3119, 3238, 2867}}
	cert := map[int32]int32{4: 1161, 19: 1204, 32: 1244, 45: 1592, 56: 1635}
	if first.parent != path.starter || first.class != path.first || first.level != 20 || first.coupon != 8869 ||
		!slices.Equal(first.proofs, []int32{cert[path.first]}) ||
		second.parent != path.first || second.class != path.second || second.level != 40 || second.coupon != 8870 ||
		!slices.Equal(second.proofs, marks[path.second]) {
		t.Fatal(first, second)
	}
	for tier, step := range []fighterStep{first, second} {
		threshold := g.experience.ToLevel[step.level]
		apply := func(s *play, want error) {
			t.Helper()
			rolled, err := s.tryExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error { return s.applyPromotion(ctx, q, step) })
			if !errors.Is(err, want) || rolled != (want != nil) {
				t.Fatalf("level %d: rollback=%v err=%v want=%v", step.level, rolled, err, want)
			}
		}
		exec("UPDATE interlude_characters SET xp=$1 WHERE object_id=1", threshold)
		for _, id := range step.proofs {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES (2,$1,1)", id)
		}
		last := step.proofs[len(step.proofs)-1]
		for _, id := range step.proofs[:len(step.proofs)-1] {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES (1,$1,1)", id)
		}
		g.defs[step.coupon] = itemDef{stackable: true}
		apply(reload(), errRefused)
		if s := reload(); s.selected.ClassID != step.parent || len(s.bag()) != len(step.proofs)-1+tier {
			t.Fatal("missing proof rollback", s.bag())
		}
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES (1,$1,2),(1,$1,1)", last)
		exec("UPDATE interlude_characters SET xp=$1 WHERE object_id=1", threshold-1)
		apply(reload(), errRefused)
		exec("UPDATE interlude_characters SET xp=$1 WHERE object_id=1", threshold)
		delete(g.defs, step.coupon)
		apply(reload(), errRefused)
		g.defs[step.coupon] = itemDef{stackable: true}
		stale := reload()
		if stale.selected.ClassID != step.parent || stale.count(step.coupon) != 0 || len(stale.bag()) != tier+len(step.proofs)+1 {
			t.Fatal("coupon rollback")
		}
		for _, id := range step.proofs {
			if stale.count(id) == 0 {
				t.Fatal("lost proof", id)
			}
		}
		apply(stale, nil)
		apply(stale, errRefused)
		s := reload()
		if s.selected.ClassID != step.class || s.selected.Xp != threshold || s.count(step.coupon) != 15 {
			t.Fatal(s.selected, s.bag())
		}
		for _, id := range step.proofs {
			if s.count(id) != 0 {
				t.Fatal("proof remains", id)
			}
		}
	}
	s := reload()
	var other int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE character_id=2").Scan(&other); err != nil || other != 4 || len(s.bag()) != 2 || s.count(8869) != 15 || s.count(8870) != 15 {
		t.Fatal(other, s.bag(), err)
	}
}
