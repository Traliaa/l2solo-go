package interlude

import "testing"

func TestPavelGiantPrerequisite(t *testing.T) {
	x := dwarfStep{q: 121, level: 45, n: managerNewyear, action: "31961-2.htm"}
	x.resolve()
	if x.stage != 0 || x.page != "31961-1a.htm" {
		t.Fatal(x)
	}
	x.level = 46
	x.resolve()
	if x.stage != 1 {
		t.Fatal(x)
	}
	x.n, x.action = managerYumi, "32041-2.htm"
	x.resolve()
	if x.stage != -1 || x.xp != 10000 || x.sp != 0 {
		t.Fatal(x)
	}
	x.xp = 0
	x.resolve()
	if x.xp != 0 {
		t.Fatal("replayed XP")
	}
	for _, v := range []struct {
		level int32
		done  bool
		page  string
		stage int32
	}{
		{48, true, "32046-00.htm", 0}, {49, true, "32046-01.htm", 0}, {50, false, "32046-00.htm", 0}, {50, true, "32046-01.htm", 1},
	} {
		y := dwarfStep{q: 120, level: v.level, pavelDone: v.done, n: managerStone, action: "talk"}
		y.resolve()
		if y.page != v.page {
			t.Fatal(v, y)
		}
		y.action = "32046-06.htm"
		y.resolve()
		if y.stage != v.stage {
			t.Fatal(v, y)
		}
	}
}

func TestPavelResearchResumeAndRepeat(t *testing.T) {
	var saved int32
	bag := map[int32]int32{}
	// Construct a fresh step after each choice using only the persisted stage and bag.
	step := func(n int32, action string, want int32) string {
		t.Helper()
		x := dwarfStep{q: 120, n: n, action: action, stage: saved, level: 50, pavelDone: true, items: bag, delta: map[int32]int32{}}
		x.resolve()
		if saved > 0 && x.stage == 0 {
			x.cleanup()
		}
		if dwarfCond(120, x.stage) != want {
			t.Fatal(action, saved, x.stage, want)
		}
		for id, d := range x.delta {
			bag[id] += d
			if bag[id] < 0 {
				t.Fatal(id, bag)
			}
			if bag[id] == 0 {
				delete(bag, id)
			}
		}
		saved = x.stage
		return x.page
	}
	step(32046, "32046-06.htm", 1)
	step(32046, "32046-08.htm", 2)
	step(32041, "32041-04.htm", 4)
	step(32047, "32047-06.htm", 5)
	step(32046, "32046-12.htm", 6)
	step(32046, "32046-12.htm", 6)
	if bag[8290] != 1 {
		t.Fatal(bag)
	}
	step(32047, "32047-10.htm", 7)
	step(32041, "32041-12.htm", 8)
	step(32047, "32047-15.htm", 9)
	step(32046, "32046-22.htm", 10)
	step(32042, "w1_1", 10)
	step(32042, "w1_1", 10)
	if step(32042, "32042-06.htm", 10) != "32042-03.htm" {
		t.Fatal("password")
	}
	step(32042, "w1_2", 10)
	step(32042, "32042-06.htm", 11)
	step(32042, "32042-11.htm", 11)
	step(32042, "32042-12.htm", 11)
	step(32042, "32042-15.htm", 11)
	step(32042, "32042-13.htm", 11)
	if step(32042, "talk", 11) != "32042-14.htm" {
		t.Fatal(saved)
	}
	step(32042, "32042-15.htm", 12)
	step(32046, "32046-29.htm", 13)
	step(32047, "32047-18.htm", 14)
	step(32045, "32045-02.htm", 15)
	step(32041, "32041-16.htm", 16)
	if step(32041, "talk", 16) != "32041-18.htm" {
		t.Fatal(bag)
	}
	step(32041, "32041-22.htm", 17)
	step(32043, "w2_1", 17)
	step(32043, "w2_2", 17)
	step(32043, "32043-06.htm", 18)
	step(32043, "32043-20.htm", 18)
	if step(32043, "32043-18.htm", 18) != "32043-21.htm" {
		t.Fatal(saved)
	}
	step(32043, "32043-28.htm", 18)
	if step(32043, "talk", 18) != "32043-29.htm" {
		t.Fatal(saved)
	}
	step(32043, "32043-30.htm", 19)
	step(32046, "32046-35.htm", 20)
	step(32044, "w3_1", 20)
	step(32044, "w3_2", 20)
	step(32044, "32044-06.htm", 21)
	step(32044, "32044-10.htm", 21)
	step(32044, "32044-09.htm", 21)
	if step(32044, "32044-08.htm", 21) != "32044-11.htm" {
		t.Fatal(saved)
	}
	step(32044, "32044-17.htm", 22)
	step(32046, "32046-38.htm", 23)
	step(32047, "32047-26.htm", 24)
	step(32041, "32041-32.htm", 24)
	step(32047, "32047-32.htm", 25)
	step(32041, "32041-32.htm", 0)
	step(32041, "32041-32.htm", 0)
	if len(bag) != 1 || bag[854] != 1 {
		t.Fatal(bag)
	}
	step(32046, "32046-06.htm", 1)
}

