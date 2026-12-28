package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Hold all combat inputs except the bow trait and equipped weapon fixed.
func checkResistedStrike(t *testing.T, defence bowResistance, weapon itemDef, attack float64, want int32) {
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
	d := &npcData{Type: "Monster", SkillList: []npcSkillRef{{4410, "2"}}}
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
		if err := table.apply(dir, d); err == nil || len(table) != 0 {
			t.Fatal("accepted invalid table")
		}
	}
	write(fixture)
	for _, refs := range [][]npcSkillRef{{{4071, "0"}}, {{4071, "6"}}, {{4416, "25"}}, {{4276, "-1"}}, {{4444, "invalid"}}} {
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

func packBowDefence(t *testing.T, root string, id int32) bowResistance {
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
		def  float64
		want int32
	}{
		{18345, 1, 37}, // no bow traits
		{20003, 1.0099999904632568, 37},
		{20021, 1.0084999799728394, 37},
		{21018, 1.312999963760376, 25},
		{20015, 1.5149999856948853, 18},
		{21012, 0.8988999724388123, 41},
		{25430, 1.7170000076293945, 10},
		{22196, 1.0099999904632568, 37}, // repeated 4416
	} {
		def := packBowDefence(t, root, tc.id)
		if float64(def) != tc.def-1 {
			t.Fatalf("monster %d defence %v want %v", tc.id, float64(def)+1, tc.def)
		}
		checkResistedStrike(t, def, bow, 37.9, tc.want)
		checkResistedStrike(t, def, sword, 37.9, 37)
	}
}

func TestBowTraitDefinitions(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "stats", "skills")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	skill := func(id int, rows int, key, values string) string {
		return fmt.Sprintf(`<skill id="%d" levels="%d"><operateType>P</operateType><targetType>SELF</targetType><table name="#%s">%s</table><effects><effect name="DefenceTrait"><BOW>#%s</BOW></effect></effects></skill>`, id, rows, key, values, key)
	}
	write := func(name, skills string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte("<list>"+skills+"</list>"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("04200-04299.xml", skill(4276, 5, "traits", "-25 -50 -60 -70 -100"))
	write("04400-04499.xml", skill(4416, 24, "pDefBows", "25 "+strings.Repeat("0 ", 23))+skill(4444, 5, "traits", "50 60 70 80 100"))
	var table bowResistanceTable
	d := &npcData{Type: "Monster", SkillList: []npcSkillRef{{4276, "1"}, {4416, "1"}}}
	if err := table.apply(dir, d); err != nil || d.bowDefence.multiplier() != 1.0625 {
		t.Fatal("combined XML traits", err, d.bowDefence)
	}
	d.SkillList = []npcSkillRef{{4416, "1"}, {4444, "1"}}
	if err := table.apply(dir, d); err != nil || d.bowDefence.multiplier() != 0.125 {
		t.Fatal("two definitions in one batch", err, d.bowDefence)
	}
	d.SkillList = []npcSkillRef{{4416, "2"}, {4276, "5"}}
	if err := table.apply(dir, d); err != nil || d.bowDefence.multiplier() != 2 {
		t.Fatal("zero defence", err, d.bowDefence)
	}
}

// Exercise edge cases independently of the private operator pack.
func TestCombinedBowTraits(t *testing.T) {
	table := bowResistanceTable{
		4071: {1.1, 1.2, 1.3, 1.4, 1.5},
		4276: {0.89, 0.75, 0.57, 0.33, 0},
		4416: {1.01, 1.01, 1.01, 1.0085},
		4444: {1.6, 1.7, 1.8, 1.9, 2},
	}
	for _, tc := range []struct {
		name string
		refs []npcSkillRef
		want float64
	}{
		{"neutral", nil, 1},
		{"vulnerable", []npcSkillRef{{4276, "1"}, {4416, "2"}}, 1.1011000275611877},
		{"armored", []npcSkillRef{{4416, "1"}, {4444, "2"}}, 0.28299999237060547},
		{"last rank replaces first", []npcSkillRef{{4416, "1"}, {4416, "4"}}, 0.9915000200271606},
		{"zero defence", []npcSkillRef{{4276, "5"}, {4416, "1"}}, 2},
		{"separate invulnerability counter", []npcSkillRef{{4444, "5"}, {4416, "2"}}, 0.9900000095367432},
		{"lower clamp", []npcSkillRef{{4071, "5"}, {4444, "2"}}, 0.05},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &npcData{Type: "Monster", SkillList: tc.refs}
			for range 2 {
				if err := table.apply("", d); err != nil {
					t.Fatal(err)
				}
				if got := d.bowDefence.multiplier(); got != tc.want {
					t.Fatalf("got %.17g want %.17g", got, tc.want)
				}
			}
		})
	}
	if bowResistance(1).multiplier() != 0 {
		t.Fatal("exact zero must bypass clamp")
	}
}

// Read only skill lists. The legacy NPC stats parser cannot represent
// fractional walk speeds in some unrelated NPC templates.
func TestBowTraitCatalog(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	dir := filepath.Join(root, "data")
	files, err := definitionGlob(filepath.Join(dir, "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var table bowResistanceTable
	var total, weak, strong, normal, duplicate int
	var raids, grand, bossWeak, bossNeutral int
	for _, path := range files {
		var doc struct {
			Rows []struct {
				Type   string        `xml:"type,attr"`
				ID     int32         `xml:"id,attr"`
				Skills []npcSkillRef `xml:"skillList>skill"`
			} `xml:"npc"`
		}
		if err := readDataXML(path, &doc); err != nil {
			t.Fatal(err)
		}
		for _, row := range doc.Rows {
			if row.Type != "Monster" && row.Type != "RaidBoss" && row.Type != "GrandBoss" {
				continue
			}
			d := npcData{Type: row.Type, SkillList: row.Skills}
			if err := table.apply(dir, &d); err != nil {
				t.Fatal(row.ID, err)
			}
			if row.Type != "Monster" {
				if row.Type == "RaidBoss" {
					raids++
				} else {
					grand++
				}
				if d.bowDefence < 0 {
					bossWeak++
				} else if d.bowDefence == 0 {
					bossNeutral++
				}
				continue
			}
			total++
			race := false
			for _, ref := range row.Skills {
				if ref.ID == 4416 {
					if race {
						duplicate++
					}
					race = true
				}
			}
			switch k := d.bowDefence.multiplier(); {
			case k > 1:
				weak++
			case k < 1:
				strong++
			default:
				normal++
			}
		}
	}
	if raids != 211 || grand != 14 || bossWeak != 3 || bossNeutral != 1 {
		t.Fatalf("raid=%d grand=%d weak=%d neutral=%d", raids, grand, bossWeak, bossNeutral)
	}
	if total != 2535 || weak != 104 || strong != 2421 || normal != 10 || duplicate != 30 || len(table) != 6 {
		t.Fatalf("total=%d weak=%d resistant=%d neutral=%d duplicates=%d tables=%d", total, weak, strong, normal, duplicate, len(table))
	}
}
