// Adapted from CT0 Living Worlds 0.1.27 Q00031 and Q00032. See NOTICE.
package interlude

import "fmt"

func (x *dwarfStep) swamp() {
	x.page = ""
	if x.n == abercrombie {
		switch x.action {
		case "talk":
			if x.stage == 0 && x.level < 66 {
				x.page = "31555-00a.htm"
				return
			}
			x.page = map[int32]string{0: "31555-00.htm", 1: "31555-02.htm", 2: "31555-03.htm", 3: "31555-05.htm", 4: "31555-05.htm", 5: "31555-05.htm", 6: "31555-05.htm", 7: "31555-06.htm"}[x.stage]
		case "31555-01.htm":
			if x.stage == 0 && x.level >= 66 {
				x.stage, x.page = 1, x.action
			}
		case "31555-04.htm":
			if x.stage == 2 {
				x.stage, x.page = 3, x.action
			}
		case "31555-07.htm":
			if x.stage == 7 {
				x.stage, x.page, x.xp = -1, x.action, 130000
				x.delta[57] = 40000
			}
		}
		return
	}
	want := map[int32]int32{31665: 1, 31661: 3, 31662: 4, 31663: 5, 31664: 6}[x.n]
	if want == 0 || x.stage < want {
		return
	}
	page := func(i int) string { return fmt.Sprintf("%d-%02d.htm", x.n, i) }
	switch x.action {
	case "talk":
		x.page = page(0)
		if x.stage > want {
			x.page = page(2)
		}
	case "31663-00a.htm":
		if x.n == 31663 && x.stage == 5 {
			x.page = x.action
		}
	case page(1):
		if x.stage == want {
			if x.n == 31665 {
				x.swap(7252)
			}
			x.stage++
			x.page = x.action
		}
	}
}

func (x *dwarfStep) obviousLie() {
	x.page = ""
	switch x.n {
	case 30120:
		if x.action == "talk" {
			switch {
			case x.stage > 0:
				x.page = "30120-2.htm"
			case x.level < 45:
				x.page = "30120-0a.htm"
			default:
				x.page = "30120-0.htm"
			}
		} else if x.action == "30120-1.htm" && x.stage == 0 && x.level >= 45 {
			x.stage, x.page = 1, x.action
		}
	case 31706:
		switch x.action {
		case "talk":
			x.page = map[int32]string{2: "31706-0.htm", 3: "31706-2.htm", 4: "31706-2.htm", 5: "31706-2.htm", 6: "31706-3.htm", 7: "31706-5.htm", 8: "31706-5.htm"}[x.stage]
		case "31706-1.htm":
			if x.stage == 2 {
				x.delta[7165] = -min(1, x.count(7165))
				x.stage, x.page = 3, x.action
			}
		case "31706-4.htm":
			if x.stage == 6 {
				x.stage, x.page = 7, x.action
			}
		}
	case 30094:
		x.gentler()
	}
}

func (x *dwarfStep) gentler() {
	enough := x.count(1868) >= 1000 && x.count(1866) >= 500
	switch x.action {
	case "talk":
		x.page = map[int32]string{1: "30094-0.htm", 2: "30094-2.htm", 3: "30094-2.htm", 4: "30094-3.htm", 5: "30094-6.htm", 6: "30094-8.htm", 7: "30094-9.htm", 8: "30094-12.htm"}[x.stage]
		if x.stage == 5 && x.count(3031) < 500 {
			x.page = "30094-5.htm"
		}
		if x.stage == 8 && !enough {
			x.page = "30094-11.htm"
		}
	case "30094-1.htm":
		if x.stage == 1 {
			x.swap(7165)
			x.stage, x.page = 2, x.action
		}
	case "30094-4.htm":
		if x.stage == 4 {
			x.delta[7166] = -min(20, x.count(7166))
			x.stage, x.page = 5, x.action
		}
	case "30094-7.htm":
		if x.stage == 5 {
			x.page = "30094-5.htm"
			if x.count(3031) >= 500 {
				x.delta[3031] = -500
				x.stage, x.page = 6, x.action
			}
		}
	case "30094-10.htm":
		if x.stage == 7 {
			x.stage, x.page = 8, x.action
		}
	case "30094-13.htm":
		if x.stage == 8 {
			x.page = x.action
		}
	case "cat", "racoon", "rabbit":
		if x.stage != 8 {
			return
		}
		if !enough {
			x.page = "30094-11.htm"
			return
		}
		x.delta[1866], x.delta[1868] = -500, -1000
		x.swap(map[string]int32{"cat": 6843, "racoon": 7680, "rabbit": 7683}[x.action])
		x.stage, x.page = -1, "30094-14.htm"
	}
}

// Java draws before checking range. An out-of-range winner is not rerolled.
func (s *play) herbRecipient(n *npc) sealCandidate {
	return s.weightedRecipient(n, func(a *participant) *sealRun { return a.herbs.Load() })
}
func (s *play) weightedRecipient(n *npc, active func(*participant) *sealRun) sealCandidate {
	var candidates []sealCandidate
	add := func(a *participant, weight int) {
		if run := active(a); run != nil && !run.ready.Load() {
			for range weight {
				candidates = append(candidates, sealCandidate{a, run})
			}
		}
	}
	group := s.actor.roster()
	add(s.actor, 1)
	if group != nil {
		add(s.actor, 2)
		for _, a := range group.members {
			if a != s.actor && a.roster() == group {
				add(a, 1)
			}
		}
	}
	if len(candidates) == 0 {
		return sealCandidate{}
	}
	c := candidates[0]
	if group != nil {
		c = candidates[s.pathRoll(len(candidates))]
	}
	h := c.a.here.Load()
	if h == nil || distance3(h.point, n.location()) > float64(1500+c.a.questRadius+int(n.data.Radius.Value)) {
		return sealCandidate{}
	}
	return c
}

func checkCollectionPages(q dwarfQuest, pages map[string]string) error {
	links := [][2]string{{"31555-00", "31555-01"}, {"31555-03", "31555-04"}, {"31555-06", "31555-07"}, {"31661-00", "31661-01"}, {"31662-00", "31662-01"}, {"31663-00", "31663-00a"}, {"31663-00a", "31663-01"}, {"31664-00", "31664-01"}, {"31665-00", "31665-01"}}
	if q.id == 32 {
		links = [][2]string{{"30120-0", "30120-1"}, {"30094-0", "30094-1"}, {"31706-0", "31706-1"}, {"30094-3", "30094-4"}, {"30094-6", "30094-7"}, {"31706-3", "31706-4"}, {"30094-9", "30094-10"}, {"30094-12", "30094-13"}}
		for _, a := range []string{"cat", "racoon", "rabbit"} {
			if !hasBypass(pages["30094-13.htm"], "Script "+q.name+" "+a) {
				return fmt.Errorf("missing quest reward %s", a)
			}
		}
	}
	if q.id == 38 {
		links = [][2]string{{"30386-01", "30386-02"}, {"30386-03", "30386-04"}, {"30034-01", "30034-02a"}, {"30344-01", "30344-02a"}, {"30034-03", "30034-04a"}, {"30034-05", "30034-06a"}}
	}
	if q.id == 39 {
		links = [][2]string{{"30334-0", "30334-1"}, {"30332-0", "30332-1"}, {"30332-2", "30332-3"}, {"30332-4", "30332-5"}}
	}
	for _, l := range links {
		if !hasBypass(pages[l[0]+".htm"], "Script "+q.name+" "+l[1]+".htm") {
			return fmt.Errorf("missing quest %d link at %s", q.id, l[0])
		}
	}
	return nil
}
