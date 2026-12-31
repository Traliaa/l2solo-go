// Adapted from the supplied CT0 0.1.27 Q00419 and pet data. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"l2solo/internal/gamedata"
)

const (
	wolfName   = "Q00419_GetAPet"
	wolfScript = "Script " + wolfName + " "
	collarID   = 2375
)

type wolfPack struct {
	correct [14]int32
	pages   map[string]string
	petTemplate
}

// PetLevelData reads these as Java floats, before applying stat modifiers.
type petBase struct{ hp, attack, defence, magic, mDef float64 }
type petTemplate struct {
	summon             *summonSpec
	commands           map[uint32]petCommand
	food, hungry, feed int32
	base               []petBase
	levels             []map[string]int32
	controlID          int32
	npc                *npcData
	stats              map[string]int32
	previous           map[string]int32
}

var wolfHunts = map[int32]int32{
	20103: 0, 20106: 0, 20108: 0, 20460: 1, 20308: 1, 20466: 1, 20025: 2, 20105: 2, 20034: 2, 20474: 3, 20476: 3, 20478: 3, 20403: 4, 20508: 4,
}

func wolfExtra(id int32) bool {
	_, ok := wolfHunts[id]
	return ok && id != 20466 && id != 20476 && id != 20478 && id != 20403 && id != 20508
}
func wolfFile(id, page int32) string { return fmt.Sprintf("%d-%02d.htm", id, page) }

var wolfMenus = map[int32]string{30731: "petmanager", 30072: "guard", 30091: "merchant", 30256: "teleporter"}

func (p *gamePack) loadWolf(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests", wolfName)
	_, a := os.Stat(dir)
	_, b := os.Stat(filepath.Join(root, "data", "html", "petmanager", "30731.htm"))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if p.defs == nil || p.geo == nil {
		return errors.New("quest 419 requires initial equipment and geodata")
	}
	if !p.report.ShamanScavenger || !p.report.ElvenMystics {
		return errors.New("quest 419 requires all five starting territories")
	}
	w := &wolfPack{pages: map[string]string{}}
	for id, last := range map[int32]int32{30731: 33, 30072: 2, 30091: 2, 30256: 3} {
		for j := int32(1); j <= last; j++ {
			if j > 16 && j < 20 {
				continue
			}
			file := wolfFile(id, j)
			h, err := pathHTML(filepath.Join(dir, file))
			if err != nil {
				return err
			}
			if j >= 20 && (strings.Count(h, wolfScript+"right\"") != 1 || strings.Count(h, wolfScript+"wrong\"") != 4) {
				return fmt.Errorf("invalid wolf question %s", file)
			}
			if j >= 20 {
				// Keep correctness server-side and bind the answer to the current question.
				for i := int32(1); i <= 5; i++ {
					right, wrong := strings.Index(h, wolfScript+"right"), strings.Index(h, wolfScript+"wrong")
					key := "wrong"
					if right >= 0 && (wrong < 0 || right < wrong) {
						key = "right"
						w.correct[j-20] = i
					}
					h = strings.Replace(h, wolfScript+key, wolfScript+wolfAnswer(j-20, i), 1)
				}
			}
			if j >= 20 {
				for i := int32(1); i <= 5; i++ {
					if !hasBypass(h, wolfScript+wolfAnswer(j-20, i)) {
						return fmt.Errorf("missing answer %s/%d", file, i)
					}
				}
			}
			w.pages[file] = h
		}
	}
	for from, to := range map[string]string{"30731-02.htm": "30731-03.htm", "30731-03.htm": "task", "30731-11.htm": "30731-12.htm", "30731-13.htm": "test", "30072-01.htm": "30072-02.htm", "30091-01.htm": "30091-02.htm", "30256-01.htm": "30256-02.htm", "30256-02.htm": "30256-03.htm"} {
		if !hasBypass(w.pages[from], wolfScript+to) {
			return fmt.Errorf("missing wolf link %s", from)
		}
	}
	for id := int32(3417); id <= 3427; id++ {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		if d.category != 3 || !d.stackable || d.slot != -1 {
			return fmt.Errorf("bad wolf quest item %d", id)
		}
		d.noSale = true
		p.defs[id] = d
	}
	if err := p.loadPet(root, collarID, 12077, 15, "12077_Wolf.xml.json", &w.petTemplate); err != nil {
		return err
	}
	p.wolf = w
	p.report.GetAPet = true
	return nil
}
func (p *gamePack) checkWolf(root string) error {
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			if seen[id] {
				continue
			}
			if folder, ok := wolfMenus[id]; ok {
				if err := n.data.loadPagesFrom(filepath.Join(root, "data"), folder); err != nil {
					return err
				}
				if !hasBypass(n.data.pages[0], "Script") {
					return fmt.Errorf("missing wolf menu %d", id)
				}
			}
			seen[id] = true
		}
	}
	for id := range wolfMenus {
		if !seen[id] {
			return fmt.Errorf("missing wolf NPC %d", id)
		}
	}
	for id := range wolfHunts {
		if !seen[id] {
			return fmt.Errorf("missing wolf hunt %d", id)
		}
	}
	return nil
}

