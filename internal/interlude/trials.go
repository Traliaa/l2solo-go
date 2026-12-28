// Adapted from L2J Mobius CT0 0.1.27 Q00217 and Q00226. See NOTICE.
package interlude

// Stage 6 with the script's gupu flag set. The client still sees condition 6.
const declinedGupu = 106

func trialCond(stage int32) int32 {
	if stage == declinedGupu {
		return 6
	}
	return stage
}

type trialEvent struct {
	quest, npc  int32
	choice      string
	kill, abort bool
	roll        int
	where       point
}
type trialResult struct {
	stage int32
	page  string
	delta map[int32]int32
	spawn int32
	xp    int64
	sp    int32
}

func (r *trialResult) step(stage int32, page string, items ...int32) {
	r.stage, r.page = stage, page
	for _, id := range items {
		if id < 0 {
			r.delta[-id]--
		} else {
			r.delta[id]++
		}
	}
}
func (e trialEvent) resolve(stage, class, level int32, started bool, bag map[int32]int32) trialResult {
	r := trialResult{stage: stage, delta: map[int32]int32{}}
	if stage < 0 {
		return r
	}
	if e.abort {
		if stage > 0 {
			r.stage = 0
			for id, n := range bag {
				if e.quest == 217 && id >= 2735 && id <= 2761 || e.quest == 226 && id >= 2810 && id <= 2819 {
					r.delta[id] = -n
				}
			}
		}
		return r
	}
	if e.kill {
		if stage > 0 {
			r.hunt(e, bag)
		}
		return r
	}
	switch e.quest {
	case 217:
		r.trust(e, class, level, started)
	case 226:
		r.healer(e, class, level, started, bag)
	}
	return r
}

