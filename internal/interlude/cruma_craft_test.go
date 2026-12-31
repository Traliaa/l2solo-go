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
		s.learned = append(s.learned, skillDefinition{ID: row.SkillID, DisplayLevel: row.SkillLevel, Mode: "P"})
	}
}

func checkCrumaSmith(t *testing.T, s *play, root string, reader *sql.DB) {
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
	if !s.qaWarsmith() || s.count(1805) != 1 || s.count(57) != 0 || s.craftRank() != 4 {
		t.Fatal("qualification", s.qaWarsmith(), s.count(1805), s.count(57), s.craftRank())
	}
	now := time.Now().Add(-8 * time.Minute)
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
	scroll := s.itemObject(1805)
	mp := s.mp
	must(s.smithCraft())
	if !slices.Equal(s.botBook, []int32{21}) || s.count(1805) != 0 || s.mp != mp {
		t.Fatal("registration", s.botBook, s.count(1805), s.mp, mp, s.shopIdle(), s.qaCRecipe().ID)
	}
	use(scroll)
	must(s.recipeRequest(packet{0xaf}.ints(21)))
	if s.count(1464) != 0 || s.mp != mp {
		t.Fatal("unfunded craft")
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
	// A fourth, unbound drop pays for ore. It is never offered for conversion.
	sale := hunt(20604, 883, 8, false)
	shop, vendor := qaOreStore(s)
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
	if s.count(57) != 51500 || s.count(883) != 2 {
		t.Fatal("sale", s.count(57), s.count(883))
	}
	fresh := hunt(20604, 883, 8, true)
	if s.qaCrystal.receipt.ObjectID != fresh {
		t.Fatal("receipt", fresh, s.qaCrystal.receipt.ObjectID)
	}
	must(s.qaCrystallize(time.Now()))
	must(s.qaCrystallize(time.Now()))
	if s.count(1459) != 41 || s.count(883) != 2 {
		t.Fatal("conversion", s.count(1459), s.count(883))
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
}
