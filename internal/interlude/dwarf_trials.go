// Adapted from CT0 Q00216 and Q00221. See NOTICE.
package interlude

func (x *dwarfStep) guild() {
	h, c, n := x.has, x.count, x.n
	switch x.action {
	case "30103-06.htm":
		if x.stage == 0 && x.level >= 35 && c(57) >= 2000 {
			x.start("06d", 85)
			x.delta[57] = -2000
			x.swap(3120)
		} else {
			x.page = "05a"
		}
	case "30103-06c.htm", "30103-07c.htm":
		if x.stage == 1 || x.stage == 2 {
			x.stage = 3
		}
	case "30103-09a.htm", "30103-09b.htm":
		if x.stage == 6 && c(3139) == 7 && h(3122) {
			x.finish(3119, 80993, 12250)
		}
	case "30283-03.htm":
		if x.stage == 4 {
			x.stage = 5
			x.swap(-3121, -3120, 3122, 3123, 3124, 3024)
		}
	case "30210-04.htm":
		x.swap(-3123, 3125, 3126)
	case "30688-02.htm":
		x.swap(-3126, 3127)
	case "30210-10.htm":
		if x.stage == 5 && h(3125) && !h(3126) && !h(3127) && !h(3129) {
			x.swap(3129)
		}
	case "30298-04.htm":
		if x.stage != 5 || x.level < 36 || !h(3124) {
			return
		}
		x.swap(-3124, 3135)
		if x.class == 56 {
			x.page = "05"
			x.swap(3025)
		}
	case "kill":
		switch n {
		case 20154, 20155, 20156:
			if x.stage == 3 {
				x.stage = 4
				x.swap(3121)
			}
		case 20269, 20270, 20271:
			if h(3127) && c(3128) < 30 {
				x.swap(3128)
			}
		case 20200, 20201, 20083, 20202, 20168:
			id := map[int32]int32{20200: 3130, 20201: 3130, 20083: 3131, 20202: 3132, 20168: 3133}[n]
			if h(3129) && c(id) < 70 {
				// Norman checks the count before granting the entire batch.
				x.delta[id] = [...]int32{5, 7, 7, 10}[id-3130]
			}
		case 20079, 20080:
			if x.class == 56 && x.roll(2) == 0 {
				x.swap(3137)
			}
			amount := int32(5)
			if x.class == 54 && x.spoiled {
				amount = 10
			}
			if c(3136) < 70 {
				x.delta[3136] = min(amount, 70-c(3136))
			}
		}
	case "talk":
		switch n {
		case 30103:
			x.page = []string{"03", "06c", "07", "07", "07", "08", "08"}[x.stage]
			if x.stage == 0 && x.level < 35 {
				x.page = "02"
			} else if x.stage == 6 && c(3139) == 7 {
				x.page = "09"
			}
		case 30283:
			switch {
			case x.stage < 4:
				x.page = "01"
				if x.stage == 1 {
					x.stage = 2
				}
			case x.stage == 4:
				x.page = "02"
			default:
				x.page = "04"
			}
		case 30210:
			if x.stage != 5 {
				return
			}
			switch {
			case h(3123):
				x.page = "01"
			case h(3126):
				x.page = "05"
			case h(3127):
				x.page = "06"
			case c(3128) == 30:
				x.page = "07"
				x.clear(3128)
			case h(3129):
				x.page = "11"
				if c(3130) == 70 && c(3131) == 70 && c(3132) == 70 && c(3133) == 70 {
					x.page = "12"
					x.clear(3125, 3129, 3130, 3131, 3132, 3133)
					x.delta[3134] = 7
					if c(3138) == 7 {
						x.stage = 6
					}
				}
			case h(3125):
				x.page = "07"
			}
		case 30688:
			if x.stage != 5 {
				return
			}
			switch {
			case h(3126):
				x.page = "01"
			case h(3127) && c(3128) == 30:
				x.page = "04"
				x.swap(-3127)
			case h(3127):
				x.page = "03"
			default:
				x.page = "05"
			}
		case 30298:
			if x.stage != 5 {
				return
			}
			switch {
			case h(3124):
				x.page = "02"
				if x.level < 36 {
					x.page = "01"
				}
			case h(3135) && c(3136) < 70:
				x.page = "06"
			case h(3135):
				x.page = "07"
				x.clear(3135, 3136)
				x.delta[3138] = 7
				if c(3134) == 7 {
					x.stage = 6
				}
			case h(3138):
				x.page = "08"
			}
		}
	}
}

