// Adapted from CT0 ed70be1 Q00503_PursuitOfClanAmbition. See NOTICE.
package interlude

func (x *dwarfStep) ambition() {
	p := x.proof
	v := &p.vars
	if x.action == "abort" {
		x.stage = 0
		if p.chief() {
			p.closingRun = v.Run
			*v = trialVars{}
			p.closeClan = true
		}
		return
	}
	if x.stage == 0 {
		switch {
		case x.n != 30760:
			return
		case p.leader == 0:
			x.page = "30760-01.htm"
		case !p.chief():
			x.page = "30760-04t.htm"
		case x.has(3870):
			x.page = "30760-03.htm"
		case p.rank != 4:
			x.page = "30760-02.htm"
		case x.action == "30760-08.htm":
			x.stage = 1
			x.swap(3866)
			x.page = x.action
			*v = trialVars{Phase: 1, Run: p.now.UnixNano()}
		case x.action == "talk":
			x.page = "30760-04.htm"
		default:
			x.page = x.action
		}
		return
	}
	if x.stage < 0 || p.rank != 4 {
		return
	}
	if !p.chief() {
		if p.online && p.member.Leader == p.leader && p.member.Run == v.Run && x.action == "talk" {
			x.page = memberAmbition(x.n, v.Phase)
		}
		return
	}
	if x.stage != v.Phase {
		return
	}
	defer func() { v.Phase = x.stage }()
	if x.action != "talk" {
		x.page = x.action
		switch x.action {
		case "30645-03.htm":
			if x.n == 30645 && x.stage == 1 && (x.has(3866) || x.has(3869)) {
				x.clear(3866)
				x.stage = 2
				p.shareClan = true
				v.Kurt = 0
			}
		case "30761-02.htm":
			if x.n == 30761 && x.stage == 2 && v.Fritz == 0 {
				v.Fritz = 1
				x.delta[3840] = 3
				p.wyrms = true
			}
		case "30762-02.htm":
			if x.n == 30762 && x.stage == 2 && v.Lutz == 0 {
				v.Lutz = 1
				x.delta[3840] = 3
				x.delta[3839] = 4
				p.wyrms = true
			}
		case "30763-02.htm":
			if x.n == 30763 && x.stage == 2 && v.Kurt == 0 {
				v.Kurt = 1
				x.delta[3839] = 6
				x.swap(3843)
			}
		case "30512-03.htm":
			if x.n == 30512 && v.Kurt == 1 && x.count(3843) == 1 {
				x.swap(-3843, 3871)
				v.Kurt = 2
			}
		case "30760-12.htm":
			if x.n == 30760 && x.stage == 3 {
				x.stage = 4
				x.swap(3867)
			}
		case "30764-03.htm", "30764-05.htm":
			if x.n == 30764 && x.stage == 4 && x.has(3867) {
				x.stage = 5
				x.clear(3867)
			}
		case "30764-06.htm":
			if x.n == 30764 && x.stage == 5 && x.has(3871) {
				x.clear(3871)
				x.swap(3838)
			}
		case "30760-16.htm":
			if x.n == 30760 && x.stage == 6 {
				x.stage = 7
				x.swap(3868)
			}
		case "30868-04.htm":
			if x.n == 30868 && x.stage == 7 && x.has(3868) {
				x.clear(3868)
				x.stage = 8
			}
		case "30766-04.htm":
			if x.n == 30766 && x.stage == 8 {
				x.stage = 9
				p.sisters = true
			}
		case "30868-06a.htm":
			if x.n == 30868 && x.stage == 9 {
				x.stage = 10
			}
		case "Open":
			x.page = ""
			if x.n == 30765 && x.stage == 10 {
				if x.count(3847) < 6 {
					x.page = "30765-03a.htm"
					return
				}
				x.delta[3847] = -6
				x.swap(3869)
				x.stage = 11
				x.page = "30765-03.htm"
			}
		case "30868-10.htm":
			if x.n == 30868 && x.stage == 11 {
				x.stage = 12
			}
		case "30760-22.htm":
			if x.n == 30760 && (x.stage == 11 || x.stage == 12) && x.has(3869) {
				// Refusal returns the same party to Martien. His second
				// collection needs fresh one-time corpse rewards.
				v.Fritz, v.Kurt, v.Lutz = 0, 0, 0
				x.stage = 1
			}
		case "30760-20.htm", "30760-23.htm":
			if x.n == 30760 && (x.stage == 11 || x.stage == 12) && x.has(3869) && !x.has(3870) {
				x.clear(3869)
				x.finish(3870, 0, 250000)
				p.closingRun = v.Run
				p.closeClan = true
			}
		}
		return
	}
	var page int32
	switch x.n {
	case 30760:
		switch x.stage {
		case 1, 2, 3, 4, 5, 6, 7:
			page = []int32{0, 9, 10, 11, 13, 14, 15, 17}[x.stage]
		case 12:
			page = 19
		case 13:
			page = 24
		default:
			page = 18
			if x.has(3869) {
				page = 19
			}
		}
	case 30645:
		switch x.stage {
		case 1:
			page = 2
		case 2:
			page = 4
			if x.count(3839) >= 10 && x.count(3840) >= 10 && x.count(3841) >= 10 && x.count(3842) >= 10 {
				x.clear(3839, 3840, 3841, 3842)
				page = 5
				x.stage = 3
			}
		case 3:
			page = 7
		default:
			page = 8
		}
	case 30761, 30762, 30763:
		if x.stage == 2 {
			page = 1
			if (x.n == 30761 && v.Fritz == 1) || (x.n == 30762 && v.Lutz == 1) || (x.n == 30763 && v.Kurt != 0) {
				page = 3
			}
		}
	case 30512:
		if x.count(3843) == 1 {
			page = 1
			if v.Kurt == 1 {
				page = 2
			}
		} else {
			page = 4
		}
	case 30764:
		switch x.stage {
		case 4:
			page = 2
			if v.Kurt == 2 {
				page = 4
			}
		case 5:
			page = 7
			if x.count(3846) >= 10 && x.count(3844) >= 10 {
				x.clear(3846, 3844, 3843)
				x.stage = 6
				page = 8
			}
		case 6:
			page = 9
		}
	case 30868:
		if x.stage >= 7 && x.stage <= 12 {
			page = []int32{2, 5, 6, 8, 9, 11}[x.stage-7]
		}
	case 30766:
		if x.stage >= 8 && x.stage <= 13 {
			page = []int32{2, 5, 6, 7, 7, 7}[x.stage-8]
		}
	case 30765:
		if x.stage == 10 {
			page = 1
		}
	case 30759, 30758:
		page = 1
	}
	x.page = proofPage(x.n, page)
}

func memberAmbition(n, phase int32) string {
	switch n {
	case 30760:
		return map[int32]string{3: "30760-11t.htm", 4: "30760-15t.htm", 12: "30760-19t.htm", 13: "30766-24t.htm"}[phase]
	case 30645:
		if phase >= 1 && phase <= 3 {
			return "30645-01.htm"
		}
	case 30512:
		if phase > 2 && phase < 6 {
			return "30512-01a.htm"
		}
	case 30764:
		if phase == 4 {
			return "30764-01.htm"
		}
	case 30868:
		if phase == 7 {
			return "30868-01.htm"
		}
		if phase == 9 || phase == 10 {
			return "30868-07.htm"
		}
	case 30766:
		if phase == 8 {
			return "30766-01.htm"
		}
	case 30765:
		if phase == 10 {
			return "30765-02.htm"
		}
	}
	return ""
}
