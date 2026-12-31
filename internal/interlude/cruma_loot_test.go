package interlude

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type crumaLootCheck struct{ draws int }

// The original level check and grouped x1 algorithm still run. Only the
// random stream is controlled. No inventory or ground item is constructed here.
func prepareCrumaLoot(t *testing.T, root string, s *play, n *npc, mode string) *crumaLootCheck {
	t.Helper()
	g := s.game
	def, err := g.readItem(root, 1805)
	if err != nil || !def.stackable || def.weight != 30 || def.price != 60000 || def.handler != "Recipes" {
		t.Fatal("recipe definition", err)
	}
	g.defs = itemDefs{57: {stackable: true}, 1805: def}
	g.kits = map[int32]json.RawMessage{}
	g.autoLoot = mode == "auto"
	if err := s.loadBags(s.ctx); err != nil || s.count(1805) != 0 {
		t.Fatal("initial bag", err)
	}
	groups := n.data.Groups
	if len(groups) != 3 || groups[2].Chance != 38.1113 || len(groups[2].Items) != 9 {
		t.Fatal("drop groups", len(groups))
	}
	items := groups[2].orderedItems()
	if items[0].ID != 1805 || items[1].ID != 5269 || items[0].Chance != 0.10312 || items[1].Chance != items[0].Chance || items[0].Min != 1 || items[0].Max != 1 {
		t.Fatal("group order", items)
	}
	check := &crumaLootCheck{}
	s.dropRoll = func() float64 {
		check.draws++
		// Two draws each for adena and three jewelry candidates, then the
		// level check and the recipe draw. All remaining candidates miss.
		if check.draws == 10 {
			if mode == "miss" || mode == "return" {
				return 0.000394
			}
			return 0.000392
		}
		return 0.999999
	}
	return check
}

func (check *crumaLootCheck) settle(t *testing.T, s *play, now time.Time, tick func(), mode string, open func() *sql.DB) {
	t.Helper()
	g := s.game
	if check.draws < 10 {
		t.Fatal("no recipe draw", check.draws)
	}
	if mode == "miss" || mode == "return" {
		if len(g.ground.items) != 0 || s.count(1805) != 0 || check.draws != 26 {
			t.Fatal("miss", check.draws)
		}
		return
	}
	if check.draws != 10 {
		t.Fatal("continued after recipe", check.draws)
	}
	var drop *pile
	if mode == "ground" || mode == "restart" || mode == "craft" {
		if len(g.ground.items) != 1 {
			t.Fatal("ground drops", len(g.ground.items))
		}
		for _, v := range g.ground.items {
			drop = v
		}
		if drop.item != 1805 || drop.count != 1 || drop.owner != s.actor.id || drop.stack != 1 || !drop.saved || drop.token == "" || s.count(1805) != 0 {
			t.Fatal("ground identity")
		}
		if !drop.protected(drop.at.Add(15*time.Second-1)) || drop.protected(drop.at.Add(15*time.Second)) {
			t.Fatal("drop protection deadline")
		}
		var copies int
		if err := g.db.QueryRowContext(s.ctx, "SELECT count(*) FROM public.visible_loot WHERE token=$1 AND item_id=1805 AND amount=1", drop.token).Scan(&copies); err != nil || copies != 1 {
			t.Fatal("ground commit", copies, err)
		}
		checkCrumaStranger(t, s, drop, now)
		if mode == "restart" {
			// Synchronize the XP receipt before disconnecting. Ground loot is still younger than 500 ms.
			tick()
			checkCrumaRestart(t, s, drop, open)
			return
		}
	}
	for i := 0; i < 50 && s.count(1805) == 0; i++ {
		tick()
	}
	if s.count(1805) != 1 || len(g.ground.items) != 0 || len(g.ground.pending) != 0 {
		t.Fatal("pickup", mode, s.count(1805), len(g.ground.items), len(g.ground.pending), s.picking, len(s.seen))
	}
	if drop != nil {
		if err := s.processAt(s.ctx, packet{4}.ints(drop.id, 0, 0, 0).bytes(0), now.Add(11*time.Second)); err != nil {
			t.Fatal(err)
		}
		plan := soloPickup{OwnerName: s.user, CharacterID: s.actor.id, ItemID: 1805, Amount: 1, Token: drop.token}
		if err := g.stageSolo(s.ctx, plan); err != nil {
			t.Fatal("repeat reservation", err)
		}
		receipt, err := g.deliverSolo(s.ctx, s.user, drop.token)
		if err != nil || receipt.ObjectID != s.itemObject(1805) {
			t.Fatal("different receipt", err)
		}
		plan.Amount++
		if err := g.stageSolo(s.ctx, plan); err == nil {
			t.Fatal("conflicting receipt")
		}
	}
	if err := g.resumeSolo(s.ctx, s.user); err != nil {
		t.Fatal(err)
	}
	if err := s.loadBags(s.ctx); err != nil || s.count(1805) != 1 {
		t.Fatal("reload", s.count(1805), err)
	}
	var stacks, amount int
	if err := g.db.QueryRowContext(s.ctx, "SELECT count(*),coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=1805", s.actor.id).Scan(&stacks, &amount); err != nil || stacks != 1 || amount != 1 {
		t.Fatal("duplicate", stacks, amount, err)
	}
}

