package interlude

import (
	"errors"
	"slices"
	"testing"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func TestPhysicalSecondTransfers(t *testing.T) {
	for _, tc := range []struct {
		parent, target, master, action    int
		quests, proofs                    [3]int
		low, lowMissing, success, missing string
	}{
		{4, 5, 30109, 5, [3]int{212, 217, 226}, [3]int{2633, 2734, 2820}, "30109-48.htm", "30109-49.htm", "30109-50.htm", "30109-51.htm"},
		{19, 20, 30109, 20, [3]int{212, 218, 226}, [3]int{2633, 3140, 2820}, "30109-64.htm", "30109-65.htm", "30109-66.htm", "30109-67.htm"},
		{32, 33, 30474, 0, [3]int{212, 219, 229}, [3]int{2633, 3172, 3307}, "30474-27.html", "30474-26.html", "30474-29.html", "30474-28.html"},
		{45, 46, 30513, 46, [3]int{211, 220, 223}, [3]int{2627, 3203, 3276}, "30513-20.htm", "30513-21.htm", "30513-22.htm", "30513-23.htm"},
	} {
		items := map[int]int{}
		for _, id := range tc.proofs {
			items[id] = 1
		}
		route, ok := pr.Promotion(tc.master, tc.parent, tc.action, 40, items)
		if !ok || route.Class != tc.target || route.Quests != tc.quests || route.Proofs() != tc.proofs || route.Response(39, items) != tc.low || route.Response(40, items) != tc.success {
			t.Fatal("wrong transfer", tc.target, route)
		}
		if _, ok := pr.Promotion(tc.master, tc.parent, tc.action, 39, items); ok {
			t.Fatal("early transfer", tc.target)
		}
		for _, id := range tc.proofs {
			delete(items, id)
			if _, ok := pr.Promotion(tc.master, tc.parent, tc.action, 40, items); ok || route.Response(39, items) != tc.lowMissing || route.Response(40, items) != tc.missing {
				t.Fatal("missing proof", tc.target, id)
			}
			items[id] = 1
		}
	}
	w := warsmithPath
	if w.parent != 56 || w.class != 57 || w.level != 40 || w.coupon != 8870 || !slices.Contains(w.masters, 30512) || !slices.Equal(w.proofs, []int32{3119, 3238, 2867}) {
		t.Fatal("Warsmith", w)
	}
}

func TestDarkSecondDialogGuards(t *testing.T) {
	const root = "Script DarkElfChange2"
	g := &Game{}
	g.stories = stories{"noquest": "blocked"}
	g.careers = &careerPack{pages: map[string]map[string]string{"DarkElfChange2": {"30474-01.html": "entry", "30474-26.html": "missing", "30474-27.html": "complete"}}}
	n := &npc{id: 71, data: &npcData{ID: 30474}}
	s := &play{inside: true, user: "fighter", game: g, career: &career{}, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &storage.InterludeCharacter{OwnerName: "fighter", ObjectID: 1, ClassID: 32}}
	s.actor = &participant{id: 1, owner: s.user}
	s.health = 100
	click := func(cmd, want string) {
		t.Helper()
		s.pageSource, s.page = n, `<a action="bypass `+cmd+`"></a>`
		if handled, err := s.careerDialog(cmd); !handled || err != nil || s.page != want {
			t.Fatal(cmd, s.page, err)
		}
	}
	s.activeSlot = 1
	click(root, "blocked")
	click(root+" 0", "blocked")
	s.activeSlot = 0
	click(root, "entry")
	s.bags = map[int32]bag{}
	for _, id := range []int32{2633, 3172, 3307} {
		s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: 1, EquippedSlot: -1}})
	}
	s.bags[1][2].EquippedSlot = 0
	click(root+" 0", "missing")
	s.bags[1][2].EquippedSlot = -1
	click(root+" 0", "complete")
}

func TestSecondTransferRequiresTargetTemplate(t *testing.T) {
	s := &play{game: &Game{}, selected: &storage.InterludeCharacter{ClassID: 56}}
	if err := s.promoteFighter(warsmithPath); !errors.Is(err, errRefused) {
		t.Fatal("missing class template", err)
	}
}