func (x *dwarfStep) prosperity() {
	h, c, n, k := x.has, x.count, x.n, x.stage
	switch x.action {
	case "30104-04.htm":
		if k == 0 && x.level >= 37 {
			x.start("04e", 50)
			x.swap(3239)
		}
	case "30104-07.htm":
		if k == 2 && h(3239, 3241, 3242, 3243, 3244) {
			x.clear(3239, 3241, 3242, 3243, 3244)
			if x.level < 38 {
				x.stage = 3
				x.swap(3268)
			} else {
				x.page = "08"
				x.stage = 4
				x.swap(3269, 3240)
			}
		}
	case "30531-02.htm":
		if h(3246) {
			x.page = "04"
		}
	case "30531-03.htm":
		if !h(3246) && !h(3241) {
			x.swap(3246, 3247, 3248, 3249, 3250, 3251)
		}
	case "30534-03a.htm":
		if c(57) >= 5000 && h(3263) {
			x.page = "03b"
			x.delta[57] = -5000
			x.swap(-3263, 3260)
		}
	case "30005-04.htm":
		if !h(3428) {
			x.swap(3428)
		}
	case "30466-03.htm":
		if !h(3264) {
			x.swap(3264)
		}
	case "30555-02.htm":
		if !h(3263) {
			x.swap(3263)
		}
	case "30368-03.htm":
		x.swap(-3428, 3244)
	case "30597-02.htm":
		if !h(3242) {
			x.swap(3242)
		}
	case "30620-03.htm":
		x.swap(-3267, 3243)
	case "30621-04.htm":
		if k == 4 {
			x.stage = 5
			x.swap(3270)
		}
	case "30622-02.htm":
		if k == 5 {
			x.stage = 6
			x.swap(-3270, 3271)
		}
	case "30622-04.htm":
		if k == 8 && h(3030, 3272) {
			x.stage = 9
			x.swap(-3030, -3272, 3245)
			// CT0 also takes up to one recipe's supplies. Normally the
			// scroll and materials have already been spent making the key.
			for _, v := range []craftItem{{3023, 1}, {3273, 20}, {3274, 10}, {3275, 10}} {
				if amount := min(c(v.ID), v.Count); amount > 0 {
					x.delta[v.ID] -= amount
				}
			}
		}
	case "kill":
		if h(3264) {
			chance := map[int32]int{20223: 3, 20154: 6, 20155: 8, 20156: 10}[n]
			if chance > 0 && c(3265) < 20 && x.roll(10) < chance {
				x.swap(3265)
			}
			if n == 20228 && c(3266) < 10 {
				x.swap(3266)
			}
		}
		if k == 7 {
			chance := map[int32]int{20157: 2, 20230: 3, 20232: 5, 20234: 6, 20231: 2, 20233: 2}[n]
			id, limit := int32(3273), int32(20)
			switch n {
			case 20231:
				id, limit = 3274, 10
			case 20233:
				id, limit = 3275, 10
			}
			if chance > 0 && c(id) < limit && x.roll(10) < chance {
				x.swap(id)
				if c(3273) == 20 && c(3274) == 10 && c(3275) == 10 {
					x.stage = 8
				}
			}
		}
	case "talk":
		switch n {
		case 30104:
			x.page = []string{"03", "05", "06", "09", "11", "11", "11", "12", "12", "13"}[k]
			if k == 0 && x.level < 37 {
				x.page = "02"
			}
			if k == 3 && x.level >= 38 {
				x.page = "10"
				x.stage = 4
				x.swap(-3268, 3269, 3240)
			}
			if k == 9 && h(3245, 3240) {
				x.finish(3238, 12969, 1000)
			}
		case 30531:
			switch {
			case k >= 4:
				x.page = "07"
			case h(3246, 3258, 3259, 3260, 3261, 3262):
				x.page = "05"
				x.clear(3246, 3258, 3259, 3260, 3261, 3262)
				x.swap(3241)
			case h(3246):
				x.page = "04"
			case h(3241):
				x.page = "06"
			case k == 1:
				x.page = "01"
			}
		case 30532, 30533, 30534, 30535, 30536:
			if k != 1 || !h(3246) {
				return
			}
			letter, receipt := 3247+n-30532, 3258+n-30532
			item := [...]int32{3252, 3253, 3263, 3257, 3256}[n-30532]
			switch {
			case h(letter):
				x.page = "01"
				x.swap(-letter)
			case h(receipt):
				x.page = "04"
			case h(item) && (n != 30533 || h(3254)):
				x.page = "03"
				if n != 30534 {
					x.swap(-item, receipt)
					if n == 30533 {
						x.swap(-3254)
					}
				}
			default:
				x.page = "02"
			}
		case 30517, 30519, 30553, 30555, 30554, 30556:
			if k != 1 || !h(3246) {
				return
			}
			letter := map[int32]int32{30517: 3247, 30519: 3248, 30553: 3248, 30555: 3249, 30554: 3250, 30556: 3251}[n]
			item := map[int32]int32{30517: 3252, 30519: 3253, 30553: 3255, 30555: 3263, 30554: 3257, 30556: 3256}[n]
			switch {
			case n == 30553 && h(3255) && c(1867) >= 100:
				x.page = "03"
				x.delta[1867] = -100
				x.swap(-3255, 3254)
			case n == 30553 && h(3254):
				x.page = "04"
			case h(item):
				x.page = "02"
				if n == 30555 {
					x.page = "03"
				}
			case !h(letter) && !h(letter+11):
				x.page = "01"
				if n != 30555 {
					x.swap(item)
				}
			}
		case 30597:
			if k >= 4 {
				x.page = "04"
			} else if h(3242) {
				x.page = "03"
			} else if k <= 2 {
				x.page = "01"
			}
		case 30005:
			if k >= 4 {
				x.page = "07"
			} else if h(3244) {
				x.page = "06"
			} else if h(3428) {
				x.page = "05"
			} else if k <= 2 {
				x.page = "01"
			}
		case 30368:
			if k >= 4 {
				x.page = "05"
			} else if h(3428) {
				x.page = "01"
			} else if h(3244) {
				x.page = "04"
			}
		case 30466:
			switch {
			case k >= 4:
				x.page = "08"
			case h(3243):
				x.page = "07"
			case h(3267):
				x.page = "06"
			case h(3264) && c(3265) == 20 && c(3266) == 10:
				x.page = "05"
				x.clear(3264, 3265, 3266)
				x.swap(3267)
			case h(3264):
				x.page = "04"
			case k <= 2:
				x.page = "01"
			}
		case 30620:
			if k >= 4 {
				x.page = "05"
			} else if h(3243) {
				x.page = "04"
			} else if h(3267) {
				x.page = "01"
			}
		case 30621:
			switch k {
			case 4:
				x.page = "01"
				x.clear(3269)
			case 5:
				x.page = "05"
			case 6:
				x.page = "06"
				x.stage = 7
				x.swap(-3271, 3272, 3023)
			case 7, 8:
				x.page = "07"
				if h(3030) {
					x.page = "08"
				}
			case 9:
				x.page = "09"
			}
		case 30622:
			x.page = "05"
			if k == 5 {
				x.page = "01"
			} else if k == 8 && h(3030) {
				x.page = "03"
			}
		}
	}
	if x.stage == 1 && h(3241, 3242, 3243, 3244) {
		x.stage = 2
	}
}
