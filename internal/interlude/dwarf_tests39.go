// Adapted from CT0 Test of the Searcher and Test of the Maestro. See NOTICE.
package interlude

func (x *dwarfStep) searcher() {
	k, n, h, c := x.stage, x.n, x.has, x.count
	switch x.action {
	case "30690-05.htm":
		if k == 0 && x.level >= 39 {
			x.start("05a", 82)
			x.swap(2784)
		}
	case "30291-07.htm":
		if k == 7 {
			x.stage = 8
			x.swap(-2790, -2791, 2793, 2794, 2792)
		}
	case "30420-01a.htm":
		if k == 9 {
			x.stage = 10
			x.swap(-2795, 2796)
		}
	case "30730-01d.htm":
		if k == 13 {
			x.stage = 14
			x.swap(-2799, 2800)
		}
	case "30627-01a.htm":
		if k == 16 {
			x.stage = 17
			x.swap(2806)
		}
		if x.stage == 17 {
			x.spawn = 30628
		}
	case "30628-01a.htm":
		if k == 17 && h(2806) {
			x.stage = 18
			x.swap(-2806)
			x.delta[2807] = 20
		} else {
			x.page = "02"
		}
	case "kill":
		switch {
		case n == 20781 && k == 3:
			x.swap(2787)
			if c(2787) >= 10 {
				x.stage = 4
			}
		case n == 27093 && k == 5:
			x.stage = 6
			x.swap(2789, 2791)
		case n == 20555 && k == 10:
			x.swap(2797)
			if c(2797) >= 10 {
				x.stage = 11
			}
		case k == 14 && (n == 20551 || n == 20144):
			piece := int32(2801)
			if n == 20144 {
				piece++
			}
			if !h(piece+2) && x.roll(2) == 0 {
				x.swap(piece)
				if c(piece) >= 4 {
					x.clear(piece)
					x.swap(piece + 2)
					if h(2803, 2804) {
						x.stage = 15
					}
				}
			}
		}
	case "talk":
		switch n {
		case 30690:
			switch k {
			case 0:
				x.page = "04"
				if x.level < 39 {
					x.page = "02"
				}
			case 1:
				x.page = "06"
			case 19:
				if h(2808) {
					x.finish(2809, 37831, 18750)
					x.page = "08"
				}
			default:
				x.page = "07"
			}
		case 30291:
			switch {
			case k == 1:
				x.page = "01"
				x.stage = 2
				x.swap(-2784, 2785)
			case k == 2:
				x.page = "02"
			case k < 7:
				x.page = "03"
			case k == 7:
				x.page = "04"
			case k < 13:
				x.page = "08"
			case k < 16:
				x.page = "09"
			case k < 18:
				x.page = "10"
			case k == 18:
				if c(2807) == 20 {
					x.page = "11"
					x.stage = 19
					x.swap(-2794, -2805, 2808)
					x.clear(2807)
				}
			case k == 19:
				x.page = "12"
			}
		case 30728:
			switch k {
			case 2:
				x.page = "01"
				x.stage = 3
				x.swap(-2785, 2786)
			case 3:
				x.page = "02"
			case 4:
				if c(2787) == 10 {
					x.page = "03"
					x.stage = 5
					x.clear(2787)
					x.swap(-2786, 2788)
				}
			case 5:
				x.page = "04"
			case 6:
				x.page = "05"
				x.stage = 7
				x.swap(-2789, -2788, 2790)
			case 7:
				x.page = "06"
			default:
				if k > 7 {
					x.page = "07"
				}
			}
		case 30729:
			switch {
			case k == 8:
				x.page = "01"
				x.stage = 9
				x.swap(-2793, 2795)
			case k >= 9 && k < 12:
				x.page = "02"
			case k == 12:
				x.page = "03"
				x.stage = 13
				x.swap(-2798, 2799)
				x.clear(2795)
			case k == 13:
				x.page = "04"
			case k > 13:
				x.page = "05"
			}
		case 30420:
			switch k {
			case 9:
				x.page = "01"
			case 10:
				x.page = "02"
			case 11:
				if c(2797) == 10 {
					x.page = "03"
					x.stage = 12
					x.clear(2797)
					x.swap(-2796, 2798)
				}
			default:
				if k > 11 {
					x.page = "04"
				}
			}
		case 30730:
			switch k {
			case 13:
				x.page = "01"
			case 14:
				x.page = "02"
			case 15:
				x.page = "03"
				x.stage = 16
				x.swap(-2792, -2804, -2800, -2803, 2805)
			default:
				if k > 15 {
					x.page = "04"
				}
			}
		case 30627:
			if k == 16 || k == 17 {
				x.page = "01"
			}
		case 30628:
			if k == 17 {
				x.page = "01"
			}
		}
	}
}

