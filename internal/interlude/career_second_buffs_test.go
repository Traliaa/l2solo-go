package interlude

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func TestSecondBoonTargetChecks(t *testing.T) {
	for _, id := range []int32{1036, 1059, 1077, 1085, 1086, 1087, 1182, 1189, 1191, 1240, 1242} {
		line := secondBoon(id)
		w := attackSkill{id: id, rank: 1, modifier: &attackModifier{group: line.group}}
		if !w.peerShield() || !w.selfBuff() {
			t.Fatal("valid buff rejected", id)
		}
		for _, rank := range []int32{0, line.ranks + 1} {
			w.rank = rank
			if w.peerShield() || w.selfBuff() {
				t.Fatal("invalid rank", id, rank)
			}
		}
		w.rank = 1
		w.modifier.group = "PA_DOWN"
		if w.peerShield() || w.selfBuff() {
			t.Fatal("invalid group", id)
		}
	}
}

func checkSecondBoons(t *testing.T, p gamePack) {
	t.Helper()
	game := &Game{gamePack: p}
	for _, tc := range []struct {
		id, rank, initial, cost int32
		factor                  float64
	}{
		{1036, 1, 8, 31, 1.23}, {1036, 2, 10, 38, 1.30},
		{1059, 1, 5, 18, 1.55}, {1059, 2, 8, 31, 1.65}, {1059, 3, 10, 38, 1.75},
		{1077, 1, 5, 18, 1.2}, {1077, 2, 8, 31, 1.25}, {1077, 3, 10, 38, 1.3},
		{1085, 1, 4, 16, 1.15}, {1085, 2, 6, 24, 1.23}, {1085, 3, 9, 35, 1.3},
		{1086, 1, 8, 31, 1.15}, {1086, 2, 10, 38, 1.33},
		{1087, 1, 5, 18, 2}, {1087, 2, 8, 31, 3}, {1087, 3, 10, 38, 4},
		{1182, 1, 5, 18, 15}, {1182, 2, 7, 28, 23}, {1182, 3, 8, 31, 30},
		{1189, 1, 6, 24, 15}, {1189, 2, 7, 28, 23}, {1189, 3, 8, 31, 30},
		{1191, 1, 5, 22, 15}, {1191, 2, 7, 28, 23}, {1191, 3, 8, 31, 30},
		{1240, 1, 7, 28, 2}, {1240, 2, 9, 35, 3}, {1240, 3, 10, 42, 4},
		{1242, 1, 7, 28, 1.30}, {1242, 2, 9, 35, 1.32}, {1242, 3, 10, 42, 1.35},
	} {
		t.Run(fmt.Sprintf("buff_%d_%d", tc.id, tc.rank), func(t *testing.T) {
			class := int32(17)
			priority := tc.rank
			var magic int32
			switch tc.id {
			case 1036:
				priority++
				magic = []int32{44, 52}[tc.rank-1]
			case 1059:
				class = 43
				magic = []int32{25, 44, 52}[tc.rank-1]
			case 1087:
				class = 30
			case 1240, 1242:
				magic = 32 + 8*tc.rank
			}
			lessonAt := func(rank int32) skillDefinition {
				t.Helper()
				for _, lesson := range p.classes[class].training {
					if lesson.ID == tc.id && lesson.Level == rank && lesson.Def.Attack != nil {
						return lesson.Def
					}
				}
				t.Fatalf("missing buff %d/%d for class %d", tc.id, rank, class)
				return skillDefinition{}
			}
			d := lessonAt(tc.rank)
			checkServitorBoon(t, d)
			w := d.Attack
			if !w.peerShield() || w.initial != tc.initial || w.cost != tc.cost || w.magicLevel != magic || w.reach != 400 || w.escape != 900 || w.hit != 4000 || w.reuse != 6000 || w.modifier.factor != tc.factor || w.modifier.priority != priority || w.modifier.duration != 20*time.Minute {
				t.Fatal("CT0 parameters", w)
			}
			a, _ := shieldPair(t, d, 32)
			cls := a.game.classes[0]
			cls.crit = 10
			cls.mAtk, cls.mDef = 100, 100
			a.game.classes[0] = cls
			a.target = a.actor.id
			before, _, _ := a.attributes()
			now := time.Now()
			total := tc.initial + tc.cost
			a.mp = total - 1
			castShield(t, a, now)
			if len(a.pending) != 0 || a.mp != total-1 || !a.skillReuse[d.ID].IsZero() {
				t.Fatal("insufficient MP")
			}
			a.mp = 80
			castShield(t, a, now)
			if len(a.pending) != 1 || a.mp != 80-tc.initial || len(a.boosts) != 0 {
				t.Fatal("start", a.mp)
			}
			tickShield(t, a, a.ready)
			after, _, _ := a.attributes()
			want := before
			scale := func(v int32) int32 { return int32(math.Round(float64(v) * tc.factor)) }
			switch tc.id {
			case 1036:
				want.mDef = int32(float64(before.mDef) * tc.factor)
			case 1059:
				want.magic = before.magic * tc.factor
				want.mAtk = int32(want.magic)
			case 1077:
				want.crit = scale(before.crit)
			case 1085:
				want.mSpeed = scale(before.mSpeed)
			case 1086:
				want.pSpeed = scale(before.pSpeed)
			case 1087:
				want.evasion += int32(tc.factor)
			case 1182, 1189, 1191:
				element := map[int32]int32{1182: 1, 1189: 2, 1191: 0}[tc.id]
				want.traits.resistance[element] += int32(tc.factor)
				for i := range int32(6) {
					w := &attackSkill{element: i, elementPower: 20}
					got := after.traits.elementFactor(elements{}, w)
					expected := attributeFactor(20 - float64(want.traits.resistance[i]))
					if got != expected {
						t.Fatal("elemental damage", i, got, expected)
					}
				}
			case 1240:
				want.accuracy += int32(tc.factor)
			case 1242:
				want.traits.criticalDamage *= tc.factor
			}
			stats := func(c template) [12]float64 {
				return [12]float64{float64(c.crit), float64(c.mSpeed), float64(c.pSpeed), float64(c.evasion), float64(c.accuracy), c.traits.criticalDamage, float64(c.mDef), float64(c.mAtk), c.magic, float64(c.traits.resistance[0]), float64(c.traits.resistance[1]), float64(c.traits.resistance[2])}
			}
			if stats(before) == stats(after) || stats(after) != stats(want) || a.mp != 80-total {
				t.Fatal("effect", stats(before), stats(after), stats(want), a.mp)
			}
			rows, _ := a.snapshotSkills(a.ready)
			resumed := &play{game: game}
			back := a.ready.Add(time.Millisecond)
			if err := resumed.resumeSkills(rows, back); err != nil {
				t.Fatal(err)
			}
			h := resumed.boosts[d.ID]
			if h.level != tc.rank || h.priority != priority || h.magicLevel != magic || h.amount != tc.factor || h.stat != modifierStat(tc.id) || !h.until.Equal(back.Add(20*time.Minute)) || !resumed.skillReuse[d.ID].After(back) {
				t.Fatal("restore", h, resumed.skillReuse)
			}
			if tc.rank > 1 && (resumed.applyModifier(back, lessonAt(1).Attack.buff(back)) || resumed.boosts[tc.id].level != tc.rank) {
				t.Fatal("weaker buff replaced stronger rank")
			}
			a.mp = 80
			castShield(t, a, back)
			if len(a.pending) != 0 || a.mp != 80 {
				t.Fatal("reuse")
			}
		})
	}
}