func checkCrumaStranger(t *testing.T, owner *play, v *pile, now time.Time) {
	t.Helper()
	ctx, _, _, key := quest404Database(t)
	c := &character{ObjectID: key.id, OwnerName: key.owner, ClassID: owner.selected.ClassID, Xp: owner.selected.Xp, PosX: v.x, PosY: v.y, PosZ: v.z}
	other := &play{ctx: ctx, game: owner.game, stream: &stream{Conn: &packetSink{}}, user: key.owner, inside: true, worldBot: true, selected: c, bags: map[int32]bag{}, cell: cellID(v.point)}
	other.enter()
	defer other.leave()
	if err := other.syncLoot(now); err != nil || other.seen[v.id] != v || !other.withinPickupRange(v.point) {
		t.Fatal("stranger visibility", err)
	}
	if err := other.pick(v.id, now); err != nil || other.count(1805) != 0 || v.claimed || owner.game.ground.items[v.id] != v {
		t.Fatal("protected pickup", err)
	}
	rows, err := storage.New(owner.game.db).ListInterludeItems(ctx, key.owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ItemID == 1805 {
			t.Fatal("foreign receipt")
		}
	}
}

// Use separate database connections and empty ground stores at both crash boundaries.
func checkCrumaRestart(t *testing.T, s *play, v *pile, open func() *sql.DB) {
	t.Helper()
	restore := func() (*Game, *pile) {
		t.Helper()
		db := open()
		g := &Game{db: db, q: storage.New(db)}
		if err := g.restoreVisible(s.ctx); err != nil {
			t.Fatal(err)
		}
		for _, row := range g.ground.items {
			if row.token == v.token {
				return g, row
			}
		}
		return g, nil
	}
	before, p := restore()
	if p == nil || p.owner != s.actor.id || p.item != 1805 || p.count != 1 || !p.at.Equal(v.at) || !p.protected(v.at.Add(14*time.Second)) || p.protected(v.at.Add(15*time.Second)) {
		t.Fatal("recovered ownership")
	}
	plan := soloPickup{Token: p.token, OwnerName: s.user, CharacterID: p.owner, ItemID: p.item, Amount: p.count}
	if err := before.stageSolo(s.ctx, plan); err != nil {
		t.Fatal("reserve", err)
	}
	after, stale := restore()
	if stale != nil {
		t.Fatal("reserved drop republished")
	}
	if err := s.loadBags(s.ctx); err != nil || s.count(1805) != 0 {
		t.Fatal("premature delivery", err)
	}
	for range 2 {
		if err := after.resumeSolo(s.ctx, s.user); err != nil {
			t.Fatal("resume", err)
		}
	}
	if err := s.loadBags(s.ctx); err != nil || s.count(1805) != 1 {
		t.Fatal("missing or duplicate after recovery", err)
	}
	last, stale := restore()
	if stale != nil {
		t.Fatal("delivered drop republished")
	}
	row, err := last.deliverSolo(s.ctx, s.user, p.token)
	if err != nil || row.ObjectID != s.itemObject(1805) {
		t.Fatal("replayed receipt", err)
	}
	if err := s.loadBags(s.ctx); err != nil || s.count(1805) != 1 {
		t.Fatal("duplicate after replay", err)
	}
}

// Stop before collection. This tests the approach clock independently of
// the random scatter in the PostgreSQL encounter.
func TestQAPickupPulseClock(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.writes = nil
	s.health = 100
	s.selected.Xp = 2400
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = geo
	from := position(s.selected)
	s.cell = cellID(from)
	now := time.Now().Add(-time.Minute)
	v := &pile{point: point{from.x + 160, from.y, from.z}, at: now.Add(-time.Second), duration: 5 * time.Minute, item: 57, count: 1, owner: s.actor.id, saved: true}
	s.game.ground.publish([]*pile{v})
	party := huntingParty{members: []*play{s}, home: from}
	if err := party.pulse(now); err != nil || s.picking != v.id || !s.move.start.Equal(now) {
		t.Fatal("pickup approach clock", s.picking, s.move.start.Sub(now), err)
	}
	s.advance(now.Add(3 * time.Second))
	if !s.withinPickupRange(v.point) || s.count(57) != 0 {
		t.Fatal("pickup approach did not finish")
	}
}