func (x *dwarfStep) maestroTest() {
	n, h, c := x.n, x.has, x.count
	switch x.action {
	case "30531-04.htm":
		if x.stage == 0 && x.level >= 39 {
			x.start("04a", 23)
		}
	case "30533-02.htm":
		if x.stage == 1 {
			x.stage = 101
		}
	case "30671-02.htm":
		if x.stage == 101 && !h(2869) {
			x.swap(2869)
		}
	case "TELEPORT":
		if h(2871) {
			x.swap(-2871, 2916)
			x.teleport = true
		}
	case "30673-04.htm":
		if h(2875) && c(2876) == 10 && c(2877) == 10 && c(2878) == 10 {
			x.clear(2875, 2876, 2877, 2878)
			x.swap(2874)
		}
	case "kill":
		if dwarfCond(231, x.stage) != 1 {
			return
		}
		if n == 27133 && h(2869) && !h(2870) {
			x.swap(2870)
		}
		if id := map[int32]int32{20225: 2878, 20229: 2876, 20233: 2877}[n]; id != 0 && h(2875) && c(id) < 10 {
			x.swap(id)
		}
	case "talk":
		switch n {
		case 30531:
			switch {
			case x.stage == 0:
				x.page = "03"
				if x.level < 39 {
					x.page = "02"
				}
			case x.stage == 2 && h(2864, 2865, 2866):
				x.page = "06"
				x.finish(2867, 46000, 5900)
			default:
				x.page = "05"
			}
		case 30532, 30534, 30672:
			x.page = "01"
		case 30533:
			switch {
			case h(2864):
				x.page = "05"
			case h(2868):
				x.page = "04"
				x.swap(-2868, 2864)
			case x.stage == 101:
				x.page = "03"
			default:
				x.page = "01"
			}
		case 30671:
			switch {
			case h(2864) || h(2868):
				x.page = "05"
			case h(2870, 2869):
				x.page = "04"
				x.swap(-2870, -2869, 2868)
			case h(2869):
				x.page = "03"
			case x.stage == 101:
				x.page = "01"
			}
		case 30536:
			switch {
			case h(2866):
				x.page = "04"
			case h(2872):
				x.page = "03"
				x.clear(2872)
				x.swap(2866)
			case h(2871) || h(2916):
				x.page = "02"
			default:
				x.page = "01"
				x.swap(2871)
			}
		case 30556:
			switch {
			case h(2871):
				x.page = "01"
			case h(2916):
				x.page = "06"
				x.swap(-2916)
				x.delta[2872] = 5
			case h(2872) || h(2866):
				x.page = "07"
			}
		case 30535:
			switch {
			case h(2865):
				x.page = "04"
			case h(2874):
				x.page = "03"
				x.swap(-2874, 2865)
			case h(2873) || h(2875):
				x.page = "02"
			default:
				x.page = "01"
				x.swap(2873)
			}
		case 30673:
			switch {
			case h(2873):
				x.page = "01"
				x.swap(-2873, 2875)
			case h(2875) && c(2876) == 10 && c(2877) == 10 && c(2878) == 10:
				x.page = "03"
			case h(2875):
				x.page = "02"
			case h(2874) || h(2865):
				x.page = "05"
			}
		}
	}
	if x.stage > 0 && h(2864, 2865, 2866) {
		x.stage = 2
	}
}
