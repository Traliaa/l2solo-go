package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// CT0 0.1.27 ElfHumanWizardChange2. The master's pages are a separate
// namespace from Q00214, which also uses 30115-02.htm at Jurek.
var necromancer = fighterStep{
	parent: 11, class: 13, level: 40, coupon: 8870,
	tree: "2ndClass/Necromancer.xml", script: "ElfHumanWizardChange2",
	proofs: []int32{2674, 2734, 3307}, masters: []int32{30115, 30174, 30176, 30694, 30854, 31331, 31755, 31996},
	first: 2, low: 26,
}

func (p *gamePack) loadNecromancer(root, dir string) error {
	step := necromancer
	path := filepath.Join(dir, "scripts/village_master", step.script)
	// Keep older private packs usable until their class menu has been supplied.
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := p.loadFighterTree(filepath.Join(root, "data/stats/players"), step); err != nil {
		return fmt.Errorf("necromancer: %w", err)
	}
	pages := map[string]string{}
	for _, num := range []int{2, 6, 7, 8, 19, 20, 21, 26, 27, 28, 29} {
		name := fmt.Sprintf("30115-%02d.htm", num)
		page, err := advancedHTML(filepath.Join(path, name))
		if err != nil {
			return err
		}
		pages[name] = page
	}
	if !hasBypass(pages["30115-02.htm"], "Script "+step.script+" 30115-06.htm") || !hasBypass(pages["30115-06.htm"], "Script "+step.script+" 13") {
		return fmt.Errorf("missing Necromancer action")
	}
	seen := map[int32]bool{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			if !slices.Contains(step.masters, id) {
				continue
			}
			seen[id] = true
			if hasBypass(n.data.pages[0], "Script "+step.script) {
				continue
			}
			page, err := advancedHTML(filepath.Join(dir, "html/villagemaster", fmt.Sprintf("%d.htm", id)))
			if err != nil {
				return err
			}
			if !hasBypass(page, "Script "+step.script) || id == 30115 && !hasBypass(page, "Script") {
				return fmt.Errorf("invalid wizard master %d", id)
			}
			if n.data.pages == nil {
				n.data.pages = map[int]string{}
			}
			n.data.pages[0] = page
		}
	}
	if !seen[30115] {
		return fmt.Errorf("missing Jurek")
	}
	p.advanced.wizardPages = pages
	return nil
}

func (s *play) necromancerDialog(cmd string) error {
	n := s.serviceNPC()
	step := necromancer
	if n == nil || !s.ownsCharacter() || n != s.pageSource || !slices.Contains(step.masters, n.data.ID) || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	pages := s.game.advanced.wizardPages
	arg := strings.TrimPrefix(cmd, "Script "+step.script)
	class := s.selected.ClassID
	page := step.first
	switch arg {
	case "":
		switch class {
		case 11, 13:
		case 10, 15, 25, 29:
			page = 19
		default:
			page = 20
		}
	case " 30115-02.htm", " 30115-06.htm", " 30115-07.htm", " 30115-08.htm":
		if class != 11 && class != 13 {
			return s.send(packet{37})
		}
		return s.showPage(n, pages[arg[1:]])
	case " 13":
		if s.page != pages["30115-06.htm"] {
			return s.send(packet{37})
		}
		switch class {
		case 13:
			page = 21
		case 11:
			var err error
			page, err = s.attemptPromotion(step)
			if err != nil {
				return s.exchangeResult(err)
			}
		default:
			return s.send(packet{37})
		}
	default:
		return s.send(packet{37})
	}
	return s.showPage(n, pages[fmt.Sprintf("30115-%02d.htm", page)])
}
