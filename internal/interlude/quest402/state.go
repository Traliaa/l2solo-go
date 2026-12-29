// Package quest402 models Q00402_PathOfTheHumanKnight from the supplied
// Living Worlds CT0 0.1.27 patch. See ../NOTICE.
package quest402

const (
	Vasper    = 30417
	Proof     = 1161
	Esquire   = 1271
	firstCoin = 1162
	firstMark = 1168
)

type assignment struct {
	npc           int32
	accept        int
	quota, chance int
	monsters      []int32
}

// Index i matches coin 1162+i, mark 1168+2*i and trophy 1169+2*i.
var jobs = [...]assignment{
	{30332, 2, 10, 10, []int32{20775}},
	{30289, 3, 12, 5, []int32{27024}},
	{30379, 2, 20, 10, []int32{20038, 20043, 20050}},
	{30037, 2, 20, 5, []int32{20030, 20027, 20024}},
	{30039, 2, 20, 4, []int32{20103, 20106, 20108}},
	{30031, 2, 10, 4, []int32{20404}},
}

type progress struct {
	accepted, paid bool
	trophies       int
}

// State is a value snapshot. Its zero value is an eligible empty inventory.
// Only a completed assignment can create a coin.
type State struct {
	started, sword bool
	tasks          [len(jobs)]progress
}

// Count reports only quest-owned items, including Sword of Ritual.
func (s State) Count(id int32) int {
	switch {
	case id == Proof && s.sword, id == Esquire && s.started:
		return 1
	case id >= firstCoin && id < firstMark:
		if s.tasks[id-firstCoin].paid {
			return 1
		}
	case id >= firstMark && id < firstMark+2*int32(len(jobs)):
		p := s.tasks[(id-firstMark)/2]
		if id%2 == 1 {
			return p.trophies
		}
		if p.accepted {
			return 1
		}
	}
	return 0
}

type Reward struct {
	XP int64
	SP int32
}

// Choose receives a validated NPC menu selection (numeric page suffix).
// The caller must bind the dialog and target to the same player session.
func (s State) Choose(npc int32, page int, class, level int32) (State, Reward) {
	return s.choose(npc, page, class == 0 && level >= 19)
}
func (s State) choose(npc int32, page int, eligible bool) (State, Reward) {
	if s.sword {
		return s, Reward{}
	}
	if npc == Vasper {
		if !s.started && page == 8 && eligible {
			return State{started: true}, Reward{}
		}
		return s.finish(page)
	}
	if s.started {
		for i, j := range jobs {
			if npc == j.npc && page == j.accept && !s.tasks[i].paid {
				s.tasks[i].accepted = true
				break
			}
		}
	}
	return s, Reward{}
}

// Kill takes a server roll in [0,10) for chance-based drops. The two
// guaranteed drops do not need a random draw.
func (s State) Kill(monster int32, roll int) State {
	if !s.started {
		return s
	}
	for i, j := range jobs {
		p := &s.tasks[i]
		if !p.accepted || p.trophies >= j.quota {
			continue
		}
		for _, id := range j.monsters {
			if id == monster {
				if j.chance == 10 || roll >= 0 && roll < j.chance {
					p.trophies++
				}
				return s
			}
		}
	}
	return s
}

// Talk exchanges trophies for one coin. Six coins finish on talk alone.
// Other conversations with no inventory changes are outside this model.
func (s State) Talk(npc int32) (State, Reward) {
	if !s.started {
		return s, Reward{}
	}
	if npc == Vasper {
		return s.finish(0)
	}
	for i, j := range jobs {
		if npc == j.npc && s.tasks[i].accepted && s.tasks[i].trophies == j.quota {
			s.tasks[i] = progress{paid: true}
			break
		}
	}
	return s, Reward{}
}

func (s State) finish(page int) (State, Reward) {
	if !s.started || s.sword {
		return s, Reward{}
	}
	coins := 0
	for _, p := range s.tasks {
		if p.paid {
			coins++
		}
	}
	// CT0 30417-10 links to 14, 30417-11 to 13. Page 15 continues.
	if coins == 3 && page == 14 || (coins == 4 || coins == 5) && page == 13 || coins == 6 && page == 0 {
		return State{sword: true}, Reward{XP: 3200, SP: int32(1500 + 1920*(coins-3))}
	}
	return s, Reward{}
}

// Objective chooses three commissions, finishing accepted jobs first.
// Selection never awards a coin or supplies a random roll.
func (s State) Objective() (npc int32, pages []int, mobs []int32) {
	if s.sword {
		return 0, nil, nil
	}
	if !s.started {
		return Vasper, []int{5, 6, 7, 8}, nil
	}
	coins := 0
	for _, p := range s.tasks {
		if p.paid {
			coins++
		}
	}
	switch coins {
	case 6:
		return Vasper, nil, nil
	case 4, 5:
		return Vasper, []int{13}, nil
	case 3:
		return Vasper, []int{14}, nil
	}
	for i, p := range s.tasks {
		if p.accepted {
			j := jobs[i]
			if p.trophies >= j.quota {
				return j.npc, nil, nil
			}
			return 0, nil, append([]int32(nil), j.monsters...)
		}
	}
	for i, p := range s.tasks {
		if p.paid {
			continue
		}
		j := jobs[i]
		for page := 2; page <= j.accept; page++ {
			pages = append(pages, page)
		}
		return j.npc, pages, nil
	}
	return 0, nil, nil
}
