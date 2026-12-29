package interlude

import "testing"

func TestScholar(t *testing.T) {
	start := scholarEvent{npc: 30461, choice: "04"}
	for _, c := range []int32{11, 26, 39} {
		if start.resolve(0, c, 34, false, nil).stage != 0 || start.resolve(0, c, 35, true, nil).delta[7562] != 0 || start.resolve(0, c, 35, false, nil).delta[7562] != 168 {
			t.Fatal(c)
		}
	}
	if start.resolve(0, 4, 40, false, nil).stage != 0 {
		t.Fatal("Knight")
	}
	for _, level := range []int32{35, 36} {
		var stage int32
		b := map[int32]int32{}
		apply := func(e scholarEvent, want int32) trialResult {
			t.Helper()
			r := e.resolve(stage, 11, level, false, b)
			if r.stage != want {
				t.Fatal(stage, e, want, r)
			}
			for id, n := range r.delta {
				b[id] += n
				if b[id] < 0 {
					t.Fatal(id)
				}
			}
			stage = r.stage
			return r
		}
		talk := func(id int32, key string, next int32) { t.Helper(); apply(scholarEvent{npc: id, choice: key}, next) }
		collect := func(npc, count, next int32) {
			t.Helper()
			for range count - 1 {
				apply(scholarEvent{npc: npc, kill: true, coin: true}, stage)
			}
			apply(scholarEvent{npc: npc, kill: true, coin: true}, next)
		}
		apply(start, 1)
		apply(start, 1)
		talk(30070, "02", 2)
		talk(30608, "02", 3)
		talk(30071, "", 4)
		talk(30608, "", 5)
		talk(30609, "05", 6)
		talk(30608, "08", 7)
		talk(30609, "09", 8)
		talk(30608, "", 9)
		talk(30071, "04", 10)
		talk(30608, "", 11)
		apply(scholarEvent{npc: 20580, kill: true}, 11)
		collect(20580, 4, 11)
		talk(30608, "14", 11)
		collect(20580, 1, 12)
		talk(30608, "14", 13)
		talk(30070, "", 14)
		talk(30461, "", 15)
		talk(30115, "03", 16)
		collect(20235, 1, 16)
		collect(20279, 1, 16)
		collect(20068, 5, 16)
		collect(20068, 1, 16)
		collect(20269, 5, 17)
		talk(30115, "", 18)
		if level == 35 {
			talk(30461, "09", 18)
			talk(30461, "09", 18)
			talk(30461, "", 18)
			if b[2678] != 1 {
				t.Fatal("instruction")
			}
			level = 36
			talk(30461, "", 19)
		} else {
			talk(30461, "09", 19)
		}
		talk(30610, "10", 20)
		talk(30111, "05", 21)
		talk(30609, "14", 22)
		talk(30111, "09", 23)
		talk(30230, "02", 24)
		talk(30316, "02", 25)
		talk(30611, "04", 26)
		talk(30458, "", 26)
		talk(30612, "", 27)
		talk(30612, "04", 27)
		talk(30103, "04", 27)
		talk(30608, "", 27)
		talk(30103, "", 27)
		apply(scholarEvent{npc: 20554, kill: true, percentile: 30}, 27)
		if b[2708] != 0 {
			t.Fatal("Grandis 30")
		}
		for range 2 {
			apply(scholarEvent{npc: 20554, kill: true, percentile: 29}, 27)
		}
		if b[2708] != 1 {
			t.Fatal("Grandis 29")
		}
		talk(30612, "04", 28)
		collect(20201, 10, 28)
		collect(20158, 12, 28)
		collect(20552, 5, 28)
		collect(20567, 4, 28)
		talk(30612, "07", 28)
		collect(20567, 1, 29)
		talk(30612, "07", 30)
		talk(30610, "14", 31)
		end := scholarEvent{npc: 30461}
		r := apply(end, -1)
		if r.xp != 80265 || r.sp != 30000 || b[2674] != 1 || b[7562] != 168 {
			t.Fatal(r, b)
		}
		for id := int32(2675); id <= 2720; id++ {
			if b[id] != 0 {
				t.Fatal("leftover", id)
			}
		}
		if second := apply(end, -1); second.xp != 0 || second.sp != 0 || len(second.delta) != 0 {
			t.Fatal("duplicate reward")
		}
	}
}
