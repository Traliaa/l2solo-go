package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	pr "l2solo/internal/interlude/profession"
)

type careerPack struct {
	wolf    *petTemplate
	rules   map[int]*pr.Rules
	sagas   map[int]pr.Saga
	scripts map[int]string
	pages   map[string]map[string]string
	summons map[int]*npcData
	dir     string
}

type career struct {
	trained   *trainedBeast
	farmMorph map[*npc]time.Time
	fights    map[*npc]scriptFight
	revival   wolfRevival
	pet       duelPet
	attack    duelAttack
	vars      map[int]map[string]int
	paid      map[string]bool
	worlds    map[int]map[string]any
	dialogs   map[int]pr.Dialog
	saga      pr.Trial
	timers    map[careerTimer]careerDeadline
	objects   map[*npc]int
	flags     map[*npc]int
}
type careerTimer struct {
	quest int
	name  string
}
type careerDeadline struct {
	due    time.Time
	repeat time.Duration
	source *npc
}

func (p *gamePack) loadCareers(root, dir string) error {
	if !p.report.PaladinTrials || !p.report.WizardQuest || p.catalog == nil || p.report.JSONFiles == 0 {
		return fmt.Errorf("professions require JSON, item catalog, Wizard and Paladin trials")
	}
	if err := p.loadGateZones(root); err != nil {
		return err
	}
	if err := p.bindProfessionTraining(root); err != nil {
		return err
	}
	c := &careerPack{nil, map[int]*pr.Rules{}, map[int]pr.Saga{}, map[int]string{}, map[string]map[string]string{}, map[int]*npcData{}, dir}
	wanted := map[int32]bool{}
	items := map[int]bool{8870: true, 6622: true, 7562: true}
	loadPages := func(script, path string) error {
		paths, err := filepath.Glob(filepath.Join(path, "*.htm*"))
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return fmt.Errorf("missing dialogs %s", script)
		}
		c.pages[script] = map[string]string{}
		for _, f := range paths {
			b, err := advancedHTML(f)
			if err != nil {
				return err
			}
			c.pages[script][filepath.Base(f)] = b
		}
		return nil
	}
	for id := 211; id <= 233; id++ {
		if id == 216 || id == 221 || id == 231 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(id)+".json"))
		if err != nil {
			return err
		}
		q, err := pr.ReadRules(b)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(q.Script, fmt.Sprintf("Q%05d_", id)) {
			return fmt.Errorf("wrong trial %d", id)
		}
		if err = loadPages(q.Script, filepath.Join(dir, strconv.Itoa(id))); err != nil {
			return err
		}
		c.rules[id] = &q
		c.scripts[id] = q.Script
		for _, ids := range [][]int{q.AddTalkId, q.AddAttackId, q.AddKillId} {
			for _, n := range ids {
				wanted[int32(n)] = true
			}
		}
		for _, n := range q.Summons {
			c.summons[n] = nil
		}
		for _, i := range q.RegisterQuestItems {
			items[i] = true
		}
	}
	for id := 70; id <= 98; id++ {
		files, err := filepath.Glob(filepath.Join(dir, "classes", fmt.Sprintf("Q%05d_*.java", id)))
		if err != nil || len(files) != 1 {
			return fmt.Errorf("missing saga %d", id)
		}
		raw, err := os.ReadFile(files[0])
		if err != nil {
			return err
		}
		q, err := pr.ParseSaga(id, raw)
		if err != nil {
			return err
		}
		script := strings.TrimSuffix(filepath.Base(files[0]), ".java")
		if err = loadPages(script, filepath.Join(dir, "sagas", script)); err != nil {
			return err
		}
		c.scripts[id] = script
		c.sagas[id] = q
		for _, v := range q.Item {
			if v > 0 {
				items[v] = true
			}
		}
		for i, n := range q.NPC {
			if i != 4 {
				wanted[int32(n)] = true
			} else {
				c.summons[n] = nil
			}
		}
		for _, n := range q.Mob {
			c.summons[n] = nil
		}
		parent := pr.Parent(q.From)
		for _, r := range pr.Routes(parent) {
			for _, i := range r.Proofs() {
				items[i] = true
			}
			if c.pages[r.Script()] == nil {
				if err = loadPages(r.Script(), filepath.Join(dir, r.Script())); err != nil {
					return err
				}
			}
		}
	}
	for _, n := range []int32{27214, 27215, 27216, 21646, 21647, 21648, 21649, 21650, 21651} {
		wanted[n] = true
	}
	if p.dwarves != nil && p.report.Warsmith && p.report.BountyHunter {
		if err := loadPages("farm", filepath.Join(dir, "631")); err != nil {
			return err
		}
		pages := c.pages["farm"]
		for _, v := range []string{"01", "02", "03", "03a", "04", "05", "06", "07"} {
			if pages["31537-"+v+".htm"] == "" {
				return fmt.Errorf("missing Tunatun page %s", v)
			}
		}
		if !hasBypass(pages["31537.html"], "Script") {
			return fmt.Errorf("missing Tunatun greeting")
		}
		p.dwarves.pages[631] = pages
		p.dwarves.talks[631] = map[int32]bool{31537: true}
		wanted[31366] = true
		wanted[31537] = true
		for _, base := range []int{21451, 21470, 21489} {
			wanted[int32(base)] = true
			for i := 1; i <= 18; i++ {
				c.summons[base+i] = nil
			}
		}
		for i := range 6 {
			c.summons[16013+i] = nil
			c.summons[21824+i] = nil
		}
		for _, item := range []int{6643, 6644, 7546, 4039, 4040, 4041, 4042, 4043, 4044} {
			items[item] = true
		}
	}
	for id := range c.summons {
		delete(wanted, int32(id))
		if c.summons[id] != nil {
			continue
		}
		lo := id / 100 * 100
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			return err
		}
		for _, n := range rows {
			if _, ok := c.summons[int(n.ID)]; ok {
				c.summons[int(n.ID)] = n
			}
		}
		if c.summons[id] == nil {
			return fmt.Errorf("missing summon %d", id)
		}
	}
	if p.dwarves != nil && p.report.Warsmith && p.report.BountyHunter {
		if err := c.loadFarmSupport(root); err != nil {
			return err
		}
	}
	for _, id := range []int{wolfScroll, 3391, 3415, 57, 1341, 1904, 1936, 1940, 1943, 1946, 2030, 2918, 2927, 3026, 3027, 3028, 3029} {
		items[id] = true
	}
	for i := range items {
		id := int32(i)
		if _, ok := p.defs[id]; ok {
			continue
		}
		d, err := p.readItem(root, id)
		if err != nil {
			return fmt.Errorf("profession item %d: %w", i, err)
		}
		p.defs[id] = d
	}
	if err := p.appendProfessionSpawns(root, wanted); err != nil {
		return err
	}
	elements, err := readElementalTable(root)
	if err != nil {
		return err
	}
	for _, d := range c.summons {
		if err := elements.bind(d); err != nil {
			return err
		}
	}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if err := elements.bind(n.data); err != nil {
				return err
			}
			delete(wanted, n.data.ID)
		}
	}
	delete(wanted, 20279)
	if len(wanted) != 0 {
		return fmt.Errorf("missing profession spawns %v", wanted)
	}
	if p.wolf == nil {
		w := &wolfPack{}
		if err := p.loadPet(root, collarID, 12077, 15, "12077_Wolf.xml.json", &w.petTemplate); err != nil {
			return err
		}
		c.wolf = &w.petTemplate
	}
	w := c.wolf
	if p.wolf != nil {
		w = &p.wolf.petTemplate
	}
	pets := []*petTemplate{w}
	if p.wing != nil {
		for i := range p.wing.pets {
			pets = append(pets, &p.wing.pets[i])
		}
	}
	for _, w := range pets {
		if w.previous["exp"] <= 0 || w.previous["exp"] >= w.stats["exp"] || w.stats["next"] <= w.stats["exp"] || w.previous["org_hp"] <= 0 {
			return fmt.Errorf("invalid pet XP thresholds for %d", w.controlID)
		}
	}
	if err := p.loadCareerPetGear(root); err != nil {
		return err
	}
	if err := p.loadPetCommands(root, pets); err != nil {
		return err
	}
	if p.dots == nil {
		if err := p.readMonsterDots(root); err != nil {
			return err
		}
	}
	if err := p.loadPetFood(root, pets); err != nil {
		return err
	}
	if err := p.loadWolfScroll(root); err != nil {
		return err
	}
	p.report.ProfessionTrials = len(c.rules)
	p.report.ProfessionSagas = len(c.sagas)
	p.careers = c
	return nil
}

func (s *play) careerQuests() []int {
	var list []int
	class := int(s.selected.ClassID)
	for _, r := range pr.Routes(class) {
		for _, id := range r.Quests {
			if !slices.Contains(list, id) {
				list = append(list, id)
			}
		}
	}
	for id, q := range s.game.careers.sagas {
		if q.From == class {
			list = append(list, id)
		}
	}
	return list
}