func (r *trialResult) trust(e trialEvent, class, level int32, started bool) {
	c := r.stage
	if c == 0 {
		if e.npc != 30191 {
			return
		}
		switch {
		case class != 4 && class != 11:
			r.page = "01a"
		case level < 37:
			r.page = "01"
		case e.choice == "04":
			r.step(1, "04", 2735, 2736)
			if !started {
				r.page = "04a"
				r.delta[7562] = 96
			}
		default:
			r.page = "03"
		}
		return
	}
	switch e.npc {
	case 30191:
		switch {
		case c < 9:
			r.page = "08"
		case c == 9:
			r.step(10, "05", -2740, -2741, 2739)
		case c < 22:
			r.page = "09"
		case c == 22:
			r.step(23, "06", -2742, -2743, 2744)
		case c == 23:
			r.page = "07"
		}
	case 30154:
		switch c {
		case 1:
			r.page = "01"
			switch e.choice {
			case "02":
				r.page = "02"
			case "03":
				r.step(2, "03", -2735, 2745)
			}
		case 2:
			r.page = "04"
		case 3:
			r.step(4, "05", -2746, -2747, -2745, 2741)
		default:
			r.page = "06"
		}
	case 30358:
		switch {
		case c == 4:
			r.page = "01"
			if e.choice == "02" {
				r.step(5, "02", -2736, 2748)
			}
		case c > 4 && c < 8:
			r.page = "05"
		case c == 8:
			r.step(9, "03", -2752, -2753, -2754, 2740)
		case c > 8:
			r.page = "04"
		}
	case 30464:
		switch {
		case c == 5:
			r.step(6, "01", -2748, 2755)
		case c == 6:
			r.page = "02"
		case c == 7:
			r.step(8, "03", -2755)
		case c > 7:
			r.page = "03"
		}
	case 30657:
		switch {
		case c == 10 || c == 11:
			r.page = "01"
			if e.choice == "03" {
				if level < 38 {
					r.step(11, "02")
				} else {
					r.step(12, "03", -2739, 2737, 2738)
				}
			}
		case c >= 12 && c < 22:
			r.page = "04"
		case c == 22:
			r.page = "05"
		}
	case 30565:
		switch {
		case c == 12:
			r.page = "01"
			if e.choice == "02" {
				r.step(13, "02", -2738, 2757)
			}
		case c > 12 && c < 16:
			r.page = "03"
		case c == 16:
			r.step(17, "04", -2758, 2743)
		case c > 16:
			r.page = "05"
		}
	case 30515:
		switch {
		case c == 13:
			r.page = "01"
			if e.choice == "02" {
				r.step(14, "02", -2757)
			}
		case c == 14:
			r.page = "03"
		case c == 15:
			r.step(16, "04", 2758)
			r.delta[2756] = -10
		case c > 15:
			r.page = "05"
		}
	case 30531:
		switch {
		case c == 17:
			r.page = "01"
			if e.choice == "02" {
				r.step(18, "02", -2737, 2759)
			}
		case c > 17 && c < 21:
			r.page = "03"
		case c == 21:
			r.step(22, "04", 2742)
		case c == 22:
			r.page = "05"
		}
	case 30621:
		switch {
		case c == 18:
			r.page = "01"
			if e.choice == "02" {
				r.step(19, "02", -2759, 2760)
			}
		case c == 19:
			r.page = "03"
		case c == 20:
			r.step(21, "04", -2760)
			r.delta[2761] = -10
		case c > 20:
			r.page = "05"
		}
	case 30031:
		if c == 23 {
			r.step(-1, "01", -2744, 2734)
			r.xp, r.sp = 39571, 2500
		}
	}
}
func (r *trialResult) healer(e trialEvent, class, level int32, started bool, bag map[int32]int32) {
	c := r.stage
	if c == 0 {
		if e.npc != 30473 {
			return
		}
		switch {
		case class != 4:
			r.page = "01"
		case level < 39:
			r.page = "02"
		case e.choice == "04":
			r.step(1, "04", 2810)
			if !started {
				r.page = "04a"
				r.delta[7562] = 104
			}
		default:
			r.page = "03"
		}
		return
	}
	switch e.npc {
	case 30473:
		switch {
		case c != 23:
			r.page = "05"
		case bag[2813] == 0:
			r.step(-1, "06", 2820)
			r.xp, r.sp = 118304, 26250
		case e.choice == "09":
			r.step(-1, "09", -2813, 2820)
			r.xp, r.sp = 134839, 50000
		case e.choice == "08":
			r.page = "08"
		default:
			r.page = "07"
		}
	case 30428:
		switch {
		case c < 3:
			r.page = "01"
			if e.choice == "02" {
				r.step(2, "02")
				r.spawn = 27134
			}
		case c == 3:
			r.step(4, "03", -2810)
		default:
			r.page = "04"
		}
	case 30659:
		r.page = []string{"01", "02", "03", "04", "05"}[e.roll]
	case 30424:
		if c == 4 {
			r.step(5, "01")
		} else if c > 4 {
			r.page = "02"
		}
	case 30658:
		switch c {
		case declinedGupu:
			r.step(9, "07")
		case 5:
			r.step(6, "01")
		case 6:
			switch e.choice {
			case "02":
				if bag[57] < 100000 {
					r.page = "05"
				} else {
					r.step(7, "02", 2812)
					r.delta[57] = -100000
				}
			case "03":
				r.step(declinedGupu, "03")
			default:
				r.page = "01"
			}
		case 7:
			r.page = "04"
		case 8:
			if bag[2814] == 1 {
				r.step(8, "06", -2814, 2813)
			} else if bag[2813] == 1 {
				r.page = "06"
				if e.choice == "07" {
					r.step(9, "07")
				}
			}
		default:
			if c > 8 {
				r.page = "07"
			}
		}
	case 30660:
		if c == 7 {
			r.page = "01"
			switch e.choice {
			case "02":
				r.page = "02"
			case "03":
				r.step(8, "03", -2812, 2814)
			}
		} else if bag[2814] > 0 {
			r.page = "04"
		}
	case 30327:
		switch {
		case c == 9:
			r.step(10, "01", 2815)
		case c > 9 && c < 22:
			r.page = "02"
		case c == 22:
			r.step(23, "03", -2811)
		case c == 23:
			r.page = "04"
		}
	case 30674:
		switch {
		case c == 10:
			r.page = "01"
			if e.choice == "02" {
				r.step(11, "02", -2815)
				r.spawn = 27123
			}
		case c == 11:
			r.page = "02a"
			r.spawn = 27123
		case c == 12:
			r.step(13, "03")
		case c > 12:
			r.page = "04"
		}
	case 30662, 30663, 30664:
		switch {
		case c == 13 || c == 14:
			r.page = "01"
		case c >= 15 && c <= 18:
			r.page = "02"
		case c >= 19 && c <= 21:
			r.step(21, "03")
		}
	case 30661:
		switch c {
		case 13, 14:
			r.step(14, "01")
			r.spawn = 27124
		case 15, 16:
			r.step(16, "02")
			r.spawn = 27125
		case 17, 18:
			r.step(18, "03")
			r.spawn = 27127
		case 19:
			r.step(20, "04")
		case 20, 21:
			r.page = "04"
		}
	case 30665:
		switch {
		case c >= 19 && c <= 21:
			r.page = "01"
			if e.choice == "02" {
				r.step(22, "02", -2816, -2817, -2818, -2819, 2811)
			}
		case c == 22 || c == 23:
			r.page = "04"
		default:
			r.page = "03"
		}
	}
}
func (r *trialResult) hunt(e trialEvent, b map[int32]int32) {
	c := r.stage
	if e.quest == 226 {
		switch e.npc {
		case 27134:
			if c == 1 || c == 2 {
				r.stage = 3
			}
		case 27123:
			if c == 10 || c == 11 {
				r.step(12, "", 2816)
			}
		case 27124:
			if c == 13 || c == 14 {
				r.step(15, "", 2817)
			}
		case 27125:
			if c == 15 || c == 16 {
				r.step(17, "", 2818)
			}
		case 27127:
			if c == 17 || c == 18 {
				r.step(19, "", 2819)
			}
		}
		return
	}
	switch c {
	case 2:
		switch e.npc {
		case 20013, 20019:
			if b[2747] == 0 && e.roll < 33 {
				r.spawn = 27121
			}
		case 20036, 20044:
			if b[2746] == 0 && e.roll < 33 {
				r.spawn = 27120
			}
		case 27121:
			if b[2747] == 0 {
				r.delta[2747] = 1
				if b[2746] > 0 {
					r.stage = 3
				}
			}
		case 27120:
			if b[2746] == 0 {
				r.delta[2746] = 1
				if b[2747] > 0 {
					r.stage = 3
				}
			}
		}
	case 6:
		var item int32
		switch e.npc {
		case 20157, 20230, 20232, 20234:
			item = 2751
		case 20082, 20084, 20086, 20087, 20088:
			item = 2750
		case 20550:
			item = 2749
		default:
			return
		}
		if b[item+3] > 0 {
			return
		}
		r.delta[item] = 1
		if b[item] == 9 {
			r.delta[item] = -9
			r.delta[item+3] = 1
			if b[2752]+b[2753]+b[2754] == 2 {
				r.stage = 7
			}
		}
	case 14:
		if e.npc == 20553 && e.roll < 50 {
			r.delta[2756] = 1
			if b[2756] == 9 {
				r.stage = 15
			}
		}
	case 19:
		if e.npc == 20213 {
			r.delta[2761] = 1
			if b[2761] == 9 {
				r.stage = 20
			}
		}
	}
}
