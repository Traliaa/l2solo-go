package quest402

import "testing"

func start(t *testing.T) State {
	t.Helper()
	var s State
	for _, c := range []struct {
		npc          int32
		page         int
		class, level int32
	}{{30417, 8, 0, 18}, {30417, 8, 4, 20}, {30417, 8, 10, 19}, {30332, 8, 0, 19}, {30417, 5, 0, 19}, {30417, 14, 0, 20}} {
		if got, r := s.Choose(c.npc, c.page, c.class, c.level); got != s || r != (Reward{}) {
			t.Fatal("invalid start", c)
		}
	}
	s, r := s.Choose(30417, 8, 0, 19)
	if s.Count(1271) != 1 || r != (Reward{}) {
		t.Fatal("start")
	}
	return s
}

func TestKnightRoute(t *testing.T) {
	for coins, want := range []int32{0, 0, 0, 1500, 3420, 5340, 7260} {
		s := start(t)
		for i, c := range []struct {
			npc, mob int32
			page, n  int
		}{{30332, 20775, 2, 10}, {30289, 27024, 3, 12}, {30379, 20038, 2, 20}, {30037, 20030, 2, 20}, {30039, 20103, 2, 20}, {30031, 20404, 2, 10}} {
			if i == coins {
				break
			}
			s, _ = s.Choose(c.npc, c.page, 0, 19)
			mark := int32(1168 + i*2)
			if s.Count(mark) != 1 {
				t.Fatal("mark", i)
			}
			for k := 1; k < c.n; k++ {
				s = s.Kill(c.mob, 0)
			}
			if next, r := s.Talk(c.npc); next != s || r != (Reward{}) {
				t.Fatal("premature coin", i)
			}
			s = s.Kill(c.mob, 0)
			if s.Count(mark+1) != c.n || s.Kill(c.mob, 0) != s {
				t.Fatal("quota", i)
			}
			var r Reward
			s, r = s.Talk(c.npc)
			if s.Count(mark)+s.Count(mark+1) != 0 || s.Count(int32(1162+i)) != 1 || r != (Reward{}) {
				t.Fatal("coin", i)
			}
			if next, _ := s.Choose(c.npc, c.page, 0, 19); next != s {
				t.Fatal("repeat job")
			}
			if next, _ := s.Talk(c.npc); next != s {
				t.Fatal("repeat coin")
			}
		}
		if coins == 3 {
			s, _ = s.Choose(30031, 2, 0, 19)
			s = s.Kill(20404, 3)
			if s.Count(1178) != 1 || s.Count(1179) != 1 {
				t.Fatal("missing unfinished assignment")
			}
		}
		for _, page := range []int{8, 13, 14, 15} {
			if page == 14 && coins == 3 || page == 13 && (coins == 4 || coins == 5) {
				continue
			}
			if got, r := s.Choose(30417, page, 0, 19); got != s || r != (Reward{}) {
				t.Fatal("wrong choice", coins, page)
			}
		}
		next, r := s.Talk(30417)
		if coins < 6 && (next != s || r != (Reward{})) {
			t.Fatal("automatic early finish")
		}
		if coins < 3 {
			continue
		}
		if coins < 6 {
			page := 13
			if coins == 3 {
				page = 14
			}
			if got, _ := s.Choose(30332, page, 0, 19); got != s {
				t.Fatal("wrong master")
			}
			next, r = s.Choose(30417, page, 0, 19)
		}
		if r != (Reward{3200, want}) || next.Count(1161) != 1 || next.Count(1271) != 0 {
			t.Fatal("reward", coins, r)
		}
		for id := int32(1162); id <= 1179; id++ {
			if next.Count(id) != 0 {
				t.Fatal("leftover", id)
			}
		}
		if got, r := next.Talk(30417); got != next || r != (Reward{}) {
			t.Fatal("repeat talk")
		}
		for _, page := range []int{8, 13, 14} {
			if got, r := next.Choose(30417, page, 0, 19); got != next || r != (Reward{}) {
				t.Fatal("repeat reward")
			}
		}
	}
}

func TestHunts(t *testing.T) {
	s := start(t)
	if s.Kill(20775, 0) != s {
		t.Fatal("no assignment")
	}
	for _, c := range []struct {
		npc, item   int32
		page, limit int
		mobs        []int32
	}{
		{30332, 1169, 2, 10, []int32{20775}},
		{30289, 1171, 3, 5, []int32{27024}},
		{30379, 1173, 2, 10, []int32{20038, 20043, 20050}},
		{30037, 1175, 2, 5, []int32{20030, 20027, 20024}},
		{30039, 1177, 2, 4, []int32{20103, 20106, 20108}},
		{30031, 1179, 2, 4, []int32{20404}},
	} {
		active, _ := s.Choose(c.npc, c.page, 0, 19)
		for _, mob := range c.mobs {
			if active.Kill(mob, c.limit-1).Count(c.item) != 1 {
				t.Fatal("missing drop", mob)
			}
			if c.limit < 10 && (active.Kill(mob, c.limit) != active || active.Kill(mob, -1) != active) {
				t.Fatal("chance", mob)
			}
		}
		if active.Kill(999, 0) != active {
			t.Fatal("unrelated kill")
		}
	}
}

func TestParallelAssignments(t *testing.T) {
	var s State
	if next, _ := s.Choose(30289, 3, 0, 19); next != s || s.Kill(27024, 0) != s {
		t.Fatal("inactive quest")
	}
	s = start(t)
	s, _ = s.Choose(30289, 3, 0, 19)
	s, _ = s.Choose(30332, 2, 0, 19)
	for range 10 {
		s = s.Kill(20775, 9).Kill(27024, 4)
	}
	s, _ = s.Talk(30332)
	if s.Count(1162) != 1 || s.Count(1171) != 10 {
		t.Fatal("crossed assignments")
	}
	if next, _ := s.Talk(30289); next != s {
		t.Fatal("Raymond needs twelve crucifixes")
	}
	s = s.Kill(27024, 4).Kill(27024, 4)
	s, _ = s.Talk(30289)
	if s.Count(1162) != 1 || s.Count(1163) != 1 {
		t.Fatal("lost parallel progress")
	}
	if next, r := s.Choose(30417, 14, 0, 19); next != s || r != (Reward{}) {
		t.Fatal("two coins")
	}
}
