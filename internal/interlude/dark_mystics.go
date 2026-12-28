// Adapted from CT0 0.1.27 Q00412 and Q00413. See NOTICE.
package interlude

import (
	"fmt"
	"math/rand/v2"
)

const (
	darkWizardName   = "Q00412_PathOfTheDarkWizard"
	shillienName     = "Q00413_PathOfTheShillienOracle"
	darkWizardScript = "Script " + darkWizardName + " "
	shillienScript   = "Script " + shillienName + " "
)

var (
	darkWizardPath = fighterStep{parent: 38, class: 39, level: 20, coupon: 8869, proofs: []int32{1261}, low: 23}
	shillienPath   = fighterStep{parent: 38, class: 42, level: 20, coupon: 8869, proofs: []int32{1270}, low: 27}
)

func darkMysticNPC(id int32) int32 {
	switch id {
	case 30421, 30415, 30418, 30419:
		return 412
	case 30330, 30375, 30377:
		return 413
	}
	return 0
}
func darkMysticHunt(id int32) int32 {
	switch id {
	case 20015, 20022, 20517, 20518, 20045:
		return 412
	case 20776, 20457, 20458, 20514, 20515:
		return 413
	}
	return 0
}

func (s fighterState) darkMystic(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage == 0 {
		id, prof, script := int32(30421), int32(39), darkWizardScript
		if q == 413 {
			id, prof, script = 30330, 42, shillienScript
		}
		if e.npc != id {
			return s, ""
		}
		if e.cmd == "Script" {
			return s, "01"
		}
		ask := script + fmt.Sprintf("%d-05.htm", id)
		if e.cmd != ask && (q != 413 || e.cmd != shillienScript+"30330-06.htm") {
			return s, ""
		}
		switch {
		case class == prof:
			return s, "02a"
		case class != 38:
			return s, "03"
		case level < 19:
			return s, "02"
		case s.items[len(elvenItems[q])-1] != 0:
			return s, "04"
		case s.items != (pathItems{}):
			return s, ""
		case q == 413 && e.cmd == ask:
			return s, "05"
		}
		s.stage = 1
		if q == 412 {
			s.items[1] = 1
			return s, "05"
		}
		s.items[0] = 1
		return s, "06"
	}
	if class != 38 {
		return s, ""
	}
	if q == 412 {
		return s.varika(e)
	}
	return s.sidra(e)
}

// All three hunts can be active at once. Quest 412 stays at condition 1.
func seedHunt(id int32) (token, trophy int, limit int32) {
	switch id {
	case 20015:
		return 8, 4, 3
	case 20022, 20517, 20518:
		return 9, 6, 2
	case 20045:
		return 10, 7, 3
	}
	return 0, 0, 0
}
func (s fighterState) varika(e pathEvent) (fighterState, string) {
	i := &s.items
	if i[1] != 1 {
		return s, ""
	}
	if e.cmd == pathKill {
		token, trophy, limit := seedHunt(e.npc)
		if limit > 0 && i[token] == 1 && i[trophy] < limit && e.roll >= 0 && e.roll < 5 {
			i[trophy]++
		}
		return s, ""
	}
	switch e.npc {
	case 30421:
		switch e.cmd {
		case "Script":
			if i[0] == 1 && i[2] == 1 && i[3] == 1 && i[11] == 0 {
				s = fighterState{}
				s.items[11] = 1
				return s, "16"
			}
			return s, "17"
		case darkWizardScript + "30421-07.htm":
			if i[0] == 1 {
				return s, "06"
			}
			if i[8] == 1 {
				return s, "08"
			}
			if i[4] == 3 {
				return s, "18"
			}
			return s, "07"
		case darkWizardScript + "30421-10.htm":
			if i[2] == 1 {
				return s, "09"
			}
			if i[6] == 2 {
				return s, "19"
			}
			return s, "10"
		case darkWizardScript + "30421-13.htm":
			if i[3] == 1 {
				return s, "12"
			}
			return s, "13"
		}
	case 30415:
		if i[0] == 1 {
			return s, "06"
		}
		if i[8] == 0 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case darkWizardScript + "30415-02.htm":
				return s, "02"
			case darkWizardScript + "30415-03.htm":
				i[8] = 1
				return s, "03"
			}
		} else if e.cmd == "Script" {
			if i[4] == 3 {
				i[4], i[8], i[0] = 0, 0, 1
				return s, "05"
			}
			return s, "04"
		}
	case 30418:
		if i[2] == 1 {
			return s, "04"
		}
		if i[9] == 0 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case darkWizardScript + "30418-02.htm":
				i[9] = 1
				return s, "02"
			}
		} else if e.cmd == "Script" {
			if i[6] == 2 {
				i[6], i[9], i[2] = 0, 0, 1
				return s, "04"
			}
			return s, "03"
		}
	case 30419:
		if e.cmd != "Script" {
			return s, ""
		}
		if i[3] == 1 {
			return s, "03"
		}
		if i[10] == 0 {
			i[10] = 1
			return s, "01"
		}
		if i[7] == 3 {
			i[7], i[10], i[3] = 0, 0, 1
			return s, "03"
		}
		return s, "02"
	}
	return s, ""
}

