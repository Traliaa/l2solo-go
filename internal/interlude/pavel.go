// Adapted from CT0 0.1.27 Q00119, Q00120 and Q00121. See NOTICE.
package interlude

import (
	"fmt"
	"strings"
)

func (p *gamePack) loadPavelRegion(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	var items, npcs []int32
	switch q.id {
	case 119:
		items = []int32{7262, 57}
		npcs = []int32{31453, 32009}
	case 120:
		items = []int32{854, 8058, 8059, 8060, 8290, 8291, 8292}
		for id := int32(32042); id <= 32044; id++ {
			for digit := int32(1); digit <= 2; digit++ {
				command := fmt.Sprintf("Script %s w%d_%d", q.name, id-32041, digit)
				if !hasBypass(pages[wolfFile(id, digit*2)], command) {
					return fmt.Errorf("quest 120 missing password link at %d", id)
				}
			}
		}
		npcs = []int32{managerYumi, 32042, 32043, 32044, 32045, managerStone, managerWendy}
	case 121:
		npcs = []int32{managerNewyear, managerYumi}
	}
	for _, id := range npcs {
		extra[id] = true
		page := wolfFile(id, 1)
		if q.id == 121 {
			page = fmt.Sprintf("%d-1.htm", id)
		}
		if pages[page] == "" {
			return fmt.Errorf("quest %d missing %s", q.id, page)
		}
	}
	for name, h := range pages {
		for _, link := range strings.Split(h, "bypass Script "+q.name+" ")[1:] {
			target, _, _ := strings.Cut(link, "\"")
			if pages[target] == "" {
				return fmt.Errorf("quest %d missing target %s from %s", q.id, target, name)
			}
		}
	}
	return p.northernItems(root, items...)
}

func (x *dwarfStep) pavelGiant() {
	x.page = ""
	switch {
	case x.stage == 0 && x.n == managerNewyear:
		switch {
		case x.level < 46:
			x.page = "31961-1a.htm"
		case x.action == "talk":
			x.page = "31961-1.htm"
		case x.action == "31961-2.htm":
			x.page, x.stage = x.action, 1
		}
	case x.stage == 1 && x.n == managerNewyear && x.action == "talk":
		x.page = "31961-2a.htm"
	case x.stage == 1 && x.n == managerYumi:
		switch x.action {
		case "talk":
			x.page = "32041-1.htm"
		case "32041-2.htm":
			x.page, x.stage, x.xp = x.action, -1, 10000
		}
	}
}

func (x *dwarfStep) lastPrince() {
	x.page = ""
	switch x.n {
	case 31453:
		switch x.stage {
		case 0:
			switch {
			case x.level < 74 || !x.has(7262):
				x.page = "31453-00a.htm"
				if x.action == "31453-04.htm" && !x.has(7262) {
					x.page = "31453-04b.htm"
				}
			case x.action == "talk":
				x.page = "31453-01.htm"
			case x.action == "31453-02.htm" || x.action == "31453-03.htm":
				x.page = x.action
			case x.action == "31453-04.htm":
				x.page, x.stage = x.action, 1
			}
		case 1:
			if x.action == "talk" {
				x.page = "31453-04a.htm"
			}
		case 2:
			switch x.action {
			case "talk":
				x.page = "31453-05.htm"
			case "31453-06.htm":
				x.page = x.action
			case "31453-07.htm":
				x.page, x.stage = x.action, -1
				x.delta[57] = 68787
			}
		}
	case 32009:
		switch {
		case x.stage == 1 && x.action == "talk":
			x.page = "32009-01.htm"
		case x.stage == 1 && (x.action == "32009-02.htm" || x.action == "32009-03.htm"):
			if !x.has(7262) {
				// Java references a missing 31453-02a. Devorin's refusal is 32009-02a.
				x.page, x.stage = "32009-02a.htm", 0
				return
			}
			x.page = x.action
			if x.action == "32009-03.htm" {
				x.stage = 2
			}
		case x.stage == 2 && x.action == "talk":
			x.page = "32009-04.htm"
		}
	}
}

// The low two digits are the journal condition. The remaining digits
// preserve Java's three talk flags across disconnects at each console.
func researchCondition(stage int32) int32 {
	if stage <= 0 {
		return stage
	}
	c, mask := stage%100, stage/100
	if c < 1 || c > 25 {
		return -2
	}
	switch c {
	case 10, 17, 20, 18, 21:
		if mask > 3 {
			return -2
		}
	case 11:
		if mask > 7 {
			return -2
		}
	default:
		if mask != 0 {
			return -2
		}
	}
	return c
}

func (x *dwarfStep) researchTalk(c, mask int32) string {
	var page int32
	switch x.n {
	case managerStone:
		page = map[int32]int32{1: 6, 2: 9, 5: 10, 6: 13, 9: 14, 10: 23, 12: 26, 13: 30, 19: 31, 20: 36, 22: 37, 23: 39}[c]
	case managerWendy:
		page = map[int32]int32{2: 1, 3: 1, 4: 1, 5: 7, 6: 8, 7: 11, 8: 12, 9: 15, 13: 16, 14: 19, 15: 20, 23: 21, 24: 26, 25: 33}[c]
	case managerYumi:
		page = map[int32]int32{2: 1, 3: 5, 4: 6, 7: 7, 8: 13, 15: 14, 16: 17, 17: 22, 25: 26}[c]
		if c == 16 && x.has(8059) {
			page = 18
		}
	case 32045:
		page = map[int32]int32{14: 1, 15: 3}[c]
	case 32042:
		page = map[int32]int32{10: 1, 11: 6, 12: 15}[c]
		if c == 11 && mask == 7 {
			page = 14
		}
	case 32043:
		page = map[int32]int32{17: 1, 18: 6, 19: 30}[c]
		if c == 18 && mask == 3 {
			page = 29
		}
	case 32044:
		switch {
		case c == 20:
			page = 1
		case c == 21:
			page = 6
		case c > 21:
			page = 18
		}
	}
	if page == 0 {
		return ""
	}
	return wolfFile(x.n, page)
}

