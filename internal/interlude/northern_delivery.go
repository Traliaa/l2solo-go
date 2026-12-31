// Adapted from CT0 0.1.27 Q00112_WalkOfFate and Q00113_StatusOfTheBeaconTower. See NOTICE.
package interlude

import "fmt"

type northernRoute struct{ sender, recipient, level, adena, reward, parcel int32 }

var northernRoutes = map[int32]northernRoute{
	112: {30572, 32017, 20, 4665, 956, 0},
	113: {31979, 32016, 40, 21578, 0, 8086},
}

func northernQuest(id int32) bool {
	_, ok := northernRoutes[id]
	return ok || id == 114 || id >= 119 && id <= 121 || id == 619 || id == 620
}

func (p *gamePack) loadNorthern(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	if q.id >= 119 {
		return p.loadPavelRegion(root, q, pages, extra)
	}
	if q.id == 114 {
		return p.loadManager(root, q, pages, extra)
	}
	r := northernRoutes[q.id]
	for _, id := range []int32{r.sender, r.recipient} {
		extra[id] = true
		if !hasBypass(pages[wolfFile(id, 1)], "Script "+q.name+" "+wolfFile(id, 2)) || pages[wolfFile(id, 2)] == "" {
			return fmt.Errorf("quest %d missing link at %d", q.id, id)
		}
	}
	if pages[wolfFile(r.sender, 0)] == "" || pages[wolfFile(r.sender, 3)] == "" {
		return fmt.Errorf("quest %d missing sender pages", q.id)
	}
	return p.northernItems(root, r.reward, r.parcel)
}
func (p *gamePack) northernItems(root string, ids ...int32) error {
	for _, id := range ids {
		if _, ok := p.defs[id]; id == 0 || ok {
			continue
		}
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = d
	}
	return nil
}

func (x *dwarfStep) northernDelivery() {
	r := northernRoutes[x.q]
	x.page = ""
	talk := x.action == "talk"
	event := wolfFile(x.n, 2)
	switch {
	case x.stage == 0 && x.n == r.sender:
		if x.level < r.level {
			x.page = wolfFile(x.n, 0)
			return
		}
		if talk {
			x.page = wolfFile(x.n, 1)
		} else if x.action == event && (r.parcel == 0 || !x.has(r.parcel)) {
			x.stage, x.page = 1, event
			if r.parcel != 0 {
				x.swap(r.parcel)
			}
		}
	case x.stage == 1 && x.n == r.sender && talk:
		x.page = wolfFile(x.n, 3)
	case x.stage == 1 && x.n == r.recipient:
		if talk {
			x.page = wolfFile(x.n, 1)
		} else if x.action == event {
			x.stage, x.page = -1, event
			x.delta[57] = r.adena
			if r.reward != 0 {
				x.swap(r.reward)
			}
		}
	}
}

func (s *play) moiraProfession() bool {
	if !s.game.report.OrcPaths {
		return false
	}
	switch s.selected.ClassID {
	case 44:
		return s.journal[415] == 20
	case 49, 50:
		return s.game.report.ShamanScavenger && s.journal[416] >= 12 && s.journal[416] <= 21
	}
	return false
}
