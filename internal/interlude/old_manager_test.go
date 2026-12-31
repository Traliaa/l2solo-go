package interlude

import "testing"

func TestManagerAccess(t *testing.T) {
	for _, v := range []struct {
		level int32
		done  bool
		want  int32
	}{{48, true, 0}, {49, false, 0}, {49, true, 1}} {
		x := dwarfStep{q: 114, n: managerYumi, level: v.level, pavelDone: v.done, action: "32041-02.htm"}
		x.resolve()
		if x.stage != v.want {
			t.Fatal(x)
		}
	}
	if managerCondition(9304) != -2 || managerCondition(310) != -2 || managerCondition(210) != 10 {
		t.Fatal("invalid manager save accepted")
	}
}

func TestManagerPaths(t *testing.T) {
	for _, choice := range []int32{1, 2, 3} {
		stock := map[int32]int32{57: 2999}
		stage := int32(1)
		// Recreate every transaction from persisted stage and inventory only.
		step := func(n int32, action string, want int32) dwarfStep {
			t.Helper()
			x := dwarfStep{q: 114, n: n, stage: stage, action: action, items: stock, delta: map[int32]int32{}}
			x.resolve()
			if x.stage <= 0 {
				x.cleanup()
			}
			if got := dwarfCond(114, x.stage); got != want {
				t.Fatalf("choice=%d saved=%d action=%s got=%d want=%d", choice, stage, action, got, want)
			}
			stage = x.stage
			for id, d := range x.delta {
				stock[id] += d
				if stock[id] < 0 {
					t.Fatal(id, stock)
				}
			}
			return x
		}
		step(managerYumi, "32041-06.htm", 1)
		step(managerYumi, "32041-07.htm", 2)
		step(managerWendy, "32047-02.htm", 2)
		step(managerWendy, "32047-05.htm", 2)
		step(managerWendy, "32047-03.htm", 2)
		if step(managerWendy, "talk", 2).page != "32047-04.htm" {
			t.Fatal("lost Wendy flags")
		}
		step(managerWendy, wolfFile(managerWendy, 4+choice), 2+choice)
		step(managerYumi, "32041-11.htm", 2+choice)
		step(managerYumi, "32041-18.htm", 2+choice)
		step(managerYumi, "32041-20.htm", 6)
		switch choice {
		case 1:
			step(managerWendy, "32047-30.htm", 6)
			step(managerWendy, "32047-33.htm", 6)
			step(managerWendy, "32047-34.htm", 9)
		case 2:
			step(managerWendy, "32047-13a.htm", 10)
			if step(managerWendy, "32047-15a.htm", 10).spawn != managerGolem {
				t.Fatal("no guardian")
			}
			step(managerBox, "kill", 10)
			step(managerGolem, "kill", 11)
			step(managerGolem, "kill", 11)
			step(managerWendy, "32047-17a.htm", 12)
		case 3:
			step(managerWendy, "32047-15.htm", 6)
			step(managerWendy, "32047-20.htm", 6)
			step(managerWendy, "32047-23.htm", 13)
			step(managerBox, "32050-02.htm", 13)
			step(managerBox, "32050-04.htm", 14)
			step(managerBox, "32050-04.htm", 14)
			step(managerWendy, "32047-25.htm", 15)
			step(managerWendy, "talk", 16)
			if stock[8287] != 0 {
				t.Fatal(stock)
			}
		}
		step(managerYumi, "32041-25.htm", 17)
		step(managerStone, "talk", 18)
		step(managerStone, "32046-02.htm", 19)
		step(managerYumi, "32041-28.htm", 19)
		if stock[8090] != 0 || stock[8091] != 0 {
			t.Fatal(stock)
		}
		if choice == 1 {
			step(managerYumi, "32041-36.htm", 20)
			if step(managerWendy, "32047-38.htm", 20).page != "32047-39.htm" || stock[57] != 2999 {
				t.Fatal(stock)
			}
			stock[57]++
			step(managerWendy, "32047-38.htm", 26)
			step(managerWendy, "32047-38.htm", 26)
			if stock[57] != 0 {
				t.Fatal(stock)
			}
		} else {
			step(managerYumi, "32041-36.htm", 19)
			step(managerYumi, "32041-32.htm", 21)
			step(managerNewyear, "31961-02.htm", 22)
			if stock[57] != 2999 || stock[8288] != 0 {
				t.Fatal(stock)
			}
		}
		if stock[8289] != 1 {
			t.Fatal(stock)
		}
		step(managerYumi, "talk", 27)
		step(managerStone, "32046-06.htm", -1)
		if stock[8289] != 0 {
			t.Fatal(stock)
		}
	}
}

func TestManagerGuardianOwnership(t *testing.T) {
	a, b := peerPair(t)
	d := &npcData{ID: managerGolem, Type: "Monster"}
	d.Stats.HP.Value = 100
	a.game.dwarves = &dwarfPack{summons: map[int32]*npcData{managerGolem: d}}
	call := dwarfStep{spawn: managerGolem}
	a.managerGuardian(&call)
	a.managerGuardian(&call)
	if call.page != "32047-19a.htm" || len(a.game.spirits.live) != 1 {
		t.Fatal("duplicate guardian")
	}
	b.managerGuardian(&dwarfStep{spawn: managerGolem})
	if len(a.game.spirits.live) != 2 {
		t.Fatal("second owner blocked")
	}
	a.managerGuardian(&dwarfStep{action: "abort"})
	if len(a.game.spirits.live) != 1 {
		t.Fatal("wrong guardian count")
	}
	for n := range a.game.spirits.live {
		if n.dwarfOwner != b.actor.id || n.hate[b.actor] != 999 {
			t.Fatal("wrong guardian owner")
		}
	}
	b.managerGuardian(&dwarfStep{action: "abort"})
}

func TestManagerAbort(t *testing.T) {
	x := dwarfStep{q: 114, stage: 121, action: "abort", items: map[int32]int32{57: 3000, 8288: 1, 8086: 1}, delta: map[int32]int32{}}
	x.resolve()
	x.cleanup()
	if x.stage != 0 || x.count(57) != 3000 || x.count(8288) != 0 || x.count(8086) != 1 {
		t.Fatal(x)
	}
}
