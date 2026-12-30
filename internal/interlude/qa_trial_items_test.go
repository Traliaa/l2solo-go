package interlude

import (
	"testing"
	"time"
)

func TestQATrialQuotas(t *testing.T) {
	for _, tc := range []struct{ quest, stage, marker, item, cap int32 }{
		{212, 5, 0, 2638, 10}, {212, 11, 0, 2641, 20}, {212, 14, 0, 2644, 1},
		{217, 2, 0, 2746, 1}, {217, 6, 0, 2750, 10}, {217, 14, 0, 2756, 10}, {217, 19, 0, 2761, 10},
		{218, 4, 0, 3161, 10}, {218, 4, 0, 3163, 20}, {218, 9, 0, 3164, 20}, {218, 15, 0, 3171, 1},
		{219, 6, 0, 3182, 10}, {219, 17, 3193, 3196, 10}, {219, 17, 3199, 3200, 1},
		{220, 1, 0, 3205, 10}, {220, 4, 3223, 3222, 1}, {220, 4, 3225, 3224, 4}, {220, 4, 3227, 3226, 2}, {220, 4, 3233, 3234, 30}, {220, 6, 0, 3219, 20},
		{223, 2, 0, 3290, 100}, {223, 6, 0, 3289, 30}, {223, 10, 0, 3291, 100}, {223, 12, 0, 3292, 100},
		{226, 8, 0, 2813, 1}, {229, 2, 3310, 3313, 20}, {229, 6, 3328, 3329, 20},
	} {
		bag := map[int32]int32{tc.item: tc.cap - 1}
		count := func(id int32) int32 { return bag[id] }
		read := func() qaGoal { return qaObjective(tc.quest, tc.stage, count) }
		if tc.marker != 0 {
			if read().collected != 0 {
				t.Fatal("inactive assignment", tc)
			}
			bag[tc.marker] = 1
		}
		before := read()
		bag[tc.item]++
		full := read()
		if !full.advances(before) || full.collected != tc.cap {
			t.Fatal(tc, before, full)
		}
		bag[tc.item]++
		bag[57], bag[7254], bag[7562] = 100000, 500, 40
		if read() != full || qaObjective(tc.quest, 0, count) != (qaGoal{}) {
			t.Fatal("wrong credit", tc, read())
		}
	}
}

func TestQATrialReceipts(t *testing.T) {
	for _, tc := range []struct {
		quest, stage int32
		steps        []map[int32]int32
	}{
		{217, 6, []map[int32]int32{{2749: 9, 2750: 4}, {2752: 1, 2750: 4}, {2752: 1, 2750: 5}}},
		{219, 17, []map[int32]int32{{3193: 1, 3194: 10, 3199: 1}, {3198: 1, 3199: 1}, {3198: 1, 3199: 1, 3200: 1}, {3198: 1, 3201: 1}}},
		{220, 4, []map[int32]int32{{3229: 1}, {3225: 1}, {3225: 1, 3224: 3}, {3224: 4}, {3212: 1}}},
		{229, 2, []map[int32]int32{{3310: 1, 3311: 19}, {3317: 1}, {3317: 1, 3315: 1}, {3317: 1, 3316: 1}, {3317: 1, 3316: 1, 3320: 1}}},
		{229, 6, []map[int32]int32{{3327: 1}, {3328: 1}, {3328: 1, 3329: 20}, {3330: 1}, {3029: 1}}},
	} {
		var prev qaGoal
		for _, bag := range tc.steps {
			cur := qaObjective(tc.quest, tc.stage, func(id int32) int32 { return bag[id] })
			if !cur.advances(prev) || cur.advances(cur) {
				t.Fatal(tc.quest, bag, prev, cur)
			}
			prev = cur
		}
	}
}

func TestQASecondTransferWindow(t *testing.T) {
	for i, tc := range []struct{ quest, stage, item int32 }{{217, 6, 2749}, {218, 4, 3162}, {219, 6, 3181}, {223, 12, 3292}} {
		r := qaPaths[i]
		p := qaProgress{class: r.first, level: 40, quest: tc.quest, stage: tc.stage}
		bag := map[int32]int32{tc.item: 1}
		var watch qaWatch
		now := time.Unix(1, 0)
		observe := func() (string, bool) {
			p.goal = qaObjective(tc.quest, tc.stage, func(id int32) int32 { return bag[id] })
			now = now.Add(qaInterval)
			return watch.observe(now, r, p)
		}
		observe()
		observe()
		bag[tc.item]++
		if reason, stop := observe(); reason != "progress" || stop || watch.attempts != 0 {
			t.Fatal(tc, reason)
		}
		for n := 1; n <= qaLimit; n++ {
			p.xp++
			bag[57]++
			bag[3291]++
			if reason, stop := observe(); reason != "transfer_stalled" || stop != (n == 3) {
				t.Fatal(tc, n, reason, stop)
			}
		}
	}
}
