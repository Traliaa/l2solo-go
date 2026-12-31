package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// A qualified Warsmith is the starting condition. No consumables, weapons,
// jewelry, adena or registered recipes are seeded in this character's bag.
func prepareCrumaSmith(t *testing.T, s *play, root string) {
	t.Helper()
	g := s.game
	s.restoreVitals()
	g.teachers = map[int32][]int32{}
	b := g.classes[57]
	b.maxLoad = 30000
	g.classes[57] = b
	if len(s.bag()) != 0 || s.selected.ClassID != 57 || s.base().level != 44 {
		t.Fatal("starting smith")
	}
	for _, pre := range []struct {
		tree            string
		id, rank, level int32
	}{{"1stClass/Artisan", 172, 4, 36}, {"2ndClass/Warsmith", 248, 2, 40}} {
		var doc struct {
			Skills []skillLearn `xml:"skillTree>skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/players/skillTrees", pre.tree+".xml"), &doc); err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(doc.Skills, func(v skillLearn) bool {
			return v.ID == pre.id && v.Level == pre.rank && v.Required == pre.level && v.NPC
		}) {
			t.Fatal("skill tree", pre)
		}
		if _, err := g.db.ExecContext(s.ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,$2,$3)", s.selected.ObjectID, pre.id, pre.rank); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := g.q.LearnedSkills(s.ctx, storage.LearnedSkillsParams{OwnerName: s.user, ObjectID: s.actor.id})
	if err != nil || len(rows) != 2 {
		t.Fatal("starting training", err)
	}
	for _, row := range rows {
		d := skillDefinition{ID: row.SkillID, DisplayLevel: row.SkillLevel, Mode: "P"}
		b.training = append(b.training, skillLearn{ID: row.SkillID, Level: row.SkillLevel, Def: d})
	}
	g.classes[57] = b
	if err := s.resumeTraining(s.ctx); err != nil {
		t.Fatal(err)
	}
}

func checkCrumaSmith(t *testing.T, s *play, root string, reader *sql.DB, now time.Time, returning bool, excuro *npcData) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	g := s.game
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	xml := func(file string, dest any) { t.Helper(); must(readDataXML(filepath.Join(root, "data", file), dest)) }
	var recipes struct {
		Rows []craftRecipe `xml:"item"`
	}
	xml("Recipes.xml", &recipes)
	for _, r := range recipes.Rows {
		if r.ID == 21 {
			g.recipes = map[int32]craftRecipe{r.ID: r}
			g.scrolls = map[int32]int32{r.Scroll: r.ID}
		}
	}
	for _, id := range []int32{72, 883, 1459, 1464, 1785} {
		v, err := g.readItem(root, id)
		must(err)
		g.defs[id] = v
	}
	wantScroll := int32(1)
	if returning {
		wantScroll = 0
	}
	if !s.qaWarsmith() || s.count(1805) != wantScroll || s.count(57) != 0 || s.craftRank() != 4 {
		t.Fatal("qualification", s.qaWarsmith(), s.count(1805), s.count(57), s.craftRank())
	}

	g.autoLoot = true
	var next int32 = 81000
	// Exercise real combat impacts and saved loot on the same flat tile.
	// Arrival and travel to the separate hunting grounds are not simulated.
	hunt := func(id, item int32, draw int, spare bool) int32 {
		t.Helper()
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", id/100*100, id/100*100+99)))
		must(err)
		var data *npcData
		for _, d := range rows {
			if d.ID == id {
				data = d
			}
		}
		if data == nil || data.Level != 44 {
			t.Fatal("source", id)
		}
		next++
		hp := int32(data.Stats.HP.Value)
		n := &npc{id: next, data: data, hp: hp, maxHP: hp, point: position(s.selected)}
		n.x += 24
		s.visible = map[int32]*npc{n.id: n}
		if spare {
			m := &courseMap{drops: map[int32][]int32{883: {20604}}}
			s.qaStartRing(m, n, now)
			if s.qaCrystal.source != n.id {
				t.Fatal("ring source", s.qaCRingEligible(), s.qaRingSlotsReady())
			}
		}
		count := 0
		s.dropRoll = func() float64 {
			count++
			if count == draw {
				return 0.000001
			}
			return .999999
		}
		now = now.Add(8 * time.Second)
		must(s.engageMob(n, now))
		for i := 0; i < 350 && n.hp > 0; i++ {
			now = now.Add(200 * time.Millisecond)
			must(s.tick(now))
		}
		for range 4 {
			now = now.Add(500 * time.Millisecond)
			must(s.tick(now))
		}
		h := s.findItem(item)
		if n.hp != 0 || h == nil || h.Quantity != 1 || s.auto != nil {
			t.Fatal("source fight", id, item, n.hp, s.health, count, s.auto != nil, s.count(item))
		}
		return h.ObjectID
	}
	use := func(obj int32) { t.Helper(); must(s.process(s.ctx, packet{0x14}.ints(obj, 0))) }
	weapon := hunt(20559, 72, 4, false)
	use(weapon)
	if s.shotPouch().preferred != 1464 {
		t.Fatal("weapon", s.shotPouch())
	}
	mp := s.mp
	if !returning {
		scroll := s.itemObject(1805)
		must(s.smithCraft())
		if !slices.Equal(s.botBook, []int32{21}) || s.count(1805) != 0 || s.mp != mp {
			t.Fatal("registration", s.botBook, s.count(1805), s.mp, mp, s.shopIdle(), s.qaCRecipe().ID)
		}
		use(scroll)
		must(s.recipeRequest(packet{0xaf}.ints(21)))
		if s.count(1464) != 0 || s.mp != mp {
			t.Fatal("unfunded craft")
		}
	}
	var worn []int32
	for range 2 {
		id := hunt(20604, 883, 8, false)
		use(id)
		worn = append(worn, id)
	}
	if !s.qaRingSlotsReady() {
		t.Fatal("ring equipment", s.count(883))
	}
	// A separate, unbound drop pays for ore. It is never offered for conversion.
	sale := hunt(20604, 883, 8, false)
	vendor := &npc{id: 74, point: position(s.selected), data: &npcData{Type: "Merchant", ID: 30081, pages: map[int]string{}}}
	s.visible = map[int32]*npc{vendor.id: vendor}
	s.target = vendor.id
	g.shops = map[int32]storeList{}
	g.tax = map[int32]int32{vendor.id: 10}
	s.potion.next = time.Now().Add(time.Minute)
	shop := &courseMap{qaEquipment: true, stores: []townStore{{vendor, 3008100}}}
	var list storeList
	xml("buylists/3008100.xml", &list)
	page, err := os.ReadFile(filepath.Join(root, "data/html/merchant/30081.htm"))
	must(err)
	if !slices.Contains(list.NPCs, int32(30081)) || !slices.ContainsFunc(list.Items, func(v product) bool { return v.ID == 1785 }) {
		t.Fatal("ore list")
	}
	vendor.data.pages[0] = string(page)
	g.shops[3008100] = list
	must(s.shopMenu(vendor, 0, true))
	must(s.process(s.ctx, packet{0x1e}.ints(0, 1, sale, 883, 1)))
	if s.count(57) != 51500 || s.findItem(883) != nil || !s.qaRingSlotsReady() {
		t.Fatal("sale", s.count(57), s.count(883))
	}
	if returning {
		checkDionReturn(t, s, reader, root, excuro)
		return
	}
	fresh := hunt(20604, 883, 8, true)
	if s.qaCrystal.receipt.ObjectID != fresh {
		t.Fatal("receipt", fresh, s.qaCrystal.receipt.ObjectID)
	}
	if !s.shopIdle() || !s.qaSpareCrystal(s.marketItem(fresh, 1, 0x72)) {
		t.Fatal("spare eligibility", s.shopIdle(), time.Until(s.ready), s.qaCSpare(), s.marketItem(fresh, 1, 0x72) != nil, s.findItem(883).InterludeItem == s.qaCrystal.receipt)
	}
	must(s.qaCrystallize(time.Now()))
	must(s.qaCrystallize(time.Now()))
	if s.count(1459) != 41 || s.findItem(883) != nil {
		t.Fatal("conversion", s.count(1459), s.count(883), s.crystalReady.IsZero(), s.journal[216], s.journal[221], s.craftRank())
	}
	for _, id := range worn {
		if !slices.ContainsFunc(s.bag(), func(v held) bool { return v.ObjectID == id && (v.EquippedSlot == 4 || v.EquippedSlot == 5) }) {
			t.Fatal("lost ring", id)
		}
	}
	s.visible = map[int32]*npc{vendor.id: vendor}
	s.target = vendor.id
	must(s.shopMenu(vendor, 3008100, false))
	step := s.qaSupplies(shop, time.Now())
	if step.buy != (offer{id: 1785, price: 275, count: 15}) {
		t.Fatal("ore order", step.buy, s.qaCRecipe().ID, s.supplyBudget(true))
	}
	must(s.buyStock(vendor, step))
	must(s.buyStock(vendor, step))
	if s.count(1785) != 15 || s.count(57) != 47375 {
		t.Fatal("purchase", s.count(1785), s.count(57))
	}
	mp = s.mp
	must(s.smithCraft())
	must(s.recipeRequest(packet{0xaf}.ints(21)))
	must(s.loadBags(s.ctx))
	if s.mp != mp-70 || s.count(1464) != 476 || s.count(1459) != 40 || s.count(1785) != 0 || s.count(1805) != 0 {
		t.Fatal("production", mp, s.mp, s.count(1464), s.count(1459), s.count(1785))
	}
	var books int
	must(reader.QueryRowContext(s.ctx, "SELECT count(*) FROM interlude_recipes WHERE character_id=$1 AND recipe_id=21", s.actor.id).Scan(&books))
	if books != 1 {
		t.Fatal("recipe persisted", books)
	}
	for id, want := range map[int32]int{57: 47375, 1805: 0, 1459: 40, 1785: 0, 1464: 476, 883: 2, 72: 1} {
		var got int
		must(reader.QueryRowContext(s.ctx, "SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=$2", s.actor.id, id).Scan(&got))
		if got != want {
			t.Fatal("database", id, got, want)
		}
	}
	checkProducedShots(t, s, reader, root)
}

// SoulShots.useItem consumes the equipped weapon's count on loading.
// Creature.doAttack discharges only if the attack hits.
func checkProducedShots(t *testing.T, s *play, reader *sql.DB, root string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20600-20699.xml"))
	must(err)
	n := &npc{id: 82001, point: position(s.selected)}
	for _, d := range rows {
		if d.ID == 20604 {
			n.data = d
		}
	}
	if n.data == nil || s.shotCost(s.game.defs[1464]) != 2 {
		t.Fatal("C weapon cost")
	}
	n.x += 24
	n.hp = int32(n.data.Stats.HP.Value)
	n.maxHP = n.hp
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	check := func(want int32, loaded int32) {
		t.Helper()
		var quantity int32
		must(reader.QueryRowContext(s.ctx, "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=1464", s.actor.id).Scan(&quantity))
		if s.shots.loaded[1] != loaded || s.count(1464) != want || quantity != want {
			t.Fatal("shot state", s.shots, s.count(1464), quantity, want)
		}
	}
	toggle := func(on int32) { t.Helper(); must(s.process(s.ctx, packet{0xd0}.short(5).ints(1464, on))) }
	check(476, 0)
	toggle(1)
	toggle(1)
	check(474, 1464)
	// Disconnect after paying for a load and before any regeneration tick.
	s, reader = reconnectCrumaSmith(t, s, reader)
	check(474, 0)
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	now := time.Now()
	strike := func(miss, charged bool) {
		t.Helper()
		stats, _, weapon := s.attributes()
		draw := func(k int32) int32 {
			if miss {
				return k - 1
			}
			return k / 10
		}
		before := n.hp
		must(s.beginWithRoll(now, n, stats, weapon, nil, draw))
		if len(s.pending) != 1 || (s.pending[0].flags&0x10 != 0) != charged || charged && s.pending[0].flags&0x12 != 0x12 {
			t.Fatal("charged attack", len(s.pending))
		}
		must(s.stopAttack())
		must(s.tick(s.pending[0].at))
		if (n.hp == before) != miss || n.hp <= 0 {
			t.Fatal("impact", miss, before, n.hp)
		}
		now = s.ready.Add(time.Millisecond)
	}
	strike(false, false)
	check(474, 0)
	toggle(1)
	toggle(1)
	check(472, 1464)
	strike(true, true)
	check(472, 1464)
	strike(false, true)
	check(470, 1464)
	toggle(0)
	check(470, 1464)
	strike(false, true)
	check(470, 0)
	// A return to character selection reuses play, unlike the disconnect above.
	toggle(1)
	check(468, 1464)
	mana := float64(s.mp) + s.mpPart
	must(s.process(s.ctx, packet{0x46}))
	if s.selected != nil || s.inside || len(s.chars) != 1 {
		t.Fatal("restart selection")
	}
	must(s.process(s.ctx, packet{13}.ints(0)))
	must(s.process(s.ctx, packet{3}))
	if s.botBook != nil || s.shots != (shots{}) || float64(s.mp)+s.mpPart != mana {
		t.Fatal("stale restart state", s.botBook, s.shots, s.mp)
	}
	must(s.process(s.ctx, packet{0xac}.ints(0)))
	if !slices.Equal(s.botBook, []int32{21}) {
		t.Fatal("restart book", s.botBook)
	}
	check(468, 0)
	checkVitalsRestart(t, s, reader)
}

// The second connection takes over the session. The former one observes
// subsequent debits. No bag, charge state or learned recipe is copied.
func reconnectCrumaSmith(t *testing.T, old *play, db *sql.DB) (*play, *sql.DB) {
	t.Helper()
	ctx := old.ctx
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	old.takeDamageAt(7.25, time.Now())
	hp, cp := old.health, old.fieldCP
	if hp <= 0 || hp >= old.base().hp || cp <= 0 {
		t.Fatal("wounded", hp, cp)
	}
	mp := float64(old.mp) + old.mpPart
	if mp <= 0 || mp >= old.base().mp || old.game.db == db {
		t.Fatal("pre-disconnect mana", mp)
	}
	bagBefore := map[int32]storage.InterludeItem{}
	for _, v := range old.bag() {
		bagBefore[v.ObjectID] = v.InterludeItem
	}
	must(old.saveSkillState(ctx, time.Now()))
	old.leave()
	must(old.savePosition(ctx))
	g := &Game{gamePack: old.game.gamePack, server: old.game.server, db: db, q: storage.New(db)}
	updated, err := g.q.SaveCharacterVitals(ctx, storage.SaveCharacterVitalsParams{OwnerName: "wrong_owner", ObjectID: old.selected.ObjectID, Mana: 0})
	must(err)
	if updated != 0 {
		t.Fatal("unowned MP save")
	}
	rows, err := g.q.InterludeCharacters(ctx, old.user)
	must(err)
	if len(rows) != 1 || rows[0].ObjectID != old.selected.ObjectID || !rows[0].CurrentMp.Valid || rows[0].CurrentMp.Float64 != mp {
		t.Fatal("saved mana", mp)
	}
	s := &play{ctx: ctx, game: g, stream: &stream{Conn: &packetSink{}}, user: old.user, worldBot: true, qaPilot: true, chars: rows}
	must(s.loadBags(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	t.Cleanup(s.leave)
	if s.health != hp || s.fieldCP != cp {
		t.Fatal("wounded reentry", hp, s.health, cp, s.fieldCP)
	}
	if float64(s.mp)+s.mpPart != mp || s.shots != (shots{}) || s.craftRank() != 4 || len(s.bag()) != len(bagBefore) {
		t.Fatal("reentry", mp, s.mp, s.shots, s.craftRank(), len(s.bag()))
	}
	for _, v := range s.bag() {
		if bagBefore[v.ObjectID] != v.InterludeItem {
			t.Fatal("item changed", v.ItemID)
		}
	}
	for range 2 {
		must(s.process(ctx, packet{0xac}.ints(0)))
		must(s.process(ctx, packet{0xaf}.ints(21)))
		if !slices.Equal(s.botBook, []int32{21}) || float64(s.mp)+s.mpPart != mp || s.count(1459) != 40 || s.count(57) != 47375 || s.count(1785) != 0 || s.count(1805) != 0 || s.count(1464) != 474 {
			t.Fatal("replayed production", s.botBook, s.mp)
		}
	}
	return s, old.game.db
}
