package interlude

import (
	"testing"
	"time"

	q "l2solo/internal/interlude/quest212"
	"l2solo/internal/storage"
)

func TestDutySpirits(t *testing.T) {
	now := time.Now()
	g := &Game{gamePack: gamePack{duty: &dutyData{spirits: map[int32]*npcData{q.Talianus: {ID: q.Talianus, Type: "Folk"}}}}}
	o := q.Outcome{Spawn: q.Talianus, Lifetime: 300 * time.Second}
	g.spawnDuty(o, point{}, now)
	g.spawnDuty(o, point{}, now)
	list := g.spirits.snapshot(now)
	if len(list) != 2 || list[0].id == list[1].id {
		t.Fatal("spawns", list)
	}
	done := make(chan bool, 2)
	for range 2 {
		go func() { _, ok := g.spirits.claim(list[0], now); done <- ok }()
	}
	first, second := <-done, <-done
	if first == second {
		t.Fatal("same spirit claimed twice or not at all")
	}
	until := now.Add(o.Lifetime)
	left := g.spirits.snapshot(until.Add(-1))
	if len(left) != 1 || left[0] != list[1] {
		t.Fatal("wrong spirit removed")
	}
	if _, ok := g.spirits.claim(list[1], until); ok {
		t.Fatal("expired spirit")
	}
	g.spirits.restore(list[0], until)
	if len(g.spirits.snapshot(until)) != 0 {
		t.Fatal("expired spirit persisted")
	}
}

func TestDutyRestore(t *testing.T) {
	if _, err := loadDutyPages(t.TempDir()); err == nil {
		t.Fatal("missing pages")
	}
	for _, stage := range []int32{-2, 2, 3, 6, 7, 8, 9, 12, 13, 15, 16, 17, 18, 19} {
		if _, err := dutySnapshot(stage, true, nil); err == nil {
			t.Fatal("missing proof or bad stage", stage)
		}
	}
	for _, tc := range []struct{ stage, id, count, slot int32 }{
		{2, 3027, 1, 8}, {5, 2638, 10, -1}, {11, 2641, 20, -1}, {12, 2641, 19, -1}, {14, 2644, 1, -1}, {18, 2634, 2, -1}, {-1, 2634, 1, -1},
	} {
		if _, err := dutySnapshot(tc.stage, true, map[int32]storage.InterludeItem{tc.id: {Quantity: tc.count, EquippedSlot: tc.slot}}); err == nil {
			t.Fatal("invalid inventory", tc)
		}
	}
	v, err := dutySnapshot(0, true, nil)
	if err != nil || !v.SecondClassChange35 || v.Completed {
		t.Fatal("abandoned trial", v, err)
	}
	v, err = dutySnapshot(-1, true, nil)
	if err != nil || !v.Completed || dutyStage(v) != -1 {
		t.Fatal("completed trial after promotion", v, err)
	}
}
