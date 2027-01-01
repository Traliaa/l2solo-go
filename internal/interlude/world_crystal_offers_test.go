package interlude

import (
	"os"
	"path/filepath"
	"testing"
)

// Policy only. No XP, SP, learned ranks or inventory are seeded here.
func TestOrdinaryCrystalOffersCT0(t *testing.T) {
	root := os.Getenv("QA_CONTROL_DATA")
	if root == "" {
		t.Skip("requires archived CT0 class trees")
	}
	var offers []skillLearn
	for _, tree := range []string{"1stClass/Artisan", "2ndClass/Warsmith"} {
		var doc struct {
			Skills []skillLearn `xml:"skillTree>skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/players/skillTrees", tree+".xml"), &doc); err != nil {
			t.Fatal(err)
		}
		for _, v := range doc.Skills {
			if v.ID == 248 && v.Level <= 3 {
				offers = append(offers, v)
			}
		}
	}
	if len(offers) != 3 {
		t.Fatal("missing Crystallize ranks")
	}
	for _, class := range []int32{53, 54, 55, 56, 57} {
		s := &play{game: &Game{}, user: "w1_starter_8", inside: true, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		s.game.server.ID = 1
		s.game.classes = roster{class: {class: class, race: 4, hp: 100}}
		s.selected = &character{ClassID: class, OwnerName: s.user, ObjectID: 8}
		s.enter()
		s.game.teachers = map[int32][]int32{30527: {56, 57}}
		for _, v := range offers {
			want := class == 56 && v.Level == 1 || class == 57 && v.Level <= 2
			if !v.NPC || v.Auto || len(v.Books) != 0 || s.ordinaryCrystalLesson(v) != want {
				t.Fatal(class, v.Level, v.Cost)
			}
			if s.nextLesson().ID != 0 || s.qaCrystalNeed() != 0 {
				t.Fatal("unearned lesson or crystal request")
			}
			v.Cost++
			if s.ordinaryCrystalLesson(v) {
				t.Fatal("different price", class, v.Level)
			}
		}
		s.activeSlot = 1
		if s.ordinaryCrystalLesson(offers[0]) {
			t.Fatal("subclass")
		}
		s.activeSlot = 0
		s.actor.owner = "another"
		if s.ordinaryCrystalLesson(offers[0]) {
			t.Fatal("different owner")
		}
		s.leave()
	}
}
