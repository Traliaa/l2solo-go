package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (p *gamePack) loadDarkMysticPages(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests")
	_, a := os.Stat(filepath.Join(dir, darkWizardName))
	_, b := os.Stat(filepath.Join(dir, shillienName))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if !p.report.DarkFighters {
		return errors.New("dark mystics require DarkElfChange1 fighter pack")
	}
	pages := map[string]string{}
	for _, v := range []struct {
		id, max int
		extra   []string
	}{
		{30421, 19, []string{"02a"}}, {30415, 6, nil}, {30418, 4, nil}, {30419, 3, nil},
		{30330, 10, []string{"02a", "06a", "06b"}}, {30375, 8, nil}, {30377, 7, nil},
	} {
		name := darkWizardName
		if darkMysticNPC(int32(v.id)) == 413 {
			name = shillienName
		}
		for j := 1; j <= v.max; j++ {
			if v.id == 30421 && (j == 11 || j == 14 || j == 15) {
				continue
			}
			v.extra = append(v.extra, fmt.Sprintf("%02d", j))
		}
		for _, suffix := range v.extra {
			file := fmt.Sprintf("%d-%s.htm", v.id, suffix)
			html, err := pathHTML(filepath.Join(dir, name, file))
			if err != nil {
				return err
			}
			pages[file] = html
		}
	}
	for from, targets := range map[string][]string{
		"30421-01": {"05"}, "30421-05": {"07", "10", "13"}, "30421-17": {"07", "10", "13"},
		"30415-01": {"02"}, "30415-02": {"03"}, "30418-01": {"02"},
		"30330-01": {"05"}, "30330-05": {"06"}, "30330-06": {"06a"}, "30330-06a": {"06b"}, "30330-06b": {"06a"},
		"30377-01": {"02"}, "30375-01": {"02"}, "30375-02": {"03"}, "30375-03": {"04"},
	} {
		script := darkWizardScript
		npc, _, _ := strings.Cut(from, "-")
		if npc == "30330" || npc == "30375" || npc == "30377" {
			script = shillienScript
		}
		for _, target := range targets {
			if !hasBypass(pages[from+".htm"], script+npc+"-"+target+".htm") {
				return fmt.Errorf("missing dark mystic link on %s", from)
			}
		}
	}
	p.darkMysticPages = pages
	p.report.DarkMystics = true
	return nil
}
func (p *gamePack) enableDarkMystics(root string) error {
	for class, name := range map[int32]string{39: "DarkWizard", 42: "ShillienOracle"} {
		t, err := p.mysticTemplate(root, name, class)
		if err != nil {
			return err
		}
		if t == nil {
			return fmt.Errorf("missing %s", name)
		}
		p.classes[class] = *t
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			q := darkMysticNPC(id)
			if q == 0 {
				continue
			}
			if q == 413 {
				html, err := pathHTML(filepath.Join(root, "data", "scripts", "ai", "others", "HealerTrainer", fmt.Sprintf("%d.html", id)))
				if err != nil {
					return err
				}
				n.data.pages[0] = html
			}
			if !hasBypass(n.data.pages[0], "Script") {
				return fmt.Errorf("missing dark mystic menu %d", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != 7 {
		return fmt.Errorf("missing dark mystic spawns %v", seen)
	}
	return nil
}