func (s fighterState) sidra(e pathEvent) (fighterState, string) {
	i := &s.items
	if e.cmd == pathKill {
		switch e.npc {
		case 20776:
			if s.stage == 2 && i[1] > 0 && i[1]+i[2] == 5 {
				i[1]--
				i[2]++
				if i[2] == 5 {
					s.stage = 3
				}
			}
		case 20457, 20458, 20514, 20515:
			if s.stage == 5 && i[5] == 1 && i[6] < 10 {
				i[6]++
				if i[6] == 10 {
					s.stage = 6
				}
			}
		}
		return s, ""
	}
	switch e.npc {
	case 30330:
		if s.stage == 1 {
			switch e.cmd {
			case shillienScript + "30330-06a.htm":
				return s, "06a"
			case shillienScript + "30330-06b.htm":
				return s, "06b"
			}
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			return s, "07"
		case 2, 3:
			return s, "08"
		case 4, 5, 6:
			return s, "09"
		case 7:
			if i[3] == 1 && i[7] == 1 && i[8] == 0 {
				s = fighterState{}
				s.items[8] = 1
				return s, "10"
			}
		}
	case 30377:
		if s.stage == 1 && i[0] == 1 && e.cmd == shillienScript+"30377-02.htm" {
			s.stage = 2
			i[0], i[1] = 0, 5
			return s, "02"
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			return s, "01"
		case 2:
			if i[2] > 0 {
				return s, "04"
			}
			return s, "03"
		case 3:
			if i[1] == 0 && i[2] == 5 {
				s.stage = 4
				i[2], i[3], i[4] = 0, 1, 1
				return s, "05"
			}
		case 4, 5, 6:
			return s, "06"
		case 7:
			return s, "07"
		}
	case 30375:
		if s.stage == 4 && i[4] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case shillienScript + "30375-02.htm":
				return s, "02"
			case shillienScript + "30375-03.htm":
				return s, "03"
			case shillienScript + "30375-04.htm":
				s.stage = 5
				i[4], i[5] = 0, 1
				return s, "04"
			}
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 5:
			if i[6] > 0 {
				return s, "05"
			}
			return s, "06"
		case 6:
			if i[5] == 1 && i[6] == 10 {
				s.stage = 7
				i[5], i[6], i[7] = 0, 0, 1
				return s, "07"
			}
		case 7:
			return s, "08"
		}
	}
	return s, ""
}

func (s *play) darkMysticKill(id int32) error {
	q := darkMysticHunt(id)
	if q == 0 || s.journal[q] <= 0 {
		return nil
	}
	e := pathEvent{npc: id, cmd: pathKill}
	if q == 412 {
		token, trophy, limit := seedHunt(id)
		state := s.pathState(q)
		if state.items[token] != 1 || state.items[trophy] >= limit {
			return nil
		}
		draw := s.pathDraw
		if draw == nil {
			draw = rand.IntN
		}
		e.roll = draw(10)
	}
	return s.fighterEvent(q, e, nil)
}
