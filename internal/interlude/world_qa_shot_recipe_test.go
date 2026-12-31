package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

// CT0 Recipes.xml 20/21. The weapon consumes two units in this fixture.
func qaSmithShot(t *testing.T, grade string) (*play, craftRecipe) {
	t.Helper()
	s := qaMidHunter(t, qaPaths[4])
	s.selected.ClassID, s.selected.Xp = 57, 4000
	r := craftRecipe{ID: 20, Scroll: 1804, Level: 2, Kind: "dwarven", Chance: 100, Materials: []craftItem{{1785, 3}, {1458, 1}}, Output: craftItem{1463, 156}}
	r.Cost.Name, r.Cost.MP = "MP", 40
	if grade == "C" {
		r.ID, r.Scroll, r.Level, r.Cost.MP = 21, 1805, 4, 70
		r.Materials = []craftItem{{1785, 15}, {1459, 1}}
		r.Output = craftItem{1464, 476}
	}
	s.mp = r.Cost.MP
	s.learned = []skillDefinition{{ID: 172, DisplayLevel: r.Level}}
	s.botBook = []int32{}
	g := s.game
	tpl := g.classes[57]
	tpl.maxLoad = 3 * r.Output.Count
	g.classes[57] = tpl
	g.recipes = map[int32]craftRecipe{r.ID: r}
	g.scrolls = map[int32]int32{r.Scroll: r.ID}
	g.defs[r.Output.ID] = itemDef{handler: "SoulShots", grade: grade, shotSkill: 2150 + r.ID - 20, shotLevel: 1, stackable: true, weight: 3}
	add := func(id, n, slot int32, d itemDef) {
		g.defs[id] = d
		s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: id, ObjectID: id, Quantity: n, EquippedSlot: slot}, d})
	}
	s.bags[1] = nil
	add(7001, 1, 7, itemDef{slot: 7, ss: 2, grade: grade, weaponType: "BLUNT"})
	add(r.Scroll, 1, -1, itemDef{handler: "Recipes", weight: 30, stackable: true})
	add(1785, r.Materials[0].Count, -1, itemDef{stackable: true, weight: 10})
	add(r.Materials[1].ID, 1, -1, itemDef{stackable: true})
	return s, r
}

func TestQASmithShotOrder(t *testing.T) {
	for _, grade := range []string{"D", "C"} {
		t.Run(grade, func(t *testing.T) {
			s, r := qaSmithShot(t, grade)
			if got, v := s.smithOrder(); got.ID != r.ID || v != s.findItem(r.Scroll) || len(got.Materials) != 2 {
				t.Fatal("registration order", got, v)
			}
			if s.count(r.Scroll) != 1 || s.mp != r.Cost.MP {
				t.Fatal("planning spent resources")
			}
			s.botBook = []int32{r.ID}
			s.bags[1] = append(s.bag()[:1], s.bag()[2:]...)
			if got, v := s.smithOrder(); got.ID != r.ID || v != nil {
				t.Fatal("known recipe", got, v)
			}
		})
	}
}

func TestQASmithShotLimits(t *testing.T) {
	for name, change := range map[string]func(*play){
		"low level": func(s *play) { s.selected.Xp = 3900 },
		"finished":  func(s *play) { s.selected.Xp = 5000 },
		"artisan":   func(s *play) { s.selected.ClassID = 56 },
		"ordinary":  func(s *play) { s.qaPilot = false },
		"trial":     func(s *play) { s.journal[216] = 6 },
		"rank":      func(s *play) { s.learned[0].DisplayLevel-- },
		"mana":      func(s *play) { s.mp-- },
		"ore":       func(s *play) { s.findItem(1785).Quantity-- },
		"crystal":   func(s *play) { s.bags[1] = s.bag()[:3] },
		"scroll":    func(s *play) { s.bags[1] = append(s.bag()[:1], s.bag()[2:]...) },
		"book":      func(s *play) { s.botBook = make([]int32, 50) },
		"weight":    func(s *play) { tpl := s.game.classes[57]; tpl.maxLoad--; s.game.classes[57] = tpl },
		"loaded":    func(s *play) { s.shots.loaded[1] = 1463 },
		"combat":    func(s *play) { s.auto = &npc{} },
		"grade":     func(s *play) { s.bag()[0].def.grade = "C" },
		"no charge": func(s *play) { s.bag()[0].def.ss = 0 },
		"unusable":  func(s *play) { d := s.game.defs[1463]; d.shotSkill = 0; s.game.defs[1463] = d },
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := qaSmithShot(t, "D")
			change(s)
			if r, v := s.smithOrder(); r.ID != 0 || v != nil {
				t.Fatal("unexpected order", r, v)
			}
		})
	}
	s, r := qaSmithShot(t, "D")
	tpl := s.game.classes[57]
	tpl.maxLoad += 6
	s.game.classes[57] = tpl
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 1463, ObjectID: 1463, Quantity: 1, EquippedSlot: -1}, s.game.defs[1463]})
	if got, _ := s.smithOrder(); got.ID != r.ID {
		t.Fatal("one unit cannot charge this weapon")
	}
	s.findItem(1463).Quantity++
	if got, _ := s.smithOrder(); got.ID != 0 {
		t.Fatal("enough for one attack")
	}
}