func TestPavelAbortAndInvalidState(t *testing.T) {
	for _, stage := range []int32{100, 126, 410, 811, 418, 122} {
		if dwarfCond(120, stage) != -2 {
			t.Fatal(stage)
		}
	}
	x := dwarfStep{q: 120, stage: 318, action: "abort", items: map[int32]int32{8058: 1, 8059: 1, 8060: 1, 8290: 1, 8291: 1, 8292: 1, 854: 1, 8289: 1}, delta: map[int32]int32{}}
	x.resolve()
	x.cleanup()
	if x.stage != 0 || len(x.delta) != 6 || !x.has(854, 8289) {
		t.Fatal(x)
	}
}

func TestLastImperialPrince(t *testing.T) {
	x := dwarfStep{q: 119, n: 31453, level: 74, action: "31453-04.htm", delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || x.page != "31453-04b.htm" {
		t.Fatal(x)
	}
	x.items = map[int32]int32{7262: 1}
	x.level = 73
	x.resolve()
	if x.stage != 0 {
		t.Fatal(x)
	}
	x.level = 74
	x.resolve()
	if x.stage != 1 {
		t.Fatal(x)
	}
	lost := dwarfStep{q: 119, n: 32009, stage: 1, action: "32009-02.htm"}
	lost.resolve()
	if lost.stage != 0 || lost.page != "32009-02a.htm" {
		t.Fatal(lost)
	}
	x.n, x.action = 32009, "32009-03.htm"
	x.resolve()
	if x.stage != 2 {
		t.Fatal(x)
	}
	x.n, x.action = 31453, "31453-07.htm"
	x.resolve()
	x.cleanup()
	if x.stage != -1 || x.delta[57] != 68787 || x.count(7262) != 0 {
		t.Fatal(x)
	}
	x.delta = map[int32]int32{}
	x.resolve()
	if len(x.delta) != 0 {
		t.Fatal("replayed adena")
	}
}

func TestPavelYumiChoice(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	n := &npc{id: 707, data: &npcData{ID: managerYumi}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	s.game.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{
		114: {managerYumi: true}, 120: {managerYumi: true}, 121: {managerYumi: true},
	}}
	s.target, s.pageSource = n.id, n
	for _, v := range []struct {
		manager, research, giant int32
		name                     string
	}{
		{0, 0, 1, "Q00121_PavelTheGiant"},
		{-1, 2, -1, "Q00120_PavelsLastResearch"},
	} {
		s.journal[114], s.journal[120], s.journal[121] = v.manager, v.research, v.giant
		before := s.journal
		s.page = `<a action="bypass Script">`
		handled, err := s.dwarfDialog("Script")
		if err != nil || !handled || s.journal != before || !hasBypass(s.page, "Script "+v.name+" talk") || !hasBypass(s.page, "Script Q00114_ResurrectionOfAnOldManager talk") {
			t.Fatal(err, s.page)
		}
		if handled, _ := s.dwarfDialog("Script " + v.name + " 32041-2.htm"); handled {
			t.Fatal("unadvertised reward")
		}
		s.pageSource = nil
		if handled, _ := s.dwarfDialog("Script " + v.name + " talk"); handled {
			t.Fatal("missing source")
		}
		s.pageSource = n
	}
}
