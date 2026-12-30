// Adapted from CT0 0.1.27 Q00262–Q00265, Q00319, Q00320 and Q00324. See NOTICE.
package interlude

import (
	"fmt"
	"math"
)

type darkRepeatQuest struct {
	id, npc, level, start, limit, item, second int32
	darkOnly                                   bool
	name                                       string
	chances                                    map[int32]int
	rewards                                    []int32
	pages                                      map[int32]string
}

func darkRepeatRoutes() []*darkRepeatQuest {
	return []*darkRepeatQuest{
		{id: 262, npc: 30137, level: 8, start: 3, limit: 10, item: 707, name: "Q00262_TradeWithTheIvoryTower", chances: map[int32]int{20400: 40, 20007: 30}},
		{id: 263, npc: 30346, level: 8, start: 3, item: 1116, second: 1117, darkOnly: true, name: "Q00263_OrcSubjugation", chances: map[int32]int{20385: 50, 20386: 50, 20387: 50, 20388: 50}},
		{id: 264, npc: 30136, level: 3, start: 3, limit: 50, item: 1367, name: "Q00264_KeenClaws", chances: map[int32]int{20003: 100, 20456: 100}, rewards: []int32{43, 36, 462, 1061, 48, 35}},
		{id: 265, npc: 30357, level: 6, start: 3, item: 1368, darkOnly: true, name: "Q00265_BondsOfSlavery", chances: map[int32]int{20004: 50, 20005: 60}, rewards: []int32{5789, 5790}},
		{id: 319, npc: 30138, level: 11, start: 4, limit: 5, item: 1045, name: "Q00319_ScentOfDeath", chances: map[int32]int{20015: 20, 20020: 20}, rewards: []int32{1060}},
		{id: 320, npc: 30359, level: 10, start: 4, limit: 10, item: 809, darkOnly: true, name: "Q00320_BonesTellTheFuture", chances: map[int32]int{20517: 18, 20518: 20}},
		{id: 324, npc: 30351, level: 18, start: 4, limit: 10, item: 1077, name: "Q00324_SweetestVenom", chances: map[int32]int{20034: 22, 20038: 23, 20043: 25}},
	}
}
func (q *darkRepeatQuest) file(i int32) string { return fmt.Sprintf("%d-%02d.htm", q.npc, i) }
func (q *darkRepeatQuest) link(i int32) string { return "Script " + q.name + " " + q.file(i) }
func (q *darkRepeatQuest) valid(stage int32) bool {
	return stage == 0 || stage == 1 || stage == 2 && q.limit > 0
}

func (q *darkRepeatQuest) drop(mob int32, roll func(int) int) (int32, int32) {
	chance := q.chances[mob]
	if chance == 0 {
		return 0, 0
	}
	if q.id == 264 {
		count := int32(1 + roll(2))
		if mob == 20003 {
			count *= 2
		}
		return q.item, count
	}
	if roll(100) >= chance {
		return 0, 0
	}
	if q.id == 263 && mob != 20385 {
		return q.second, 1
	}
	return q.item, 1
}

type darkRepeatStep struct {
	stage, page, first, second, level, race, class int32
	shotsTaken                                     bool
	gains                                          map[int32]int32
	clear                                          bool
}

func (x *darkRepeatStep) resolve(q *darkRepeatQuest, action string, roll func(int) int) error {
	x.gains = map[int32]int32{}
	if !q.valid(x.stage) {
		return errRefused
	}
	if action == "abort" && x.stage > 0 {
		x.stage, x.clear = 0, true
		return nil
	}
	if x.stage == 0 {
		switch {
		case q.darkOnly && x.race != 2:
			x.page = 0
		case x.level < q.level:
			x.page = q.start - 2
		case action == "talk":
			x.page = q.start - 1
		case action == q.file(q.start) && x.first == 0 && x.second == 0:
			x.stage, x.page = 1, q.start
		default:
			return errRefused
		}
		return nil
	}
	if q.limit == 0 {
		switch action {
		case q.file(6):
			x.stage, x.page, x.clear = 0, 6, true
			return nil
		case q.file(7):
			x.page = 7
			return nil
		}
	}
	if action != "talk" {
		return errRefused
	}
	x.page = q.start + 1
	if q.limit == 0 {
		if x.first == 0 && x.second == 0 {
			return nil
		}
	} else if q.id >= 319 {
		if x.stage != 2 {
			return nil
		}
	} else if x.first < q.limit {
		return nil
	}
	x.page, x.clear = q.start+2, true
	if q.limit != 0 {
		x.stage = 0
	}
	// General.ini AltVillagesRepQuestReward=False keeps both quantity bonuses.
	a, b := int64(x.first), int64(x.second)
	var adena int64
	switch q.id {
	case 262:
		adena = 3000
	case 263:
		adena = 20*a + 30*b
		if a+b >= 10 {
			adena += 1000
		}
	case 264:
		switch n := roll(17); {
		case n == 0:
			x.gains[43] = 1
		case n == 1:
			adena = 1000
		case n < 5:
			x.gains[36] = 1
		case n < 8:
			x.gains[462] = 1
			adena = 50
		case n < 11:
			x.gains[1061] = 1
		case n < 14:
			x.gains[48] = 1
		default:
			x.gains[35] = 1
		}
	case 265:
		adena = 12 * a
		if a >= 10 {
			adena += 500
		}
		if !x.shotsTaken {
			// Only Dark Elf classes normally qualify. Include active subclasses.
			c := x.class
			if c >= 10 && c <= 17 || c >= 25 && c <= 30 || c >= 38 && c <= 43 || c >= 49 && c <= 52 || c >= 94 && c <= 98 || c >= 103 && c <= 105 || c >= 110 && c <= 112 || c == 115 || c == 116 {
				x.gains[5790] = 3000
			} else {
				x.gains[5789] = 6000
			}
		}
	case 319:
		adena = 3350
		x.gains[1060] = 1
	case 320:
		adena = 8470
	case 324:
		adena = 5810
	}
	if adena > math.MaxInt32 {
		return errRefused
	}
	if adena > 0 {
		x.gains[57] = int32(adena)
	}
	return nil
}

func (x *darkRepeatStep) collect(q *darkRepeatQuest, item, count int32) error {
	if x.stage != 1 || count <= 0 || item == 0 || item != q.item && item != q.second {
		return errRefused
	}
	x.gains = map[int32]int32{item: count}
	if q.limit > 0 && int64(x.first)+int64(count) >= int64(q.limit) {
		x.stage = 2
	}
	return nil
}