// Merchant 30081 advertises list 3008100. Keep the existing potion
// cooldown active so the order exercises only the Soul Ore deficit.
func qaOreStore(s *play) (*courseMap, *npc) {
	g := s.game
	d := g.defs[1785]
	d.price = 250
	g.defs[1785] = d
	n := &npc{id: 74, point: position(s.selected), data: &npcData{Type: "Merchant", ID: 30081, pages: map[int]string{0: `<a action="bypass -h npc_%objectId%_Buy 3008100">`}}}
	g.shops = map[int32]storeList{3008100: {NPCs: []int32{30081}, Items: []product{{ID: 1060}, {ID: 1785}}}}
	g.tax = map[int32]int32{n.id: 10}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.merchant, s.shop = n.id, n.id, 3008100
	s.potion.next = time.Now().Add(time.Minute)
	m := &courseMap{qaEquipment: true}
	m.indexVendor(g, n)
	return m, n
}

func TestQASmithShotOre(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	s, _ := qaSmithShot(t, "D")
	m, n := qaOreStore(s)
	s.findItem(1785).Quantity = 1
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 57, ObjectID: 57, Quantity: 12549, EquippedSlot: -1}, s.game.defs[57]})
	quote := func() courseStep { return s.qaSupplies(m, time.Now()) }
	if quote().restock != nil {
		t.Fatal("spent reserve")
	}
	s.findItem(57).Quantity++
	step := quote()
	if step.buy != (offer{id: 1785, count: 2, price: 275}) || !s.qaOreOrder(n, step) {
		t.Fatal("exact deficit", step.buy)
	}
	s.botBook = nil
	if s.qaOreOrder(n, step) || quote().restock != nil {
		t.Fatal("unread recipe book")
	}
	s.botBook = []int32{}
	s.findItem(1785).Quantity++
	if s.qaOreOrder(n, step) {
		t.Fatal("obsolete amount")
	}
	s.findItem(1785).Quantity--
	delete(s.visible, n.id)
	if s.qaOreOrder(n, step) {
		t.Fatal("invisible merchant")
	}
	s.visible[n.id] = n
	delete(n.data.pages, 0)
	if s.qaOreOrder(n, step) || quote().restock != nil {
		t.Fatal("missing Buy link")
	}
}
func TestQASmithShotPile(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	for _, grade := range []string{"D", "C"} {
		s, r := qaSmithShot(t, grade)
		s.game.autoLoot, s.game.geo = true, geo
		if grade == "D" {
			s.selected.ClassID, s.selected.Xp = 56, 2100
		}
		d := &pile{item: r.Scroll, count: 1, owner: s.actor.id, point: position(s.selected), at: now.Add(-time.Second), duration: time.Minute}
		d.x += 80
		s.seen = map[int32]*pile{71: d}
		check := func(want int32) {
			t.Helper()
			if got := s.qaOwnedPile(now, s.qaShotScroll()); got != want {
				t.Fatal("scroll", grade, got, want)
			}
		}
		check(0)
		s.bags[1] = append(s.bag()[:1], s.bag()[2:]...)
		check(71)
		d.owner++
		check(0)
		d.owner--
		d.raidDrop = true
		check(0)
		d.raidDrop = false
		d.at = now.Add(-d.duration)
		check(0)
		d.at = now.Add(-time.Second)
		d.x += 801
		check(0)
		d.x -= 801
		s.journal[216] = 6
		check(0)
		s.journal[216] = 0
		check(71)
		s.botBook = []int32{r.ID}
		check(0)
		s.botBook = nil
		check(0)
	}
}
