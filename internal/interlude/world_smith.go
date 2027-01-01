package interlude

import (
	"fmt"
	"slices"
	"strings"
)

func dwarfVisit(q, id int32, pages string) courseStep {
	for _, quest := range dwarfQuests {
		if quest.id == q {
			prefix := "Script " + quest.name + " "
			step := dialog(id, "Script")
			step.trial = int(q)
			step.choice = prefix + "talk"
			for _, v := range strings.Fields(pages) {
				if v != "TELEPORT" {
					v = fmt.Sprintf("%d-%s.htm", id, v)
				}
				step.commands = append(step.commands, prefix+v)
			}
			return step
		}
	}
	return courseStep{}
}

func warsmithMaster(id int) bool {
	return slices.Contains(warsmithPath.masters, int32(id))
}

func (s *play) smithStep(m *courseMap, level int32) courseStep {
	if s.game.dwarves == nil || !s.game.report.Warsmith {
		return courseStep{}
	}
	for i, q := range []int32{216, 221, 231} {
		if s.count(warsmithPath.proofs[i]) > 0 {
			continue
		}
		if level < int32(35+i*2) || s.journal[q] < 0 {
			return courseStep{}
		}
		step := s.smithObjective(q, s.journal[q], level)
		step.trial = int(q)
		return step
	}
	if level < 40 {
		return courseStep{}
	}
	master := int32(30512)
	if s.qaPilot || strings.HasPrefix(s.user, "w1_starter_") {
		master = m.nearestMaster(s, warsmithMaster)
		if master == 0 {
			return courseStep{}
		}
	}
	// All eight CT0 blacksmiths share the same 30512 dialogue pages.
	return dialog(master, warsmithScript, warsmithScript+" 30512-03.htm", warsmithScript+" 57")
}
func (s *play) smithObjective(q, k, lv int32) courseStep {
	c := s.count
	talk := func(id int32, v string) courseStep { return dwarfVisit(q, id, v) }
	switch q {
	case 216:
		switch k {
		case 0:
			if c(57) >= 2000 {
				return talk(30103, "04 05 06 06a 06b 06c")
			}
		case 1:
			return talk(30283, "")
		case 2:
			return talk(30103, "07a 07b 07c")
		case 3:
			return huntForCourse(20154, 20155, 20156)
		case 4:
			return talk(30283, "03")
		case 5:
			switch {
			case c(3123) > 0:
				return talk(30210, "02 03 04")
			case c(3126) > 0:
				return talk(30688, "02")
			case c(3127) > 0:
				if c(3128) < 30 {
					return huntForCourse(20269, 20270, 20271)
				}
				return talk(30688, "")
			case c(3129) > 0:
				for i, n := range []int32{20201, 20083, 20202, 20168} {
					if c(3130+int32(i)) < 70 {
						return huntForCourse(n)
					}
				}
				return talk(30210, "")
			case c(3125) > 0:
				return talk(30210, "08 09 10")
			case lv < 36:
				return courseStep{}
			case c(3124) > 0:
				return talk(30298, "03 04")
			case c(3135) > 0:
				if c(3136) < 70 {
					return huntForCourse(20079, 20080)
				}
				return talk(30298, "")
			}
		case 6:
			if c(3139) >= 7 {
				return talk(30103, "09a")
			}
		}
	case 221:
		switch k {
		case 0:
			return talk(30104, "04")
		case 1:
			if c(3241) == 0 {
				if c(3246) == 0 {
					return talk(30531, "02 03")
				}
				for i, id := range []int32{30517, 30519, 30555, 30554, 30556} {
					j := int32(i)
					if c(3258+j) > 0 {
						continue
					}
					if c(3247+j) > 0 {
						return talk(30532+j, "")
					}
					if c([]int32{3252, 3253, 3263, 3257, 3256}[i]) == 0 {
						if i == 2 {
							return talk(id, "02")
						}
						return talk(id, "")
					}
					if i == 1 && c(3254) == 0 {
						if c(3255) > 0 && c(1867) < 100 {
							return courseStep{}
						}
						return talk(30553, "")
					}
					if i == 2 {
						if c(57) < 5000 {
							return courseStep{}
						}
						return talk(30534, "03a")
					}
					return talk(30532+j, "")
				}
				return talk(30531, "")
			}
			if c(3242) == 0 {
				return talk(30597, "02")
			}
			if c(3244) == 0 {
				if c(3428) == 0 {
					return talk(30005, "04")
				}
				return talk(30368, "02 03")
			}
			if c(3267) > 0 {
				return talk(30620, "02 03")
			}
			if c(3264) == 0 {
				return talk(30466, "02 03")
			}
			if c(3265) < 20 {
				return huntForCourse(20156)
			}
			if c(3266) < 10 {
				return huntForCourse(20228)
			}
			return talk(30466, "")
		case 2:
			return talk(30104, "07")
		case 3:
			if lv >= 38 {
				return talk(30104, "")
			}
		case 4:
			return talk(30621, "02 03 04")
		case 5:
			return talk(30622, "02")
		case 6:
			return talk(30621, "")
		case 7:
			if c(3273) < 20 {
				return huntForCourse(20234)
			}
			if c(3274) < 10 {
				return huntForCourse(20231)
			}
			return huntForCourse(20233)
		case 8:
			if c(3030) > 0 {
				return talk(30622, "04")
			}
		case 9:
			return talk(30104, "")
		}
	case 231:
		if k == 0 {
			return talk(30531, "04")
		}
		if k == 2 {
			return talk(30531, "")
		}
		if c(2864) == 0 {
			if c(2868) > 0 {
				return talk(30533, "")
			}
			if !s.maestroAccepted {
				return talk(30533, "02")
			}
			if c(2869) == 0 {
				return talk(30671, "02")
			}
			if c(2870) == 0 {
				return huntForCourse(27133)
			}
			return talk(30671, "")
		}
		if c(2866) == 0 {
			if c(2871) > 0 {
				return talk(30556, "02 04 TELEPORT")
			}
			if c(2916) > 0 {
				return talk(30556, "")
			}
			return talk(30536, "")
		}
		if c(2873) > 0 {
			return talk(30673, "")
		}
		if c(2875) > 0 {
			for i, n := range []int32{20229, 20233, 20225} {
				if c(2876+int32(i)) < 10 {
					return huntForCourse(n)
				}
			}
			return talk(30673, "04")
		}
		return talk(30535, "")
	}
	return courseStep{}
}

