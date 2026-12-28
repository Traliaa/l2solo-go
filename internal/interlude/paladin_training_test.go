package interlude

import (
	"os"
	"slices"
	"testing"
)

// Auron teaches both classes. Being near a valid trainer with sufficient
// XP and SP must never substitute for the character's own skill tree.
func TestAegisStanceStarterRefusal(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []int32{4, 5} {
		if _, ok := starter(class); ok {
			t.Fatalf("class %d open at character creation", class)
		}
	}
	var teacher *npc
	for _, group := range p.npcs {
		for _, n := range group {
			if n.data.ID == 30010 {
				teacher = n
				break
			}
		}
	}
	if teacher == nil || !slices.Contains(p.teachers[30010], int32(5)) || !slices.Contains(p.teachers[30010], int32(0)) {
		t.Fatal("missing common trainer")
	}
	s := testFighter(p, 0, teacher)
	defer s.leave()
	s.selected.Xp = p.experience.ToLevel[46]
	s.selected.Sp = 55000
	s.target = teacher.id
	if s.base().level != 46 || s.serviceNPC() != teacher {
		t.Fatal("invalid training conditions")
	}
	if err = s.trainingMenu(teacher); err != nil {
		t.Fatal(err)
	}
	if s.trainer != teacher.id {
		t.Fatal("training menu unavailable")
	}
	peerPackets(t, s, 0x8a)
	for _, v := range s.available() {
		if v.ID == 318 {
			t.Fatal("Aegis Stance offered to Human Fighter")
		}
	}
	for _, rank := range []int32{1, 2} {
		for _, op := range []byte{0x6b, 0x6c} {
			if err = s.learn(packet{op}.ints(318, rank, 0)); err != nil {
				t.Fatal(err)
			}
			peerPackets(t, s, 37)
		}
	}
	if s.selected.Sp != 55000 || len(s.learned) != 0 {
		t.Fatal("unexpected charge or skill")
	}
}
