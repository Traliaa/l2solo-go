package interlude

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestElementResistanceRanks(t *testing.T) {
	tab := elementalTable{4333: {5, [5]int32{10, 20, 30, 40, 50}}, 4422: {5, [5]int32{10, 20, 30, 40, 50}}}
	d := &npcData{SkillList: []npcSkillRef{{4333, "5"}, {4422, "1"}, {4333, "3"}, {4009, "5"}}}
	for range 2 {
		if err := tab.bind(d); err != nil || d.elementDefence != [6]int32{5: 40} {
			t.Fatal(err, d.elementDefence)
		}
	}
	for _, rank := range []string{"0", "6", "bad"} {
		d.SkillList = []npcSkillRef{{4333, rank}}
		if tab.bind(d) == nil {
			t.Fatal("invalid rank", rank)
		}
	}
}
func TestElementResistanceFormula(t *testing.T) {
	now := time.Unix(1, 0)
	n := &npc{data: &npcData{elementDefence: [6]int32{5: 50}}}
	w := &attackSkill{element: 5, elementPower: 20}
	check := func(at time.Time, want float64) {
		t.Helper()
		if got := n.elementBonus(w, at); math.Abs(got-want) > 1e-10 {
			t.Fatal(got, want)
		}
	}
	check(now, .975-math.Sqrt(13500)*.0001)
	n.setCurse(now, &npcCurse{group: "MULTI_DEBUFF_UNHOLY", life: 30 * time.Second, vortex: &vortexEffect{element: 5, resistance: 30}}, point{}, nil)
	check(now, 1)
	w.element = 1
	check(now, 1.025+math.Sqrt(4000)*.0001)
	w.element = 5
	check(now.Add(30*time.Second), .975-math.Sqrt(13500)*.0001)
	n.data.elementDefence[5] = 500
	check(now, .75)
	n.data.elementDefence[5] = -500
	check(now, 1.25)
}

func elementTemplate(t *testing.T, root string, table elementalTable, id int32) *npcData {
	t.Helper()
	lo := id / 100 * 100
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rows {
		if d.ID == id {
			if err := table.bind(d); err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	t.Fatalf("missing NPC %d", id)
	return nil
}
func TestElementResistancePack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 0.1.27")
	}
	table, err := readElementalTable(root)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int32][6]int32{
		20003: {}, 18212: {5: 50}, 21200: {5: -25}, 22136: {5: 30}, 22122: {4: 30, 5: -25}, 29056: {1: 100}, 21306: {4: 70, 5: -25},
	} {
		d := elementTemplate(t, root, table, id)
		if d.elementDefence != want {
			t.Fatal(id, d.elementDefence, want)
		}
	}
}

// Use the learned Dark Vortex and actual passive lists, holding level,
// M.Def, caster stats and all rolls constant across the three targets.
func checkDarkResistance(t *testing.T, d skillDefinition) {
	t.Helper()
	root := os.Getenv("TEST_CT0_0127")
	table, err := readElementalTable(root)
	if err != nil {
		t.Fatal(err)
	}
	strike := func(id int32) (int32, int32) {
		n := spellFixture(t, d, 1).visible[29]
		n.data.elementDefence = elementTemplate(t, root, table, id).elementDefence
		now := time.Now()
		cast := func() int32 {
			a := spellFixture(t, d, 1)
			a.visible[n.id] = n
			a.hp[n.id] = n.hp
			before := n.damage[a.actor]
			castShield(t, a, now)
			if len(a.pending) != 1 {
				t.Fatal("Dark Vortex not accepted")
			}
			h := a.pending[0]
			a.pending = nil
			zero := func(int) int { return 0 }
			if err := a.elementImpact(h, h.at, zero); err != nil || len(a.pending) != 1 {
				t.Fatal("launch", err)
			}
			hit := a.pending[0]
			a.pending = nil
			if err := a.elementImpact(hit, hit.at, zero); err != nil || len(n.curses) != 1 {
				t.Fatal("impact", err)
			}
			now = hit.at
			// HP alone includes regeneration during the second cast.
			return int32(n.damage[a.actor] - before)
		}
		first := cast()
		return first, cast()
	}
	normal, _ := strike(20003)
	strong, after := strike(18212)
	weak, _ := strike(21200)
	t.Logf("Dark Vortex fixed rolls: neutral=%d resistant=%d resistant after debuff=%d vulnerable=%d", normal, strong, after, weak)
	if strong != 3006 || after != 3120 || normal != 3218 || weak != 3264 {
		t.Fatal("resistance order")
	}
}
