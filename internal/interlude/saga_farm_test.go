package interlude

import "testing"

func TestFarmGrowthAndMeat(t *testing.T) {
	zero := func(int) int { return 0 }
	last := func(n int) int { return n - 1 }
	for _, base := range []int32{21451, 21470, 21489} {
		for _, food := range []int32{6643, 6644} {
			first := base + 1 + 4*(food-6643)
			if farmGrowth(base, food, false, zero) != first || farmGrowth(base, food, false, last) != first+3 {
				t.Fatal("infant", base, food)
			}
			for i := range int32(4) {
				id := first + i
				if farmGrowth(id, food, false, zero) != 0 || farmGrowth(id, 13287-food, true, zero) != 0 || farmGrowth(id, food, true, func(int) int { return 40 }) != 0 {
					t.Fatal("rejected feeding", id)
				}
				for pick := range 2 {
					adult := farmGrowth(id, food, true, func(n int) int {
						if n == 100 {
							return 39
						}
						return pick
					})
					want := first + 8 + i%2 + int32(2*pick)
					if id == 21472 || id == 21474 {
						want = 21481 + int32(pick)
					}
					if adult != want || meatChance(adult) == 0 || farmGrowth(adult, food, true, zero) != 0 {
						t.Fatal("meat stage", adult)
					}
				}
			}
		}
	}
	for id, threshold := range map[int32]int{21460: 601000, 21461: 480000, 21462: 447000, 21467: 808000, 21479: 477000, 21486: 863000, 21498: 509000, 21505: 920000} {
		x := dwarfStep{q: 631, n: id, stage: 1, action: "kill", items: map[int32]int32{7546: 119}, delta: map[int32]int32{}, roll: func(int) int { return threshold }}
		x.resolve()
		if x.stage != 1 || x.count(7546) != 119 {
			t.Fatal("threshold", id)
		}
		x.roll = func(int) int { return threshold - 1 }
		x.resolve()
		x.resolve()
		if x.stage != 2 || x.count(7546) != 120 {
			t.Fatal("duplicate", id)
		}
	}
}

func TestFarmReward(t *testing.T) {
	x := dwarfStep{q: 631, n: 31537, action: "31537-03.htm", level: 64, delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 0 || x.page != "31537-02.htm" {
		t.Fatal("underlevel")
	}
	x.level++
	x.resolve()
	if x.stage != 1 {
		t.Fatal("level 65")
	}
	x.stage = 2
	x.items = map[int32]int32{7546: 119}
	x.action = "0"
	x.resolve()
	if x.stage != 1 || x.count(4039) != 0 {
		t.Fatal("early reward")
	}
	x.stage = 2
	x.items[7546] = 120
	x.resolve()
	x.resolve()
	if x.count(4039) != 15 || x.count(7546) != 0 || x.stage != 0 {
		t.Fatal("reward")
	}
}
