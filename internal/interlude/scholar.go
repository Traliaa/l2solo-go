package interlude

// Trial of the Scholar (214). The server supplies a boolean draw for
// Sylvain/Jurek, a percentile for Grandis and no draw for Casian.
type scholarEvent struct {
	npc        int32
	choice     string
	kill, coin bool
	percentile int
}

func (e scholarEvent) resolve(stage, class, level int32, paid bool, b map[int32]int32) trialResult {
	r := trialResult{stage: stage, delta: map[int32]int32{}}
	if stage < 0 || (class != 11 && class != 26 && class != 39) {
		return r
	}
	if e.kill {
		if e.choice != "" {
			return r
		}
		switch stage {
		case 11:
			if e.npc == 20580 && e.coin && b[2687] < 5 {
				r.delta[2687] = 1
				if b[2687] == 4 {
					r.stage++
				}
			}
		case 16:
			if e.coin {
				switch e.npc {
				case 20068:
					r.collectScholar(b, 2695, 2695, 5, 5, 2)
				case 20269:
					r.collectScholar(b, 2696, 2695, 5, 5, 2)
				case 20235, 20279:
					r.collectScholar(b, 2697, 2695, 5, 5, 2)
				}
			}
		case 26, 27:
			if e.npc == 20554 && b[2705] > 0 && b[2708] == 0 && e.percentile >= 0 && e.percentile < 30 {
				r.delta[2708] = 1
			}
		case 28:
			switch e.npc {
			case 20201:
				r.collectScholar(b, 2716, 2716, 10, 12, 5, 5)
			case 20158:
				r.collectScholar(b, 2717, 2716, 10, 12, 5, 5)
			case 20552:
				r.collectScholar(b, 2718, 2716, 10, 12, 5, 5)
			case 20567:
				r.collectScholar(b, 2719, 2716, 10, 12, 5, 5)
			}
		}
		return r
	}
	// A plain talk and a click on a particular page are different events.
	trade := func(npc int32, choice, page string, next int32, items ...int32) {
		if e.npc != npc || e.choice != choice {
			return
		}
		for _, v := range items {
			if v < 0 && b[-v] < 1 || v > 0 && b[v] != 0 {
				return
			}
		}
		r.step(next, page, items...)
	}
	switch stage {
	case 0:
		if level >= 35 {
			trade(30461, "04", "04", 1, 2675)
			if r.stage == 1 && !paid {
				r.page = "04a"
				r.delta[7562] = 168
			}
		}
	case 1:
		trade(30070, "02", "02", 2, 2689, 2692)
	case 2:
		trade(30608, "02", "02", 3, -2692, 2679)
	case 3:
		trade(30071, "", "01", 4, -2679, 2681)
	case 4:
		trade(30608, "", "04", 5, -2681, 2680)
	case 5:
		trade(30609, "05", "05", 6, -2680, 2683)
	case 6:
		trade(30608, "08", "08", 7, -2683, 2682)
	case 7:
		trade(30609, "09", "09", 8, -2682, 2684)
	case 8:
		trade(30608, "", "10", 9, -2684, 2685)
	case 9:
		trade(30071, "04", "04", 10, -2685, 2686)
	case 10:
		trade(30608, "", "12", 11)
	case 12:
		if b[2687] == 5 {
			trade(30608, "14", "14", 13, -2686, 2688)
			if r.stage == 13 {
				r.delta[2687] = -5
			}
		}
	case 13:
		trade(30070, "", "04", 14, -2688, -2689, 2693)
	case 14:
		trade(30461, "", "06", 15, -2675, -2693, 2676)
	case 15:
		trade(30115, "03", "03", 16, 2690, 2694)
	case 17:
		if b[2695] == 5 && b[2696] == 5 && b[2697] == 2 {
			trade(30115, "", "05", 18, -2690, -2694, 2698)
			if r.stage == 18 {
				r.delta[2695], r.delta[2696], r.delta[2697] = -5, -5, -2
			}
		}
	case 18:
		if b[2678] > 0 {
			if level >= 36 {
				trade(30461, "", "12", 19, -2678, -2676, -2698, 2677)
			}
		} else if level < 36 {
			trade(30461, "09", "10", 18, 2678)
		} else {
			trade(30461, "09", "09", 19, -2676, -2698, 2677)
		}
	case 19:
		trade(30610, "10", "10", 20, 2699, 2691)
	case 20:
		trade(30111, "05", "05", 21, -2699, 2700)
	case 21:
		trade(30609, "14", "14", 22, -2700, 2701)
	case 22:
		trade(30111, "09", "09", 23, -2701, 2703, 2702)
	case 23:
		trade(30230, "02", "02", 24, -2702, 2704)
	case 24:
		trade(30316, "02", "02", 25, -2704, 2706, 2713)
	case 25:
		trade(30611, "04", "04", 26, -2713, 2705)
	case 26, 27:
		if b[2705] == 0 {
			return r
		}
		switch e.npc {
		case 30103:
			if b[2707] == 0 && b[2710] == 0 {
				if b[2714] > 0 {
					trade(30103, "", "06", stage, -2714, 2707)
				} else {
					trade(30103, "04", "04", stage, 2710)
				}
			}
		case 30608:
			trade(30608, "", "18", stage, -2710, 2714)
		case 30458:
			trade(30458, "", "01", stage, 2711)
		case 30612:
			if b[2711] > 0 {
				if b[2706] > 0 && b[2707] > 0 && b[2708] > 0 {
					trade(30612, "04", "04", 28, 2715)
				} else if stage == 26 {
					trade(30612, "", "01", 27)
				}
			}
		}
	case 29:
		if b[2716] == 10 && b[2717] == 12 && b[2718] == 5 && b[2719] == 5 {
			trade(30612, "07", "07", 30, -2715, -2711, 2709)
			if r.stage == 30 {
				r.delta[2716], r.delta[2717], r.delta[2718], r.delta[2719] = -10, -12, -5, -5
			}
		}
	case 30:
		trade(30610, "14", "14", 31, -2691, -2703, -2706, -2707, -2708, -2709, -2705, 2720)
	case 31:
		trade(30461, "", "14", -1, -2677, -2720, 2674)
		if r.stage < 0 {
			r.xp, r.sp = 80265, 30000
		}
	}
	return r
}

func (r *trialResult) collectScholar(b map[int32]int32, id, first int32, limits ...int32) {
	if b[id] >= limits[id-first] {
		return
	}
	r.delta[id] = 1
	for i, n := range limits {
		key := first + int32(i)
		if b[key]+r.delta[key] != n {
			return
		}
	}
	r.stage++
}
