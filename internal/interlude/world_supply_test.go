package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"testing"
)

func TestBotSpecializations(t *testing.T) {
	g := &Game{}
	g.classes = roster{}
	m := courseMap{extended: true}
	for parent, paths := range map[int32][]int32{4: {5, 6}, 11: {12, 13, 14}, 15: {16, 17}, 19: {20, 21}, 22: {23, 24}, 32: {33, 34}, 35: {36, 37}, 45: {46}, 56: {57}} {
		for _, id := range paths {
			g.classes[id] = template{class: id}
			if secondParent(id) != parent || starterFor(id) != starterFor(parent) {
				t.Fatal(parent, id)
			}
		}
		s := play{game: g, selected: &storage.InterludeCharacter{ClassID: parent}}
		seen := map[int32]bool{}
		for slot := 4; slot <= 78; slot++ {
			zone := 1 + (slot-4)%5
			if slot > 18 {
				zone = (slot - 19) % 6
			}
			if []int32{0, 10, 18, 31, 44, 53}[zone] != starterFor(parent) {
				continue
			}
			s.user = fmt.Sprintf("w1_starter_%d", slot)
			if s.alternate(starterFor(parent)) != (parent == 15 || parent == 22 || parent == 35) {
				continue
			}
			if s.specialization(&courseMap{}, parent) != paths[0] {
				t.Fatal("legacy view", parent)
			}
			seen[s.specialization(&m, parent)] = true
		}
		for _, id := range paths {
			if !seen[id] {
				t.Fatal("unreachable", parent, id)
			}
		}
	}
	s := play{game: g, user: "w1_starter_4", selected: &storage.InterludeCharacter{ClassID: 11}, bags: map[int32]bag{}}
	s.journal[230] = 1
	if s.specialization(&m, 11) != 14 {
		t.Fatal("accepted trial")
	}
	s.journal[230] = 0
	s.bags[0] = bag{{InterludeItem: storage.InterludeItem{ItemID: 3307, EquippedSlot: -1, Quantity: 1}}}
	if s.specialization(&m, 11) != 13 {
		t.Fatal("existing mark")
	}
}
