package interlude

import "testing"

// Recreate each step from the stored stage and inventory, never reuse the
// previous step's transient state. SQL and packet handling are separate.
func villageEvent(t *testing.T, prev dwarfStep, npc int32, action string, draw int) dwarfStep {
	t.Helper()
	x := dwarfStep{
		q: prev.q, stage: prev.stage, class: prev.class, level: prev.level, race: prev.race,
		noviceAwards: prev.noviceAwards, n: npc, action: action,
		items: map[int32]int32{}, delta: map[int32]int32{},
		roll: func(limit int) int {
			if draw < 0 || draw >= limit || limit != map[int32]int{101: 5, 102: 10}[prev.q] {
				t.Fatalf("unexpected roll %d/%d", draw, limit)
			}
			return draw
		},
	}
	for id := range prev.items {
		x.items[id] = prev.count(id)
	}
	for id := range prev.delta {
		x.items[id] = prev.count(id)
	}
	x.resolve()
	if x.stage <= 0 && x.stage != prev.stage {
		x.cleanup()
	}
	for id := range x.delta {
		if x.count(id) < 0 {
			t.Fatal("negative item count", id)
		}
	}
	return x
}

func TestVillageWeaponsStart(t *testing.T) {
	for _, v := range []struct {
		q, npc, race, level int32
		start, wrong, low   string
	}{
		{101, 30008, 0, 9, "30008-03.htm", "30008-01a.htm", "30008-01.htm"},
		{102, 30284, 1, 12, "30284-02.htm", "30284-00.htm", "30284-08.htm"},
	} {
		x := dwarfStep{q: v.q, race: 1 - v.race, level: v.level}
		if y := villageEvent(t, x, v.npc, v.start, -1); y.stage != 0 || y.page != v.wrong || len(y.delta) != 0 {
			t.Fatal(v.q, "race")
		}
		x.race = v.race
		x.level--
		if y := villageEvent(t, x, v.npc, v.start, -1); y.stage != 0 || y.page != v.low || len(y.delta) != 0 {
			t.Fatal(v.q, "level")
		}
	}
}

func TestVillageSword(t *testing.T) {
	x := dwarfStep{q: 101, level: 9}
	x = villageEvent(t, x, 30008, "30008-03.htm", -1)
	if x.stage != 1 || !x.has(796) {
		t.Fatal("letter")
	}
	x = villageEvent(t, x, 30283, "30283-02.htm", -1)
	if x.stage != 2 || x.has(796) || !x.has(937) {
		t.Fatal("directions")
	}
	x = villageEvent(t, x, 20361, "kill", 1)
	x = villageEvent(t, x, 20013, "kill", -1)
	if x.has(741) || x.has(740) {
		t.Fatal("invalid drop")
	}
	x = villageEvent(t, x, 20362, "kill", 0)
	if x.stage != 2 || !x.has(741) || x.has(740) {
		t.Fatal("first piece")
	}
	x = villageEvent(t, x, 20361, "kill", 0)
	if x.stage != 3 || !x.has(740, 741) {
		t.Fatal("second piece")
	}
	x = villageEvent(t, x, 30283, "talk", -1)
	if x.stage != 4 || !x.has(742) || x.count(740)+x.count(741)+x.count(937) != 0 {
		t.Fatal("note")
	}
	x = villageEvent(t, x, 30008, "talk", -1)
	x = villageEvent(t, x, 30283, "30283-06.htm", -1)
	if x.stage != -1 || x.count(738) != 1 || x.has(739) || x.count(5789) != 7000 || x.count(1060) != 100 {
		t.Fatal("reward")
	}
	x = villageEvent(t, x, 30283, "30283-06.htm", -1)
	if len(x.delta) != 0 || x.count(738) != 1 {
		t.Fatal("duplicate")
	}
}

func TestVillageFever(t *testing.T) {
	x := dwarfStep{q: 102, race: 1, level: 12, class: 25}
	x = villageEvent(t, x, 30284, "30284-02.htm", -1)
	x = villageEvent(t, x, 30156, "talk", -1)
	if x.stage != 2 || !x.has(965) || x.has(964) {
		t.Fatal("amulet")
	}
	x = villageEvent(t, x, 20013, "kill", 3)
	for i := range 10 {
		if x.stage != 2 || x.count(966) != int32(i) {
			t.Fatal("tears", i)
		}
		x = villageEvent(t, x, []int32{20013, 20019}[i%2], "kill", 2)
	}
	if x.stage != 3 || x.count(966) != 10 {
		t.Fatal("last tear")
	}
	x = villageEvent(t, x, 30156, "talk", -1)
	if x.stage != 4 || !x.has(1130, 1131, 1132, 1133, 1134) || x.has(965) || x.has(966) {
		t.Fatal("medicine")
	}
	x = villageEvent(t, x, 30284, "talk", -1)
	if x.stage != 5 || !x.has(746) || x.has(1130) {
		t.Fatal("list")
	}
	for _, npc := range []int32{30285, 30217, 30221} {
		x = villageEvent(t, x, npc, "talk", -1)
		if dwarfCond(102, x.stage) != 5 || x.has(medicineFor[npc]) {
			t.Fatal("delivery", npc)
		}
		x = villageEvent(t, x, npc, "talk", -1)
		if len(x.delta) != 0 {
			t.Fatal("double delivery", npc)
		}
	}
	x = villageEvent(t, x, 30284, "talk", -1)
	if x.page != "30284-05.htm" {
		t.Fatal("early reward")
	}
	aborted := villageEvent(t, x, 0, "abort", -1)
	if aborted.stage != 0 || aborted.has(746) || aborted.has(1132) {
		t.Fatal("abort")
	}
	x = villageEvent(t, x, 30219, "talk", -1)
	if x.stage != 6 {
		t.Fatal("last delivery")
	}
	fighter := x
	fighter.class = 18
	fighter.noviceAwards = 2
	fighter = villageEvent(t, fighter, 30284, "talk", -1)
	if fighter.stage != -1 || fighter.count(743) != 1 || fighter.count(1835) != 1000 || fighter.has(5789) || fighter.has(744) {
		t.Fatal("fighter")
	}
	x = villageEvent(t, x, 30284, "talk", -1)
	if x.stage != -1 || x.count(744) != 1 || x.count(2509) != 500 || x.count(5790) != 3000 || x.has(746) || x.has(743) {
		t.Fatal("mage")
	}
	for id := int32(4412); id <= 4416; id++ {
		if x.count(id) != 10 {
			t.Fatal("echo", id)
		}
	}
	x = villageEvent(t, x, 30284, "talk", -1)
	if len(x.delta) != 0 {
		t.Fatal("duplicate")
	}
}

func TestVillageMissingMedicine(t *testing.T) {
	x := dwarfStep{q: 102, stage: 5, items: map[int32]int32{746: 1, 1131: 1, 1133: 1, 1134: 1}}
	for _, npc := range []int32{30217, 30219, 30221, 30285, 30284} {
		x = villageEvent(t, x, npc, "talk", -1)
	}
	if dwarfCond(102, x.stage) != 5 || !x.has(746) {
		t.Fatal("missing dose credited")
	}
}
