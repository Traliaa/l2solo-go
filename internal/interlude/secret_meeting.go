// Adapted from Living Worlds CT0 0.1.27 quests 11 and 12. See NOTICE.
package interlude

import "fmt"

const cadmon = 31296

type meetingRoute struct {
	supplier, recipient, box int32
}

var meetings = map[int32]meetingRoute{
	11: {31256, 31371, 7231},
	12: {31258, 31378, 7232},
}

func (r meetingRoute) validate(q dwarfQuest, pages map[string]string) error {
	for npc, last := range map[int32]int{cadmon: 4, r.supplier: 3, r.recipient: 2} {
		for i := 1; i <= last; i++ {
			name := fmt.Sprintf("%d-%02d.htm", npc, i)
			if pages[name] == "" {
				return fmt.Errorf("quest %d missing %s", q.id, name)
			}
		}
		to := "02"
		if npc == cadmon {
			to = "03"
		}
		if !hasBypass(pages[fmt.Sprintf("%d-01.htm", npc)], fmt.Sprintf("Script %s %d-%s.htm", q.name, npc, to)) {
			return fmt.Errorf("quest %d missing link at %d", q.id, npc)
		}
	}
	return nil
}

func (x *dwarfStep) meeting(r meetingRoute) {
	x.page = ""
	page := func(i int) string { return fmt.Sprintf("%d-%02d.htm", x.n, i) }
	switch x.n {
	case cadmon:
		switch x.stage {
		case 0:
			if x.level < 74 {
				x.page = page(2)
				return
			}
			if x.action == page(3) {
				x.stage, x.page = 1, page(3)
			} else if x.action == "talk" {
				x.page = page(1)
			}
		case 1:
			if x.action == "talk" {
				x.page = page(4)
			}
		}
	case r.supplier:
		switch x.stage {
		case 1:
			if x.action == page(2) && !x.has(r.box) {
				x.swap(r.box)
				x.stage, x.page = 2, page(2)
			} else if x.action == "talk" {
				x.page = page(1)
			}
		case 2:
			if x.action == "talk" {
				x.page = page(3)
			}
		}
	case r.recipient:
		if x.stage == 2 {
			if x.action == page(2) {
				// Java takeItems tolerates a missing box. Cleanup removes registered
				// items in the same transaction as the one-time XP award.
				x.stage, x.page, x.xp = -1, page(2), 79761
			} else if x.action == "talk" {
				x.page = page(1)
			}
		}
	}
}
