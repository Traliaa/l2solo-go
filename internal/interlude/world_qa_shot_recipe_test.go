package interlude

import (
	"testing"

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
