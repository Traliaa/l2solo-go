package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/gamedata"
)

// Level 11, P.Atk 1, frontal impact and minimum P.Def 1 give 76 before spread.
func TestMonsterCounterSpread(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, mods: mods}
	n := &npc{id: 2, point: point{regionX + 8, regionY + 8, 0}, data: &npcData{Type: "Monster", Level: 11}}
	a := &n.data.Stats.Attack
	a.Power, a.Speed, a.Spread = 1, 300, 50
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
	defer s.leave()
	s.selected.Heading = 0x8000
	for _, tc := range []struct {
		name  string
		armed bool
		draws []int32
		want  int32
	}{
		{"weapon", true, []int32{0, 999}, 76},
		{"minimum", false, []int32{0, 999, 0, 0}, 64},
		{"maximum", false, []int32{0, 999, 16, 16}, 88},
		{"independent", false, []int32{0, 999, 0, 16}, 75},
		{"miss", false, []int32{999}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n.data.armed = tc.armed
			i := 0
			msg, _ := s.counterWithRoll(n, time.Unix(100, 0), func(bound int32) int32 {
				want := int32(1000)
				if i >= 2 {
					want = 17
				}
				if i >= len(tc.draws) || bound != want {
					t.Fatalf("draw %d bound %d want %d", i, bound, want)
				}
				i++
				return tc.draws[i-1]
			})
			if i != len(tc.draws) || len(msg) < 14 || n.amount != tc.want || int32(le.Uint32(msg[9:])) != tc.want {
				t.Fatalf("draws %d damage %d want %d packet %x", i, n.amount, tc.want, msg)
			}
		})
	}
}

func TestMonsterWeaponType(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data", "stats", "items")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "00000-00099.xml")
	if err := os.WriteFile(file, []byte(`<list><item id="1" type="Weapon"/><item id="2" type="Armor"/></list>`), 0600); err != nil {
		t.Fatal(err)
	}
	p := gamePack{}
	for id, want := range map[int32]bool{-1: false, 0: false, 1: true, 2: false, 3: false} {
		if got, err := p.monsterArmed(root, id); err != nil || got != want {
			t.Fatalf("id %d armed %t err %v", id, got, err)
		}
	}
	if err := os.WriteFile(file, []byte("<list>"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.monsterArmed(root, 1); err == nil {
		t.Fatal("corrupt item batch accepted")
	}
}

func TestMonsterSpreadPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p := gamePack{}
	if os.Getenv("CT0_ITEMS_JSON") != "" {
		var err error
		p.catalog, err = gamedata.Optional("")
		if err != nil || p.catalog == nil {
			t.Fatal("item catalog", err)
		}
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data", "stats", "npcs", "20000-20099.xml"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int32]bool{20001: false, 20003: true}
	for _, n := range rows {
		armed, ok := want[n.ID]
		if !ok {
			continue
		}
		got, err := p.monsterArmed(root, n.Equipment.RightHand)
		if err != nil || got != armed {
			t.Fatalf("NPC %d right hand %d armed %t err %v", n.ID, n.Equipment.RightHand, got, err)
		}
		delete(want, n.ID)
	}
	if len(want) != 0 {
		t.Fatal("missing monsters", want)
	}
}