func (p *gamePack) loadPet(root string, control, npcID, start int32, file string, w *petTemplate) error {
	baby := control >= 6648 && control <= 6650
	kind := "Pet"
	if baby {
		kind = "BabyPet"
	}
	w.controlID = control
	w.stats = map[string]int32{}
	d, err := p.readItem(root, control)
	if err != nil {
		return err
	}
	if d.stackable || d.slot != -1 || d.kind != 4 || d.handler != "SummonItems" || d.shotSkill != 2046 {
		return errors.New("bad pet control item")
	}
	p.defs[control] = d
	rows, err := readXMLNPCBatch(filepath.Join(root, "data", "stats", "npcs", fmt.Sprintf("%05d-%05d.xml", npcID/100*100, npcID/100*100+99)))
	if err != nil {
		return err
	}
	for _, n := range rows {
		if n.ID == npcID && n.Type == kind && n.Level == start {
			w.npc = n
		}
	}
	if w.npc == nil {
		return errors.New("missing pet NPC")
	}
	raw, err := os.ReadFile(filepath.Join(root, "extra", "stats", "pets", file))
	if err != nil {
		return err
	}
	type petSet struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"val,attr"`
	}
	var doc struct {
		Pets []struct {
			ID     int32    `xml:"id,attr"`
			Item   int32    `xml:"itemId,attr"`
			Sets   []petSet `xml:"set"`
			Levels []struct {
				Level int32    `xml:"level,attr"`
				Sets  []petSet `xml:"set"`
			} `xml:"stats>stat"`
		} `xml:"pet"`
	}
	if err = gamedata.DecodeDefinition(raw, &doc); err != nil {
		return err
	}
	if len(doc.Pets) != 1 || doc.Pets[0].ID != npcID || doc.Pets[0].Item != control {
		return errors.New("invalid collar link")
	}
	for _, attr := range doc.Pets[0].Sets {
		if (baby || control == collarID || control >= 3500 && control <= 3502) && (attr.Name == "food" || attr.Name == "hungry_limit") {
			v, err := strconv.ParseInt(attr.Value, 10, 32)
			if err != nil {
				return err
			}
			if attr.Name == "food" {
				w.food = int32(v)
			} else {
				w.hungry = int32(v)
			}
		}
		if attr.Name == "load" {
			v, e := strconv.ParseInt(attr.Value, 10, 32)
			if e != nil {
				return e
			}
			w.stats["load"] = int32(v)
		}
	}
	// Striders use the full CT0 stat table, including float bases for career combat.
	strider := control >= 4422 && control <= 4424
	if !baby && !strider && control != collarID && (control < 3500 || control > 3502) {
		if control == manacles {
			start = 1
		}
		last := start
		if control != collarID {
			last = 80
		}
		w.levels = make([]map[string]int32, last+2)
		for _, level := range doc.Pets[0].Levels {
			if level.Level < start || level.Level > last+1 {
				continue
			}
			values := map[string]int32{"load": w.stats["load"]}
			for _, attr := range level.Sets {
				v, e := strconv.ParseFloat(attr.Value, 64)
				if e != nil {
					return e
				}
				values[attr.Name] = int32(v)
			}
			w.levels[level.Level] = values
		}
		for l := start; l <= last; l++ {
			a := w.levels[l]
			if a == nil || w.levels[l+1]["exp"] <= a["exp"] {
				return fmt.Errorf("invalid pet XP %d/%d", control, l)
			}
			a["next"] = w.levels[l+1]["exp"]
			for _, key := range []string{"load", "exp", "next", "org_hp", "org_mp", "max_meal", "org_pattack", "org_mattack", "org_pdefend", "org_mdefend", "soulshot_count", "spiritshot_count"} {
				if a[key] <= 0 {
					return fmt.Errorf("invalid pet stat %s", key)
				}
			}
		}
		w.stats = w.levels[start]
		return nil
	}
	if p.experience == nil || p.experience.PetMax <= int(start) || p.experience.PetMax > len(doc.Pets[0].Levels) {
		return errors.New("invalid pet experience limit")
	}
	// Last entry is the exclusive XP boundary, never a playable level.
	w.levels = make([]map[string]int32, p.experience.PetMax+1)
	w.base = make([]petBase, len(w.levels))
	for _, level := range doc.Pets[0].Levels {
		if level.Level >= int32(len(w.levels)) {
			continue
		}
		if level.Level < 1 || w.levels[level.Level] != nil {
			return errors.New("invalid pet level")
		}
		stats := map[string]int32{"load": w.stats["load"]}
		w.levels[level.Level] = stats
		for _, attr := range level.Sets {
			v, e := strconv.ParseFloat(attr.Value, 64)
			if e != nil {
				return e
			}
			if math.IsNaN(v) || math.Abs(v) > math.MaxInt32 {
				return fmt.Errorf("invalid pet value %s", attr.Name)
			}
			base := &w.base[level.Level]
			switch attr.Name {
			case "org_hp":
				base.hp = float64(float32(v))
			case "org_mattack":
				base.magic = float64(float32(v))
			case "org_mdefend":
				base.mDef = float64(float32(v))
			case "org_pattack":
				base.attack = float64(float32(v))
			case "org_pdefend":
				base.defence = float64(float32(v))
			}
			stats[attr.Name] = int32(v)
		}

	}
	for i := 1; i < p.experience.PetMax; i++ {
		a := w.levels[i]
		ratio, ok := a["get_exp_type"]
		if !ok || ratio < 0 || a["exp"] < 0 || w.levels[i+1]["exp"] <= a["exp"] {
			return fmt.Errorf("invalid pet XP at level %d", i)
		}
		a["next"] = w.levels[i+1]["exp"]
		for _, key := range []string{"load", "org_hp", "org_mp", "max_meal", "org_pattack", "org_mattack", "org_pdefend", "org_mdefend", "soulshot_count", "spiritshot_count"} {
			if v, ok := a[key]; !ok || v < 0 || (v == 0 && (i >= int(start) || key == "org_hp" || key == "max_meal")) {
				return fmt.Errorf("invalid pet stat %s at level %d", key, i)
			}
		}
	}
	w.stats, w.previous = w.levels[start], w.levels[start-1]
	return nil
}
