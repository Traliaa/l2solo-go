package interlude

import (
	"encoding/xml"
	"testing"
)

// CT0 0.1.27 stats/npcs/20500-20599.xml, ordinary independent drop,
// no spoil and no guaranteed quest credit.
func qaGolemData(t *testing.T) *npcData {
	t.Helper()
	var d npcData
	if err := xml.Unmarshal([]byte(`<npc id="20565" type="Monster" level="42">
 <dropLists><drop><group chance="100"><item id="3053" min="1" max="1" chance="2.2134"/></group></drop></dropLists></npc>`), &d); err != nil {
		t.Fatal(err)
	}
	d.Reward.XP = 1
	return &d
}

func TestQAHolyDrop(t *testing.T) {
	d := qaGolemData(t)
	for _, tc := range []struct {
		level           int32
		gap, roll, rate float64
		want            bool
	}{
		{40, .99999, .0221339, 1, true},
		{42, 0, .0221341, 1, false},
		{47, .99999, .0221339, 1, true},
		{48, .81999, .0221339, 1, true},
		{48, .82001, 0, 1, false},
		{49, .64001, 0, 1, false},
		{50, .46001, 0, 1, false},
		{42, 0, .0442679, 2, true},
		{42, 0, .0442681, 2, false},
	} {
		draws := []float64{tc.gap, tc.roll}
		got := d.rollRated(tc.level, func() float64 { v := draws[0]; draws = draws[1:]; return v }, tc.rate)
		if (len(got) > 0) != tc.want || tc.want && (len(got) != 1 || got[0].ID != 3053 || got[0].Min != 1 || got[0].Max != 1) {
			t.Fatalf("%+v => %v", tc, got)
		}
	}
}
