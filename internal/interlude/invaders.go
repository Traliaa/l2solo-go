// Adapted from CT0 0.1.27 Q00038 and Q00039. See NOTICE.
package interlude

var gludioMobs = map[int32][]int32{
	38: {21100, 20357, 21101, 20356},
	39: {20919, 20920, 20921, 20925},
}

func (x *dwarfStep) dragonFangs() {
	x.page = ""
	switch x.n {
	case 30386:
		switch x.stage {
		case 0:
			x.page = "30386-01.htm"
			if x.level < 19 {
				x.page = "30386-01a.htm"
			} else if x.action == "30386-02.htm" {
				x.stage, x.page = 1, x.action
			}
		case 1:
			x.page = "30386-02a.htm"
		case 2:
			x.page = "30386-03.htm"
			if x.action == "30386-04.htm" && x.count(7173) >= 100 {
				x.stage, x.page = 3, x.action
				x.delta[7173] = -100
				x.swap(7174)
			}
		default:
			x.page = "30386-03a.htm"
		}
	case 30034:
		switch x.stage {
		case 3:
			x.exchangeLetter("30034-01.htm", "30034-02a.htm", "30034-02.htm", 7174, 7176)
		case 4:
			x.page = "30034-02b.htm"
		case 5:
			x.exchangeLetter("30034-03.htm", "30034-04a.htm", "30034-04.htm", 7177, 0)
		case 6:
			x.page = "30034-05a.htm"
		case 7:
			x.page = "30034-05.htm"
			if x.action == "30034-06a.htm" {
				x.page = x.action
				if x.count(7175) >= 50 {
					rewards := [...]struct{ gear, adena int32 }{{45, 5200}, {627, 1500}, {1123, 3200}, {605, 3200}}
					reward := rewards[x.roll(len(rewards))]
					x.delta[7175] = -50
					x.swap(reward.gear)
					x.delta[57] = reward.adena
					x.stage, x.page = -1, "30034-06.htm"
				}
			}
		}
	case 30344:
		if x.stage == 4 {
			x.exchangeLetter("30344-01.htm", "30344-02a.htm", "30344-02.htm", 7176, 7177)
		} else if x.stage > 4 {
			x.page = "30344-03.htm"
		}
	}
}

func (x *dwarfStep) exchangeLetter(start, event, success string, take, give int32) {
	x.page = start
	if x.action != event {
		return
	}
	x.page = event
	if !x.has(take) {
		return
	}
	x.swap(-take)
	if give != 0 {
		x.swap(give)
	}
	x.stage++
	x.page = success
}

func (x *dwarfStep) redEyedInvaders() {
	x.page = ""
	if x.n == 30334 {
		x.page = "30334-3.htm"
		if x.stage == 0 {
			x.page = "30334-0.htm"
			if x.level < 20 {
				x.page = "30334-2.htm"
			} else if x.action == "30334-1.htm" {
				x.stage, x.page = 1, x.action
			}
		}
		return
	}
	if x.n != 30332 {
		return
	}
	switch x.stage {
	case 1:
		x.page = "30332-0.htm"
		if x.action == "30332-1.htm" {
			x.stage, x.page = 2, x.action
		}
	case 2:
		x.page = "30332-2a.htm"
	case 3:
		x.page = "30332-2.htm"
		if x.action == "30332-3.htm" && x.count(7178) >= 100 && x.count(7179) >= 100 {
			x.clear(7178, 7179)
			x.stage, x.page = 4, x.action
		}
	case 4:
		x.page = "30332-3a.htm"
	case 5:
		x.page = "30332-4.htm"
		if x.action == "30332-5.htm" && x.count(7180) >= 30 && x.count(7181) >= 30 {
			x.clear(7180, 7181)
			x.delta[6521], x.delta[6529], x.delta[6535] = 60, 1, 500
			x.stage, x.page = -1, x.action
		}
	}
}

func (s *play) gludioKill(n *npc) error {
	id := n.data.ID
	switch id {
	case 21100, 20357, 21101, 20356:
		run := s.actor.fangs.Load()
		if run == nil {
			return nil
		}
		c := sealCandidate{s.actor, run}
		if (id == 21100 || id == 20357) && run.stage == 1 {
			return s.collectQuest(c, 38, 7173, 1, 100)
		}
		if (id == 21101 || id == 20356) && run.stage == 6 && s.pathRoll(1000000) < 500000 {
			return s.collectQuest(c, 38, 7175, 6, 50)
		}
	case 20919, 20920, 20921, 20925:
		if s.game.dwarves.pages[39] == nil {
			return nil
		}
		recipient := func(stage int32) sealCandidate {
			return s.weightedRecipient(n, func(a *participant) *sealRun {
				if r := a.invaders.Load(); r != nil && r.stage == stage {
					return r
				}
				return nil
			})
		}
		// A full necklace stack still consumes this kill. Do not retry on stage four.
		if c := recipient(2); c.run != nil && id != 20925 {
			item := int32(7178)
			if id == 20921 {
				item = 7179
			}
			return s.collectQuest(c, 39, item, 2, 100)
		}
		if c := recipient(4); c.run != nil && id != 20919 {
			item, chance := int32(7180), 250000
			switch id {
			case 20921:
				chance = 300000
			case 20925:
				item, chance = 7181, 500000
			}
			if s.pathRoll(1000000) < chance {
				return s.collectQuest(c, 39, item, 4, 30)
			}
		}
	}
	return nil
}
