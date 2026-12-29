// Adapted from CT0 DwarfBlacksmithChange2. See NOTICE.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const bountyScript = "Script DwarfWarehouseChange2"
const warsmithScript = "Script DwarfBlacksmithChange2"

var warsmithPath = fighterStep{
	parent: 56, class: 57, level: 40, coupon: 8870, tree: "2ndClass/Warsmith.xml",
	proofs:  []int32{3119, 3238, 2867},
	masters: []int32{30512, 30677, 30687, 30847, 30897, 31272, 31317, 31961},
}

var bountyPath = fighterStep{
	parent: 54, class: 55, level: 40, coupon: 8870, tree: "2ndClass/BountyHunter.xml",
	proofs:  []int32{3119, 3238, 2809},
	masters: []int32{30511, 30676, 30685, 30845, 30894, 31269, 31314, 31958},
}

func (p *gamePack) loadWarsmith(root string) error {
	if err := p.loadDwarfSecond(root, warsmithPath, warsmithScript, &p.warsmith, &p.report.Warsmith); err != nil {
		return err
	}
	if err := p.loadDwarfSecond(root, bountyPath, bountyScript, &p.bounty, &p.report.BountyHunter); err != nil {
		return err
	}
	if p.report.BountyHunter && p.report.Warsmith {
		for _, step := range []fighterStep{{parent: 55, class: 117, level: 76, tree: "3rdClass/FortuneSeeker.xml"}, {parent: 57, class: 118, level: 76, tree: "3rdClass/Maestro.xml"}} {
			if err := p.loadFighterTree(filepath.Join(root, "data/stats/players"), step); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *gamePack) loadDwarfSecond(root string, path fighterStep, script string, pages *[13]string, enabled *bool) error {
	dir := filepath.Join(root, "data/scripts/village_master", script[len("Script "):])
	base := fmt.Sprint(path.masters[0])
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if !p.report.Artisan || p.report.JSONFiles == 0 {
		return fmt.Errorf("class dwarf promotion requires the Artisan JSON pack")
	}
	if err := p.loadFighterTree(filepath.Join(root, "data/stats/players"), path); err != nil {
		return err
	}
	for i := 1; i <= 12; i++ {
		html, err := pathHTML(filepath.Join(dir, fmt.Sprintf(base+"-%02d.htm", i)))
		if err != nil {
			return err
		}
		pages[i] = html
	}
	for page, actions := range map[int][]string{2: {base + "-03.htm"}, 3: {base + "-04.htm", fmt.Sprint(path.class)}, 4: {base + "-05.htm", base + "-03.htm"}, 5: {base + "-03.htm"}} {
		for _, a := range actions {
			if !hasBypass(pages[page], script+" "+a) {
				return fmt.Errorf("missing dwarf promotion link %d/%s", page, a)
			}
		}
	}
	seen := map[int32]bool{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if !slices.Contains(path.masters, n.data.ID) {
				continue
			}
			if err := n.data.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"); err != nil {
				return err
			}
			if hasBypass(n.data.pages[0], script) {
				seen[n.data.ID] = true
			}
		}
	}
	if len(seen) != len(path.masters) {
		return fmt.Errorf("incomplete dwarf promotion menus %v", seen)
	}
	for _, id := range append(slices.Clone(path.proofs), path.coupon) {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if d.slot != -1 || id == path.coupon && !d.stackable {
			return fmt.Errorf("invalid dwarf promotion item %d", id)
		}
		if id != path.coupon {
			d.noSale = true
		}
		p.defs[id] = d
	}
	*enabled = true
	return nil
}

func (s *play) dwarfSecond(cmd string, path fighterStep, script string, pages [13]string) error {
	base := fmt.Sprint(path.masters[0])
	n := s.serviceNPC()
	if !s.ownsCharacter() || n == nil || n != s.pageSource || n.id != s.target || !slices.Contains(path.masters, n.data.ID) || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	show := func(page int) error { return s.showPage(n, pages[page]) }
	switch cmd {
	case script:
		switch s.selected.ClassID {
		case 117, 118:
			if path.class == 55 && s.selected.ClassID == 118 {
				return show(7)
			}
			return show(1)
		case path.parent, path.class:
			return show(2)
		case 53:
			return show(6)
		default:
			return show(7)
		}
	case script + " " + base + "-03.htm":
		return show(3)
	case script + " " + base + "-04.htm":
		return show(4)
	case script + " " + base + "-05.htm":
		return show(5)
	case script + fmt.Sprint(" ", path.class):
		if s.selected.ClassID == path.class {
			return show(8)
		}
		if s.selected.ClassID != path.parent {
			return s.send(packet{37})
		}
		complete := true
		for _, id := range path.proofs {
			complete = complete && s.count(id) > 0
		}
		if s.base().level < path.level {
			if complete {
				return show(9)
			}
			return show(10)
		}
		if !complete {
			return show(12)
		}
		if err := s.promoteFighter(path); err != nil {
			return s.exchangeResult(err)
		}
		return show(11)
	}
	return s.send(packet{37})
}