func (s *play) smithCraft() error {
	if !s.worldBot || !s.ownsCharacter() || s.craftRank() == 0 || (s.selected.ClassID != 57 && s.selected.ClassID != 118 && (s.selected.ClassID != 56 || s.game.dwarves == nil)) {
		return nil
	}
	if s.selected.ClassID == 57 || s.selected.ClassID == 118 {
		if err := s.loadRates(); err != nil {
			return err
		}
	}
	if s.botBook == nil {
		if err := s.process(s.ctx, packet{0xac}.ints(0)); err != nil {
			return err
		}
	}
	if scroll := s.qaCScroll(); scroll != nil {
		return s.process(s.ctx, packet{0x14}.ints(scroll.ObjectID, 0))
	}
	r, scroll := s.smithOrder()
	if r.ID == 0 {
		return nil
	}
	if scroll != nil {
		if err := s.process(s.ctx, packet{0x14}.ints(scroll.ObjectID, 0)); err != nil {
			return err
		}
		if !slices.Contains(s.botBook, r.ID) {
			return nil
		}
	}
	return s.process(s.ctx, packet{0xaf}.ints(r.ID))
}

func (s *play) smithOrder() (craftRecipe, *held) {
	if r, scroll := s.qaShotOrder(); r.ID != 0 {
		return r, scroll
	}
	r := s.production()
	if r.ID == 0 || r.Level > s.craftRank() || s.mp < r.Cost.MP || s.missing(r) != 0 {
		return craftRecipe{}, nil
	}
	if slices.Contains(s.botBook, r.ID) {
		return r, nil
	}
	scroll := s.findItem(r.Scroll)
	if !r.canRegister(s.botBook, s.craftLimit(), scroll) {
		return craftRecipe{}, nil
	}
	return r, scroll
}
