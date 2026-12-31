package interlude

import (
	"strings"
	"testing"
	"time"
)

// Called only by TestWorldOneTrio on its isolated temporary cluster.
func testBartzRecipeDepotStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	t.Setenv("L2SOLO_BARTZ_RECIPE_DEPOT", "1")
	w := &worldTrio{g: g}
	exec := logisticsSQL(t, w)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	depotTemplates(g)
	g.teachers = map[int32][]int32{}
	tile, err := parseRegion(flatMap(-3464))
	must(err)
	g.geo = &region{tiles: map[[2]int32]*region{{22, 22}: tile}}
	n := &npc{id: 810021, point: point{82100, 148600, -3464}, hp: 1, maxHP: 1, data: &npcData{ID: 30140, Type: "Warehouse", pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_DepositP">Deposit</a></body></html>`}}}
	const user = "w1_starter_4"
	exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	var id, object int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'DepotSmith',57,0,0,0,0,82000,148600,-3464) RETURNING object_id`, user).Scan(&id))
	exec("INSERT INTO interlude_bags(character_id) VALUES($1)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,50000)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,1,1 FROM generate_series(1,91)", id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,x,3 FROM generate_series(6201,6207) x", id)
	must(g.db.QueryRowContext(ctx, "SELECT object_id FROM interlude_items WHERE character_id=$1 AND item_id=6207", id).Scan(&object))
	exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,172,1)", id)
	exec("INSERT INTO interlude_recipes(character_id,recipe_id) VALUES($1,7)", id)
	enter := func() *play {
		s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.visible = map[int32]*npc{n.id: n}
		s.publishPeer()
		w.members = []*play{s}
		w.parties = []*huntingParty{{members: []*play{s}}}
		if s.craftRank() != 1 || s.actor.id != id {
			t.Fatal("smith", s.craftRank(), s.actor.id)
		}
		return s
	}
	s := enter()
	defer func() { s.leave() }()
	check := func(moved int32) {
		t.Helper()
		must(s.loadBags(ctx))
		var rows, total, known int32
		must(g.db.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(quantity),0),
 count(*) FILTER(WHERE object_id=$2 AND item_id=6207 AND quantity=3)
 FROM interlude_warehouse_items WHERE character_id=$1 AND clan_id IS NULL`, id, object).Scan(&rows, &total, &known))
		if rows != moved || total != 3*moved || known != min(1, moved) || len(s.bag()) != 99-int(moved) || s.count(57) != 50000-30*moved ||
			s.count(6201) != 3 || s.count(6202) != 3 || s.count(6207) != 3-3*known {
			t.Fatal("depot", rows, total, known, len(s.bag()), s.count(57), s.count(6207))
		}
	}
	now := time.Now()
	if !w.depotReady(w.parties[0], s, now) || !s.depotNear(n) {
		t.Fatal("smith not ready", s.actor.mapBot, s.health, s.base().hp, len(s.bag()), position(s.selected))
	}
	// The destination is written only after all item debits and the fee.
	exec("ALTER TABLE interlude_warehouse_items ADD CONSTRAINT depot_abort CHECK (item_id <> 6207)")
	if err := w.market(now); err == nil || !strings.Contains(err.Error(), "depot_abort") {
		t.Fatal("expected destination failure", err, s.page)
	}
	check(0)
	exec("ALTER TABLE interlude_warehouse_items DROP CONSTRAINT depot_abort")
	must(w.market(now.Add(2 * time.Second)))
	check(0)
	must(w.market(now.Add(time.Minute)))
	check(5)
	s.leave()
	s = enter()
	check(5)
	must(w.market(now.Add(3 * time.Minute)))
	check(5)
	t.Log("RecipeDepot rollback, retry and relog: 5 stacks, 15 scrolls, 150 adena")
}
