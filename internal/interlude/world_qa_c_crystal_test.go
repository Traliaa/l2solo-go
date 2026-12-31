package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Exact ring template and ordinary jewelry group from CT0 20604.
// Existing equipment and a third old, unequipped ring belong to the fixture.
func qaRingHunt(t *testing.T) (*play, *courseMap, *npc) {
	t.Helper()
	s, _ := qaSmithShot(t, "C")
	s.selected.Name, s.selected.Xp = qaPaths[4].name, 4400
	s.learned = append(s.learned, skillDefinition{ID: 248, Mode: "P", DisplayLevel: 2})
	g := s.game
	tpl := g.classes[57]
	tpl.maxLoad = 5000
	g.classes[57] = tpl
	g.defs[883] = itemDef{category: 2, mask: 48, slot: 4, grade: "C", crystalBase: 41, price: 103000, weight: 150, stats: map[string]int32{"mDef": 26}}
	g.defs[1459] = itemDef{stackable: true, price: 3000, grade: "C"}
	// Only the weapon, no scroll, ore, crystals or soulshots.
	s.bags[1] = s.bag()[:1]
	for i, slot := range []int32{4, 5, -1} {
		s.bags[1] = append(s.bag(), held{storage.InterludeItem{CharacterID: 1, ItemID: 883, ObjectID: int32(2 + i), Quantity: 1, EquippedSlot: slot}, g.defs[883]})
	}
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	g.geo = geo
	n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 44, ID: 20604, Groups: []dropGroup{{.0359, []dropEntry{{852, 1, 1, 30.6407}, {883, 1, 1, 46.2396}, {915, 1, 1, 23.1198}}}}}, point: position(s.selected), hp: 100, maxHP: 100}
	n.data.Reward.XP = 1
	n.x += 120
	m := &courseMap{drops: map[int32][]int32{883: {20604}}, ingredients: map[int32]bool{}}
	s.visible = map[int32]*npc{n.id: n}
	return s, m, n
}

func TestQACGradeReceipt(t *testing.T) {
	s, m, n := qaRingHunt(t)
	now := time.Now()
	p := &huntingParty{members: []*play{s}, campus: m}
	if p.qaSmithMaterial() != 1805 {
		t.Fatal("need the recipe first")
	}
	s.botBook = []int32{21}
	if p.qaSmithMaterial() != 883 {
		t.Fatal("no ring source")
	}
	m.ingredients[883] = true
	s.qaStartRing(m, n, now)
	if s.qaCrystal.source != 0 {
		t.Fatal("ingredient conflict")
	}
	delete(m.ingredients, 883)
	s.qaStartRing(m, n, now)
	if s.qaCrystal.source != n.id {
		t.Fatal("unarmed")
	}
	valid := pile{item: 883, count: 1, source: n.id, owner: s.actor.id, saved: true, token: "fixture", at: now.Add(-time.Second), duration: time.Minute, point: n.location()}
	for _, change := range []func(*pile){
		func(d *pile) { d.source++ }, func(d *pile) { d.owner++ }, func(d *pile) { d.raidDrop = true }, func(d *pile) { d.token = "" }, func(d *pile) { d.saved = false }, func(d *pile) { d.count++ }, func(d *pile) { d.item = 852 },
	} {
		d := valid
		change(&d)
		s.qaStartRing(m, n, now)
		s.qaMarkDrop([]*pile{&d})
		if s.qaCrystal.drop != nil {
			t.Fatal("accepted invalid drop", d.item)
		}
	}
	s.qaStartRing(m, n, now)
	s.qaMarkDrop([]*pile{&valid})
	other := valid
	s.seen = map[int32]*pile{70: &other, 71: &valid}
	if s.qaOwnedPile(now, 883) != 71 {
		t.Fatal("picked a different ring")
	}
	row := storage.InterludeItem{ObjectID: 10, CharacterID: 1, ItemID: 883, Quantity: 1, EquippedSlot: -1}
	s.qaReceiveDrop(&other, row)
	if s.qaCrystal.receipt.ObjectID != 0 {
		t.Fatal("different token")
	}
	s.qaReceiveDrop(&valid, row)
	s.bags[1] = append(s.bag(), held{row, s.game.defs[883]})
	h := &s.bag()[4]
	if !s.qaSpareCrystal(h) || s.qaSpareCrystal(&s.bag()[3]) {
		t.Fatal("receipt mismatch")
	}
	s.bag()[2].EquippedSlot = -1
	if s.qaSpareCrystal(h) {
		t.Fatal("missing second ring")
	}
	s.bag()[2].EquippedSlot = 5
	s.bag()[2].def.temporary = true
	if s.qaSpareCrystal(h) {
		t.Fatal("temporary replacement")
	}
	s.bag()[2].def.temporary = false
	s.learned[1].DisplayLevel = 1
	if s.qaSpareCrystal(h) {
		t.Fatal("insufficient crystallize")
	}
	s.learned[1].DisplayLevel = 2
	s.qaCrystal = qaCrystalRun{}
	if s.qaSpareCrystal(h) {
		t.Fatal("receipt survived session reset")
	}
}
