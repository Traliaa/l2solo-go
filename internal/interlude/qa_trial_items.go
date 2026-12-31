package interlude

// Q221 and Q231 keep several independent errands in condition 1. Count
// the furthest item in each chain once, even if a previous item remains.
func qaSmithAssignments(quest int32, count func(int32) int32) qaGoal {
	var g qaGoal
	rank := func(ids ...int32) int32 {
		for i := len(ids) - 1; i >= 0; i-- {
			if count(ids[i]) > 0 {
				return int32(i + 1)
			}
		}
		return 0
	}
	switch quest {
	case 221:
		// Lockirin exchanges all five receipts for the account book.
		// Never infer a visit from a missing notice, spent adena or skins.
		if count(3241) > 0 {
			g.completed = 6
		} else if count(3246) > 0 {
			g.accepted++
			for i, item := range [...]int32{3252, 3253, 3263, 3257, 3256} {
				if count(3258+int32(i)) > 0 {
					g.completed++
					continue
				}
				g.accepted += rank(item)
				if item == 3253 {
					g.accepted += rank(3255, 3254)
				}
			}
		}
		g.completed += rank(3242) + rank(3244)
		if count(3244) == 0 {
			g.accepted += rank(3428)
		}
		g.completed += rank(3267, 3243)
		if count(3267) == 0 && count(3243) == 0 && count(3264) > 0 {
			g.target = 3264
			g.collected = min(20, count(3265)) + min(10, count(3266))
		}
	case 231:
		g.completed = rank(2864) + rank(2866) + rank(2874, 2865)
		if count(2864) == 0 {
			g.accepted += rank(2869, 2870, 2868)
		}
		if count(2866) == 0 {
			g.accepted += rank(2871, 2916, 2872)
		}
		if count(2874) == 0 && count(2865) == 0 {
			g.accepted += rank(2873, 2875)
			if count(2875) > 0 {
				g.target = 2875
				g.collected = min(10, count(2876)) + min(10, count(2877)) + min(10, count(2878))
			}
		}
	}
	return g
}

// CT0 0.1.27 onKill/onTalk/onEvent objectives for the non-dwarf QA
// routes. Count only the current stage. A receipt takes precedence over
// the consumed stacks, including parallel assignments within a stage.
func qaTrialItems(quest, stage int32, count func(int32) int32) qaGoal {
	var g qaGoal
	add := func(limit int32, ids ...int32) {
		for _, id := range ids {
			g.collected += min(limit, max(0, count(id)))
		}
	}
	done := func(id int32) bool {
		if count(id) <= 0 {
			return false
		}
		g.completed++
		return true
	}
	switch quest {
	case 211:
		// All required drops change the stage immediately. 2632 is optional.
		return g
	case 212:
		switch stage {
		case 5:
			add(10, 2638)
		case 11:
			add(20, 2641)
		case 14:
			add(1, 2643, 2644, 2645)
		}
	case 217:
		switch stage {
		case 2:
			add(1, 2746, 2747)
		case 6:
			for item := int32(2749); item <= 2751; item++ {
				if !done(item + 3) {
					add(10, item)
				}
			}
		case 14:
			add(10, 2756)
		case 19:
			add(10, 2761)
		}
	case 218:
		switch stage {
		case 4:
			add(10, 3161)
			add(20, 3162, 3163)
		case 9:
			add(20, 3164, 3165)
		case 15:
			add(1, 3166, 3167, 3168, 3169, 3170, 3171)
		}
	case 219:
		switch stage {
		case 6:
			add(10, 3178, 3179, 3180, 3181, 3182)
		case 17:
			if !done(3198) && count(3193) > 0 {
				add(10, 3194, 3195, 3196, 3197)
			}
			if !done(3201) && count(3199) > 0 {
				add(1, 3200)
			}
		}
	case 220:
		switch stage {
		case 1:
			add(10, 3205, 3206, 3207)
		case 4:
			// Five tribal commissions can be taken in any order. Keep the
			// collected trophies after the final kill removes the assignment.
			for _, v := range [...]struct{ letter, order, proof, first, limit int32 }{
				{3228, 3223, 3211, 3221, 1}, {3229, 3225, 3212, 3224, 4}, {3230, 3233, 3213, 3234, 30},
				{3231, 3227, 3214, 3226, 2}, {3232, 0, 3215, 0, 0},
			} {
				if done(v.proof) {
					continue
				}
				if v.order == 0 {
					g.accepted += min(1, max(0, count(v.letter)))
					continue
				}
				n := min(v.limit, max(0, count(v.first)))
				full := n == v.limit
				if v.first == 3221 {
					n += min(1, max(0, count(3222)))
					full = n == 2
				}
				// Only the 3233 order stays in the bag until hand-in.
				if count(v.order) > 0 || full && v.order != 3233 {
					g.accepted += 2
					g.collected += n
				} else if count(v.letter) > 0 {
					g.accepted++
				}
			}
		case 6:
			add(20, 3218, 3219)
		}
	case 223:
		switch stage {
		case 2:
			add(100, 3290)
		case 6:
			add(30, 3287, 3288, 3289)
		case 10:
			add(100, 3291)
		case 12:
			// compile_trials.py corrects Java's Leto branch to award 3292.
			add(100, 3292)
		}
	case 226:
		if stage == 8 {
			add(1, 2813)
		}
	case 229:
		switch stage {
		case 2:
			if !done(3317) && count(3310) > 0 {
				add(20, 3311, 3312, 3313)
			}
			done(3318)
			if !done(3319) {
				add(1, 3314)
			}
			switch {
			case count(3322) > 0:
				g.accepted = 5
			case count(3321) > 0:
				g.accepted = 4
			case count(3320) > 0:
				g.accepted = 3
			case count(3316) > 0:
				g.accepted = 2
			case count(3315) > 0:
				g.accepted = 1
			}
		case 6:
			done(3332)
			switch {
			case done(3029):
				return g
			case count(3330) > 0:
				g.accepted = 3
			case count(3328) > 0:
				g.accepted = 2
				add(20, 3329)
			case count(3327) > 0:
				g.accepted = 1
			}
		}
	}
	return g
}
