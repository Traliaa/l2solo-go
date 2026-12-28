package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Isolate 4071 from every other passive, including the race trait.
func checkResistedStrike(t *testing.T, defence float32, weapon itemDef, attack float64, want int32) {
	t.Helper()
	now := time.Unix(100, 0)
	n := &npc{id: 2, point: point{x: 16}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11, bowDefence: defence}}
	n.data.Stats.Defence.Physical = 76
	s := &play{game: &Game{reference: now}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}}
	equipTestWeapon(s, weapon)
	draws := []int32{0, 999, 0, 10}
	roll := func(bound int32) int32 {
		if len(draws) == 0 || draws[0] >= bound {
			t.Fatal("unexpected roll")
		}
		v := draws[0]
		draws = draws[1:]
		return v
	}
	if err := s.strike(now, n, template{attack: attack, pSpeed: 500, crit: 10, spread: 5}, roll); err != nil {
		t.Fatal(err)
	}
	if len(draws) != 0 || len(s.pending) != 1 || s.pending[0].damage != want {
		t.Fatalf("bow=%t defence=%v got %+v want %d", weapon.bow, defence, s.pending, want)
	}
}

func TestBowResist(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "stats", "skills")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "04000-04099.xml")
	const fixture = `<list><skill id="4071" levels="5"><operateType>P</operateType><targetType>SELF</targetType><table name="#traits">10 20 30 40 50</table><effects><effect name="DefenceTrait"><BOW>#traits</BOW></effect></effects></skill></list>`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var table bowResistanceTable
	d := &npcData{Type: "Monster", SkillList: []npcSkillRef{{4444, "2"}}}
	if err := table.apply(dir, d); err != nil || d.bowDefence != 0 {
		t.Fatal("other skill", err)
	}
	checkResistedStrike(t, d.bowDefence, itemDef{bow: true}, 37.9, 37)
	d.SkillList = []npcSkillRef{{4071, "3"}}
	if err := table.apply(dir, d); err == nil {
		t.Fatal("missing table")
	}
	for _, bad := range []string{"<list/>", strings.Replace(fixture, ">P<", ">A2<", 1), strings.Replace(fixture, "30", "NaN", 1), strings.Replace(fixture, "40 50", "40", 1)} {
		write(bad)
		if err := table.apply(dir, d); err == nil || table[0] != 0 {
			t.Fatal("accepted invalid table")
		}
	}
	write(fixture)
	for _, refs := range [][]npcSkillRef{{{4071, "0"}}, {{4071, "6"}}, {{4071, "3"}, {4071, "5"}}} {
		d.SkillList = refs
		if err := table.apply(dir, d); err == nil {
			t.Fatal("accepted rank", refs)
		}
	}
	for _, tc := range []struct {
		rank string
		want int32
	}{{"3", 26}, {"5", 18}} {
		d.SkillList = []npcSkillRef{{4071, tc.rank}}
		for range 2 {
			if err := table.apply(dir, d); err != nil {
				t.Fatal(err)
			}
		}
		checkResistedStrike(t, d.bowDefence, itemDef{bow: true}, 37.9, tc.want)
		checkResistedStrike(t, d.bowDefence, itemDef{weaponType: "SWORD", mask: 128}, 37.9, 37)
		checkResistedStrike(t, d.bowDefence, itemDef{bow: true}, 0.5, 1)
	}
}

func packBowDefence(t *testing.T, root string, id int32) float32 {
	t.Helper()
	dir := filepath.Join(root, "data")
	lo := id / 100 * 100
	rows, err := readXMLNPCBatch(filepath.Join(dir, "stats", "npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
	if err != nil {
		t.Fatal(err)
	}
	var table bowResistanceTable
	for _, d := range rows {
		if d.ID == id {
			if err := table.apply(dir, d); err != nil {
				t.Fatal(err)
			}
			return d.bowDefence
		}
	}
	t.Fatalf("missing monster %d", id)
	return 0
}

func TestBowResistPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	var pack gamePack
	bow, err := pack.readItem(root, 14)
	if err != nil || !bow.bow {
		t.Fatal("Bow", err)
	}
	sword, err := pack.readItem(root, 1)
	if err != nil || sword.weaponType != "SWORD" || sword.bow {
		t.Fatal("Short Sword", err)
	}
	for _, tc := range []struct {
		id   int32
		def  float32
		want int32
	}{{20003, 0, 37}, {21018, 1.3, 26}, {20015, 1.5, 18}} {
		def := packBowDefence(t, root, tc.id)
		if def != tc.def {
			t.Fatalf("monster %d defence %v", tc.id, def)
		}
		checkResistedStrike(t, def, bow, 37.9, tc.want)
		checkResistedStrike(t, def, sword, 37.9, 37)
	}
}
