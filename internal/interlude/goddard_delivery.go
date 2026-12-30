// Adapted from Living Worlds CT0 0.1.27 Q00013_ParcelDelivery and Q00014_WhereaboutsOfTheArchaeologist. See NOTICE.
package interlude

import "fmt"

type goddardDelivery struct {
	sender, recipient, item, adena int32
}

// Rates.ini in 0.1.27 sets RateQuestRewardAdena to 1.
var deliveries = map[int32]goddardDelivery{
	13: {31274, 31539, 7263, 82656},
	14: {31263, 31538, 7253, 113228},
}

func (r goddardDelivery) validate(q dwarfQuest, pages map[string]string) error {
	for npc, last := range map[int32]int{r.sender: 2, r.recipient: 1} {
		for i := 0; i <= last; i++ {
			name := fmt.Sprintf("%d-%d.htm", npc, i)
			if pages[name] == "" {
				return fmt.Errorf("quest %d missing %s", q.id, name)
			}
		}
		cmd := fmt.Sprintf("Script %s %d-%d.htm", q.name, npc, last)
		if !hasBypass(pages[fmt.Sprintf("%d-0.htm", npc)], cmd) {
			return fmt.Errorf("quest %d missing link at %d", q.id, npc)
		}
	}
	return nil
}

func (x *dwarfStep) deliver(r goddardDelivery) {
	x.page = ""
	page := func(i int) string { return fmt.Sprintf("%d-%d.htm", x.n, i) }
	switch x.n {
	case r.sender:
		switch x.stage {
		case 0:
			if x.level < 74 {
				x.page = page(1)
				return
			}
			if x.action == "talk" {
				x.page = page(0)
			} else if x.action == page(2) && !x.has(r.item) {
				x.stage, x.page = 1, page(2)
				x.swap(r.item)
			}
		case 1:
			if x.action == "talk" {
				x.page = page(2)
			}
		}
	case r.recipient:
		if x.stage != 1 {
			return
		}
		if x.action == "talk" {
			x.page = page(0)
		} else if x.action == page(1) {
			// As in Java, takeItems tolerates a missing registered item.
			// cleanup removes any remaining copies together with the payout.
			x.stage, x.page = -1, page(1)
			x.delta[57] = r.adena
		}
	}
}
