// CT0 0.1.27 ElfHumanFighterChange1/2 and classSkillTree. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

func promotedFighter(class int32) bool {
	switch class {
	case 1, 4, 5, 6, 7, 19, 22, 32, 35, 45, 47, 54, 55, 56, 57, 117, 118:
		return true
	}
	return false
}

type fighterStep struct {
	parent, class, level, coupon int32
	tree, script                 string
	proofs, masters              []int32
	first, low                   int
}

var fighterSteps = []fighterStep{
	{0, 4, 20, 8869, "1stClass/HumanKnight.xml", "ElfHumanFighterChange1", []int32{1161}, []int32{30066, 30288, 30373, 32094}, 1, 25},
	{4, 5, 40, 8870, "2ndClass/Paladin.xml", "ElfHumanFighterChange2", []int32{2633, 2734, 2820}, []int32{30109, 30187, 30689, 30849, 30900, 31276, 31321, 31965}, 9, 48},
}

type fighterMenu struct {
	fighterStep
	root  string
	pages map[string]string
}

func (p *gamePack) loadFighters(root string) error {
	dir := filepath.Join(root, "data", "stats", "players")
	// The pinned manifest already verifies both trees under extra. Older
	// JSON releases contain them but have no fighter scripts.
	if p.report.JSONFiles > 0 {
		for _, step := range fighterSteps {
			_, err := os.Stat(filepath.Join(root, "data", "scripts", "village_master", step.script))
			if err == nil {
				return p.installFighters(root, dir)
			}
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	missing := 0
	for _, step := range fighterSteps {
		if _, err := os.Stat(definitionPath(filepath.Join(dir, "skillTrees", step.tree))); errors.Is(err, os.ErrNotExist) {
			missing++
		} else if err != nil {
			return err
		}
	}
	if missing == len(fighterSteps) {
		return nil
	}
	if missing != 0 {
		return errors.New("partial fighter trees")
	}
	return p.installFighters(root, dir)
}
func (p *gamePack) installFighters(root, dir string) error {
	if p.experience == nil || p.experience.Max <= 40 || p.mods == nil || p.defs == nil || p.kits == nil {
		return errors.New("incomplete fighter pack")
	}
	// A returning fighter may carry any of the six marks, trophy stacks or coins.
	if err := p.loadKnightItems(root); err != nil {
		return err
	}
	p.fighters = make(map[int32]fighterMenu)
	for _, step := range fighterSteps {
		if err := p.loadFighterTree(dir, step); err != nil {
			return fmt.Errorf("%s: %w", step.tree, err)
		}
		for _, id := range append(slices.Clone(step.proofs), step.coupon) {
			def, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			if def.slot != -1 || id == step.coupon && !def.stackable {
				return fmt.Errorf("invalid promotion item %d", id)
			}
			p.defs[id] = def
		}
		for _, id := range step.masters {
			menu, err := step.menu(filepath.Join(root, "data"), id)
			if err != nil {
				return err
			}
			p.fighters[id] = menu
		}
	}
	return nil
}

func (p *gamePack) loadFighterTree(dir string, step fighterStep) error {
	return p.loadClassTree(dir, step, "")
}
func (p *gamePack) loadClassTree(dir string, step fighterStep, templateFile string) error {
	var doc struct {
		Trees []struct {
			Type   string       `xml:"type,attr"`
			Class  *int32       `xml:"classId,attr"`
			Parent *int32       `xml:"parentClassId,attr"`
			Skills []skillLearn `xml:"skill"`
		} `xml:"skillTree"`
	}
	if p.report.JSONFiles > 0 {
		raw, err := os.ReadFile(filepath.Join(dir, "..", "..", "..", "extra", "stats", "players", "skillTrees", step.tree+".json"))
		if err != nil {
			return err
		}
		if err = gamedata.DecodeDefinition(raw, &doc); err != nil {
			return err
		}
	} else if err := readDataXML(filepath.Join(dir, "skillTrees", step.tree), &doc); err != nil {
		return err
	}
	if len(doc.Trees) != 1 {
		return errors.New("expected one fighter tree")
	}
	tree := doc.Trees[0]
	parent, ok := p.classes[step.parent]
	if !ok || tree.Type != "classSkillTree" || tree.Class == nil || *tree.Class != step.class || tree.Parent == nil || *tree.Parent != step.parent || len(tree.Skills) == 0 {
		return errors.New("wrong fighter class or parent")
	}
	var base templateXML
	if templateFile == "" {
		if err := readDataXML(filepath.Join(dir, "templates", step.tree), &base); err != nil {
			return err
		}
	} else {
		raw, err := os.ReadFile(templateFile)
		if err != nil {
			return err
		}
		if err = gamedata.DecodeDefinition(raw, &base); err != nil {
			return err
		}
	}
	if base.Class == nil || *base.Class != step.class {
		return errors.New("wrong fighter template")
	}
	t, err := base.build(template{class: step.class, race: parent.race}, p.experience.Max)
	if err != nil {
		return err
	}
	if err = t.applyStatMods(p.mods); err != nil {
		return err
	}
	t.points = nil
	t.curve = p.experience
	t.skills = slices.Clone(parent.skills)
	t.unlocks = slices.Clone(parent.unlocks)
	t.training = slices.Clone(parent.training)
	seen := map[[2]int32]bool{}
	for _, v := range t.training {
		seen[[2]int32{v.ID, v.Level}] = true
	}
	defs := map[int32]skillDefinition{}
	for _, v := range tree.Skills {
		key := [2]int32{v.ID, v.Level}
		if seen[key] || v.ID <= 0 || v.Level <= 0 || v.Required < step.level || v.Cost < 0 {
			return fmt.Errorf("invalid fighter rank %v", key)
		}
		seen[key] = true
		// Keep the entire tree. Only resolved ranks can be offered or restored.
		switch v.ID {
		case 147, 153, 217, 232, 318, 322:
			if !v.NPC || v.Auto || len(v.Books) != 0 || v.Cost == 0 || step.class == 4 && (v.ID == 318 || v.ID == 322) {
				return fmt.Errorf("unexpected fighter training %v", key)
			}
			if _, ok := defs[v.ID]; !ok {
				lo := v.ID / 100 * 100
				var batch struct {
					Skills []skillDefinition `xml:"skill"`
				}
				if err := readDataXML(filepath.Join(dir, "..", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &batch); err != nil {
					return err
				}
				for _, d := range batch.Skills {
					defs[d.ID] = d
				}
			}
			d := defs[v.ID]
			if d.ID != v.ID {
				return fmt.Errorf("missing fighter skill %d", v.ID)
			}
			d.DisplayID, d.DisplayLevel = v.ID, v.Level
			if err := d.resolve(); err != nil {
				return err
			}
			v.Def = d
		}
		p.report.FighterRanks++
		if v.Def.ID != 0 {
			p.report.FighterTrainable++
		}
		t.training = append(t.training, v)
	}
	p.classes[step.class] = t
	return nil
}

func (step fighterStep) menu(dir string, id int32) (fighterMenu, error) {
	master := npcData{ID: id, Type: "VillageMaster"}
	if err := master.loadPages(dir); err != nil {
		return fighterMenu{}, err
	}
	m := fighterMenu{step, master.pages[0], map[string]string{}}
	if !strings.Contains(m.root, `"bypass Script `+step.script+`"`) {
		return m, fmt.Errorf("missing class menu %d", id)
	}
	pages := []int{1, 5, 6, 7, 25, 26, 27, 28}
	if step.class == 5 {
		pages = []int{9, 10, 11, 12, 48, 49, 50, 51}
		id = 30109
	}
	for _, num := range pages {
		name := fmt.Sprintf("%d-%02d.htm", id, num)
		b, err := os.ReadFile(filepath.Join(dir, "scripts", "village_master", step.script, name))
		if err != nil {
			return m, err
		}
		if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) {
			return m, fmt.Errorf("invalid fighter page %s", name)
		}
		m.pages[name] = string(b)
	}
	return m, nil
}

func (m fighterMenu) firstFighterChoice(id, class int32) string {
	start, choice := 1, 5
	if class == 19 {
		start, choice = 11, 12
	} else if class == 22 {
		start, choice = 11, 15
	} else if class != 4 {
		return ""
	}
	script := "Script " + m.script
	from := fmt.Sprintf("%d-%02d.htm", id, start)
	to := fmt.Sprintf("%d-%02d.htm", id, choice)
	if m.class != 4 || !hasBypass(m.root, script) || !hasBypass(m.pages[from], script+" "+to) ||
		!hasBypass(m.pages[to], script+" "+strconv.Itoa(int(class))) {
		return ""
	}
	return to
}

// Menu files alone do not guarantee that a player can use the transfer.
// Accept any of the original shared masters with a complete dialog path.
func (p *gamePack) checkKnightTransfers() error {
	human, elf := p.knightPages == nil, !p.report.ElvenPaths
	if human && elf {
		return nil
	}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			m, ok := p.fighters[id]
			if !ok || m.class != 4 || n.data.Type != "VillageMasterFighter" {
				continue
			}
			human = human || m.firstFighterChoice(id, 4) != ""
			elf = elf || m.firstFighterChoice(id, 19) != ""
			if human && elf {
				return nil
			}
		}
	}
	return fmt.Errorf("missing first knight transfer: human=%t elf=%t", !human, !elf)
}