// dwarfDialog verifies the exact bypass on the current NPC's page.
// Check all state-changing events again against the locked stage and bag.
func (x *dwarfStep) pavelResearch() {
	x.page = ""
	c, mask := researchCondition(x.stage), x.stage/100
	if c < 0 {
		return
	}
	if c == 0 {
		if x.n != managerStone {
			return
		}
		switch {
		case !x.pavelDone || x.level < 49:
			x.page = "32046-00.htm"
		case x.action == "talk":
			x.page = "32046-01.htm"
		case x.action == "32046-06.htm":
			if x.level < 50 {
				x.page = "32046-00.htm"
				return
			}
			x.stage, x.page = 1, x.action
		case x.action == "32046-02.htm" || x.action == "32046-03.htm" || x.action == "32046-04.htm" || x.action == "32046-05.htm":
			x.page = x.action
		}
		return
	}
	if x.action == "talk" {
		x.page = x.researchTalk(c, mask)
		return
	}
	if x.n >= 32042 && x.n <= 32044 {
		x.weatherMaster(c, mask)
		return
	}
	if !strings.HasPrefix(x.action, fmt.Sprintf("%d-", x.n)) || !strings.HasSuffix(x.action, ".htm") {
		return
	}
	x.page = x.action
	switch x.action {
	case "32047-06.htm":
		if c >= 2 && c <= 4 {
			x.stage = 5
		}
	case "32041-32.htm":
		if c != 25 || !x.has(8292) {
			x.page = ""
			return
		}
		x.stage = 0
		x.swap(-8292, 854)
	default:
		if step, ok := researchEvents[x.action]; ok {
			if step.from != c || step.item < 0 && !x.has(-step.item) || step.item > 0 && x.has(step.item) {
				x.page = ""
				return
			}
			x.stage = step.to
			if step.item != 0 {
				x.swap(step.item)
			}
		}
	}
}

var researchEvents = map[string]struct{ from, to, item int32 }{
	"32046-08.htm": {1, 2, 0},
	"32041-03.htm": {2, 3, 0},
	"32041-04.htm": {2, 4, 0},
	"32046-12.htm": {5, 6, 8290},
	"32047-10.htm": {6, 7, -8290},
	"32041-12.htm": {7, 8, 0},
	"32047-15.htm": {8, 9, 0},
	"32046-22.htm": {9, 10, 0},
	"32046-29.htm": {12, 13, 0},
	"32047-18.htm": {13, 14, 0},
	"32045-02.htm": {14, 15, 8059},
	"32041-16.htm": {15, 16, 8060},
	"32041-22.htm": {16, 17, -8060},
	"32046-35.htm": {19, 20, 0},
	"32046-38.htm": {22, 23, 8291},
	"32047-26.htm": {23, 24, -8291},
	"32047-32.htm": {24, 25, 8292},
}

func (x *dwarfStep) weatherMaster(c, mask int32) {
	i := x.n - 32042
	start := [...]int32{10, 17, 20}[i]
	if c != start && c != start+1 {
		return
	}
	page := func(n int32) string { return wolfFile(x.n, n) }
	prefix := fmt.Sprintf("w%d_", i+1)
	switch x.action {
	case prefix + "1", prefix + "2":
		if c == start {
			digit := int32(x.action[3] - '1')
			x.stage = c + 100*(mask|(1<<digit))
			x.page = page(4 + digit)
		}
		return
	}
	if !strings.HasPrefix(x.action, fmt.Sprintf("%d-", x.n)) || !strings.HasSuffix(x.action, ".htm") {
		return
	}
	x.page = x.action
	if c == start {
		if x.action == page(6) {
			if mask == 3 {
				x.stage = c + 1
			} else {
				x.page = page(3)
			}
		}
		return
	}
	// Reopening page 06 from the information branches must not reset progress.
	switch x.action {
	case "32042-11.htm", "32043-20.htm", "32044-09.htm":
		mask |= 1
	case "32042-12.htm", "32043-28.htm", "32044-10.htm":
		mask |= 2
	case "32042-13.htm":
		mask |= 4
	case "32042-10.htm":
		if mask == 7 {
			x.page = page(14)
		}
	case "32043-15.htm":
		if mask == 3 {
			x.page = page(29)
		}
	case "32043-18.htm":
		if mask&1 != 0 {
			x.page = page(21)
		}
	case "32044-08.htm":
		if mask == 3 {
			x.page = page(11)
		}
	case "32042-15.htm", "32043-30.htm", "32044-17.htm":
		if mask == [...]int32{7, 3, 3}[i] {
			x.stage = c + 1
		} else {
			x.page = ""
		}
		return
	}
	x.stage = c + 100*mask
}

func (s *play) researchEffect(n *npc, page string) error {
	switch page {
	case "32043-20.htm":
		return s.send(packet{0x98}.ints(0).text("AmbSound.ed_drone_02").zero(24))
	case "32045-02.htm":
		from, to := n.location(), position(s.selected)
		msg := packet{0x48}.ints(n.id, s.actor.id, 5073, 5, 1500, 0, from.x, from.y, from.z, 0, to.x, to.y, to.z)
		s.game.broadcast(s.actor, from, msg)
		return s.send(msg)
	}
	return nil
}
