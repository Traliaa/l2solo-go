package interlude

import (
	"maps"
	"math"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func darkRoll(result int) func(int) int {
	return func(n int) int {
		if result < 0 || result >= n {
			panic("invalid dark quest roll")
		}
		return result
	}
}

func TestDarkRepeatAccessJournalAndAbort(t *testing.T) {
	for _, q := range darkRepeatRoutes() {
		for _, race := range []int32{0, 2} {
			x := darkRepeatStep{race: race, level: q.level - 1}
			if err := x.resolve(q, q.file(q.start), nil); err != nil || x.stage != 0 {
				t.Fatal(q.id, x, err)
			}
			x.level++
			if err := x.resolve(q, q.file(q.start), nil); err != nil {
				t.Fatal(err)
			}
			if q.darkOnly && race != 2 {
				if x.stage != 0 || x.page != 0 {
					t.Fatal(q.id, x)
				}
				continue
			}
			if x.stage != 1 || x.page != q.start || !q.valid(x.stage) || q.valid(2) != (q.limit > 0) || q.valid(-1) || q.valid(3) {
				t.Fatal(q.id, x)
			}
			if x.resolve(q, q.file(q.start), nil) == nil {
				t.Fatal("replayed start", q.id)
			}
			if err := x.resolve(q, "abort", nil); err != nil || x.stage != 0 || !x.clear || len(x.gains) != 0 {
				t.Fatal(q.id, x, err)
			}
		}
	}
}

func TestDarkRepeatDrops(t *testing.T) {
	for _, q := range darkRepeatRoutes() {
		if id, n := q.drop(0, nil); id != 0 || n != 0 {
			t.Fatal(q.id)
		}
		for mob, chance := range q.chances {
			if q.id == 264 {
				for i := 0; i < 2; i++ {
					id, n := q.drop(mob, darkRoll(i))
					want := int32(i + 1)
					if mob == 20003 {
						want *= 2
					}
					if id != 1367 || n != want {
						t.Fatal(id, n)
					}
				}
				continue
			}
			want := q.item
			if q.id == 263 && mob != 20385 {
				want = 1117
			}
			if id, n := q.drop(mob, darkRoll(chance-1)); id != want || n != 1 {
				t.Fatal(q.id, mob, id, n)
			}
			if _, n := q.drop(mob, darkRoll(chance)); n != 0 {
				t.Fatal(q.id, mob, n)
			}
		}
	}
}

func TestDarkRepeatFixedRewards(t *testing.T) {
	for _, q := range darkRepeatRoutes() {
		if q.limit == 0 {
			continue
		}
		x := darkRepeatStep{stage: 1, first: q.limit - 1}
		if err := x.resolve(q, "talk", nil); err != nil || len(x.gains) != 0 || x.stage != 1 {
			t.Fatal(x, err)
		}
		n := int32(1)
		if q.id == 264 {
			n = 4
		}
		if err := x.collect(q, q.item, n); err != nil || x.stage != 2 || x.gains[q.item] != n {
			t.Fatal(x, err)
		}
		if x.collect(q, q.item, n) == nil {
			t.Fatal("extra drop")
		}
		// Reload only the saved condition and the actual quantity, including excess claws.
		y := darkRepeatStep{stage: x.stage, first: x.first + n}
		if err := y.resolve(q, "talk", darkRoll(0)); err != nil || y.stage != 0 || !y.clear {
			t.Fatal(y, err)
		}
		want := map[int32]map[int32]int32{262: {57: 3000}, 264: {43: 1}, 319: {57: 3350, 1060: 1}, 320: {57: 8470}, 324: {57: 5810}}
		if !maps.Equal(y.gains, want[q.id]) {
			t.Fatal(q.id, y.gains)
		}
		z := darkRepeatStep{stage: y.stage, level: q.level, race: 2}
		if err := z.resolve(q, "talk", nil); err != nil || len(z.gains) != 0 || z.page != q.start-1 {
			t.Fatal(z, err)
		}
		if err := z.resolve(q, q.file(q.start), nil); err != nil || z.stage != 1 {
			t.Fatal(z, err)
		}
	}
}

func TestDarkRepeatClawTable(t *testing.T) {
	q := darkRepeatRoutes()[2]
	for roll, item := range []int32{43, 57, 36, 36, 36, 462, 462, 462, 1061, 1061, 1061, 48, 48, 48, 35, 35, 35} {
		x := darkRepeatStep{stage: 2, first: 50}
		want := map[int32]int32{item: 1}
		if item == 57 {
			want[57] = 1000
		}
		if item == 462 {
			want[57] = 50
		}
		if err := x.resolve(q, "talk", darkRoll(roll)); err != nil || !maps.Equal(x.gains, want) {
			t.Fatal(roll, x, err)
		}
	}
}

func TestDarkRepeatContinuous(t *testing.T) {
	for _, v := range []struct {
		route                                  int
		first, second, class, adena, shot, qty int32
	}{
		{1, 4, 5, 31, 230, 0, 0}, {1, 4, 6, 31, 1260, 0, 0}, {3, 9, 0, 31, 108, 5789, 6000}, {3, 10, 0, 38, 620, 5790, 3000},
	} {
		q := darkRepeatRoutes()[v.route]
		x := darkRepeatStep{stage: 1, first: v.first, second: v.second, class: v.class}
		if err := x.resolve(q, "talk", nil); err != nil || x.stage != 1 || !x.clear || x.gains[57] != v.adena || x.gains[v.shot] != v.qty {
			t.Fatal(x, err)
		}
		y := darkRepeatStep{stage: x.stage}
		if err := y.resolve(q, "talk", nil); err != nil || len(y.gains) != 0 {
			t.Fatal(y, err)
		}
		if err := y.resolve(q, q.file(7), nil); err != nil || y.stage != 1 {
			t.Fatal(y, err)
		}
		if err := y.resolve(q, q.file(6), nil); err != nil || y.stage != 0 || !y.clear {
			t.Fatal(y, err)
		}
	}
	q := darkRepeatRoutes()[3]
	for _, r := range []storage.InterludeQuest{{QuestID: 265, Stage: 0, PathCounter: 1}, {QuestID: 106, Stage: -1}} {
		x := darkRepeatStep{stage: 1, first: 1, class: 38, shotsTaken: darkShotsReceived(r)}
		if err := x.resolve(q, "talk", nil); err != nil || !maps.Equal(x.gains, map[int32]int32{57: 12}) {
			t.Fatal(x, err)
		}
	}
	x := darkRepeatStep{stage: 1, first: math.MaxInt32}
	if x.resolve(q, "talk", nil) == nil {
		t.Fatal("overflow accepted")
	}
}

func TestDarkRepeatPartyRollBelongsToKiller(t *testing.T) {
	a, b := peerPair(t)
	a.publishPeer()
	b.publishPeer()
	now := time.Now()
	if !a.game.partyRequest(a.actor, packet{0x29}.text("Two").ints(4), now) || !a.game.partyRequest(b.actor, packet{0x2a}.ints(1), now) {
		t.Fatal("party")
	}
	q := darkRepeatRoutes()[0]
	a.game.darkRepeat = map[int32]*darkRepeatQuest{q.id: q}
	b.journal[q.id] = 1
	rolls := 0
	a.pathDraw = func(int) int { rolls++; return 99 }
	b.pathDraw = func(int) int { t.Fatal("party member roll"); return 99 }
	if err := a.darkRepeatKill(20400); err != nil || rolls != 0 {
		t.Fatal(err, rolls)
	}
	a.journal[q.id] = 1
	if err := a.darkRepeatKill(20400); err != nil || rolls != 1 || b.journal[q.id] != 1 {
		t.Fatal(err, rolls)
	}
	a.journal[q.id] = 2
	if err := a.darkRepeatKill(20400); err != nil || rolls != 1 {
		t.Fatal(err, rolls)
	}
}