func (s *play) fighterAction(cmd string) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || n.id != s.master || n.id != s.target || n.data.Type != "VillageMasterFighter" || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	m, ok := s.game.fighters[n.data.ID]
	script, arg, _ := strings.Cut(strings.TrimPrefix(cmd, "Script "), " ")
	if !ok || script != m.script {
		return s.send(packet{37})
	}
	if m.class == 4 && s.game.report.ElvenPaths && s.selected.ClassID == 18 {
		if arg == "22" {
			m.fighterStep = elfScoutPath
		} else {
			m.fighterStep = elfKnightPath
		}
	}
	if s.selected.ClassID != m.parent {
		return s.send(packet{37})
	}
	id := n.data.ID
	if m.class == 4 && s.game.report.FighterPaths {
		switch arg {
		case "1":
			m.fighterStep = warriorPath
		case "7":
			m.fighterStep = roguePath
		}
	}
	if m.class == 5 {
		id = 30109
		if s.game.advanced != nil && arg == "6" {
			m.fighterStep = darkAvenger
		}
	}
	page := m.first
	switch arg {
	case "":
	case strconv.Itoa(int(m.class)):
		var err error
		page, err = s.attemptPromotion(m.fighterStep)
		if err != nil {
			return s.exchangeResult(err)
		}
	default:
		return s.showPage(n, m.pages[arg])
	}
	return s.showPage(n, m.pages[fmt.Sprintf("%d-%02d.htm", id, page)])
}

func (s *play) attemptPromotion(step fighterStep) (int, error) {
	proof := true
	for _, item := range step.proofs {
		proof = proof && s.count(item) > 0
	}
	if s.base().level < step.level {
		if !proof {
			return step.low + 1, nil
		}
		return step.low, nil
	}
	if !proof {
		return step.low + 3, nil
	}
	return step.low + 2, s.promoteFighter(step)
}

func (s *play) applyPromotion(ctx context.Context, q *storage.Queries, step fighterStep) error {
	id := s.selected.ObjectID
	changed, e := q.PromoteFighter(ctx, storage.PromoteFighterParams{OwnerName: s.user, ObjectID: id, PreviousClass: step.parent, NextClass: step.class, MinXp: s.game.experience.ToLevel[step.level]})
	if e != nil {
		return e
	}
	if changed != 1 {
		return errRefused
	}
	for _, item := range step.proofs {
		removed, e := q.ConsumeFighterProof(ctx, storage.ConsumeFighterProofParams{OwnerName: s.user, ObjectID: id, ItemID: item})
		if e != nil {
			return e
		}
		// CT0 village masters call takeItems(..., -1) for each proof.
		// Consume all matching unequipped stacks, require at least one.
		if removed == 0 {
			return errRefused
		}
	}
	return s.give(ctx, q, step.coupon, 15)
}

func (s *play) promoteFighter(step fighterStep) error {
	if step.level == 40 && s.game.classes[step.class].class != step.class {
		return errRefused
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		return s.applyPromotion(ctx, q, step)
	})
	if err != nil {
		return err
	}
	s.selected.ClassID = step.class
	if s.knight != nil {
		s.knight.promoted(step.class)
	}
	s.game.mu.Lock()
	s.actor.profession = step.class
	s.game.mu.Unlock()
	s.npcMenu = npcMenu{}
	return s.send(s.info(), s.bag().list(0), s.base().skillList())
}

func (p *gamePack) loadKnightItems(root string) error {
	for _, r := range [][2]int32{{1162, 1179}, {1271, 1271}} {
		batch, err := p.itemBatch(root, r[0])
		if err != nil {
			return err
		}
		for id := r[0]; id <= r[1]; id++ {
			d, err := batch.lookup(root, id)
			if err != nil {
				return err
			}
			if d.kind != 4 || d.category != 3 || !d.stackable || !d.noSale || d.slot != -1 {
				return fmt.Errorf("invalid quest 402 item %d", id)
			}
			p.defs[id] = d
		}
	}
	return nil
}
