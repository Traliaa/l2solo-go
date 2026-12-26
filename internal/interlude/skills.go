package interlude

// Living Worlds CT0 CharacterCreate, SkillTreeData.getAvailableSkills and
// SkillList for a new level-one character with no learned skills. See NOTICE.
import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type skillLearn struct {
	ID       int32 `xml:"skillId,attr"`
	Level    int32 `xml:"skillLevel,attr"`
	Required int32 `xml:"getLevel,attr"`
	Auto     bool  `xml:"autoGet,attr"`
	NPC      bool  `xml:"learnedByNpc,attr"`
}

func (s skillLearn) initial() bool {
	const divineInspiration = 1405
	return s.ID != divineInspiration && s.Level == 1 && s.Required <= 1 && (s.Auto || s.NPC)
}

type skillDefinition struct {
	ID           int32 `xml:"id,attr"`
	DisplayID    int32 `xml:"displayId"`
	DisplayLevel int32 `xml:"displayLevel"`
	Wind         *windStrike
	Mode         string `xml:"operateType"`
}

func readDataXML(file string, out any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err = xml.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}
func (r roster) loadSkills(root string) error {
	dir := filepath.Join(root, "data", "stats")
	trees := filepath.Join(dir, "players", "skillTrees", "StartingClass")
	entries, err := os.ReadDir(trees)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defs := map[int32]skillDefinition{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".xml") {
			continue
		}
		var doc struct {
			Tree struct {
				Class  *int32       `xml:"classId,attr"`
				Type   string       `xml:"type,attr"`
				Skills []skillLearn `xml:"skill"`
			} `xml:"skillTree"`
		}
		if err = readDataXML(filepath.Join(trees, entry.Name()), &doc); err != nil {
			return err
		}
		if doc.Tree.Class == nil || doc.Tree.Type != "classSkillTree" {
			return fmt.Errorf("invalid starting skill tree %s", entry.Name())
		}
		id := *doc.Tree.Class
		t, ok := r[id]
		if !ok {
			continue
		}
		if t.skills != nil {
			return fmt.Errorf("duplicate skill tree %d", id)
		}
		t.skills = []skillDefinition{}
		seen := map[int32]bool{}
		for _, s := range doc.Tree.Skills {
			if !s.initial() {
				continue
			}
			if s.ID <= 0 || s.ID > 99999 || seen[s.ID] {
				return fmt.Errorf("invalid or duplicate initial skill %d for class %d", s.ID, id)
			}
			seen[s.ID] = true
			if _, ok = defs[s.ID]; !ok {
				lo := s.ID / 100 * 100
				file := filepath.Join(dir, "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
				var batch struct {
					Skills []skillDefinition `xml:"skill"`
				}
				if err = readDataXML(file, &batch); err != nil {
					return err
				}
				for _, d := range batch.Skills {
					if _, exists := defs[d.ID]; exists {
						return fmt.Errorf("duplicate skill definition %d", d.ID)
					}
					defs[d.ID] = d
				}
			}
			d, found := defs[s.ID]
			if !found || d.Mode == "" {
				return fmt.Errorf("missing skill definition %d", s.ID)
			}
			if d.DisplayID == 0 {
				d.DisplayID = s.ID
			}
			if d.DisplayLevel == 0 {
				d.DisplayLevel = s.Level
			}
			if d.ID == 1177 {
				w, err := loadWind(dir)
				if err != nil {
					return err
				}
				d.Wind = w
			}
			t.skills = append(t.skills, d)
		}
		r[id] = t
	}
	for id, t := range r {
		if t.skills == nil {
			return fmt.Errorf("missing starting skill tree for class %d", id)
		}
	}
	return nil
}
func (t template) skillList() packet {
	p := packet{0x58}.ints(int32(len(t.skills)))
	for _, s := range t.skills {
		var passive int32
		if s.Mode == "P" {
			passive = 1
		}
		p = p.ints(passive, s.DisplayLevel, s.DisplayID).bytes(0)
	}
	return p
}

// Resolve the first level of Wind Strike from SkillData tables.
type windStrike struct{ power, initial, cost, reach, hit, reuse int32 }

func loadWind(dir string) (*windStrike, error) {
	var list struct {
		Skills []struct {
			ID     int32 `xml:"id,attr"`
			Tables []struct {
				Name   string `xml:"name,attr"`
				Values string `xml:",chardata"`
			} `xml:"table"`
			Power   string `xml:"power"`
			Initial string `xml:"mpInitialConsume"`
			Cost    string `xml:"mpConsume"`
			Reach   string `xml:"castRange"`
			Hit     string `xml:"hitTime"`
			Reuse   string `xml:"reuseDelay"`
			Effect  struct {
				Name string `xml:"name,attr"`
			} `xml:"effects>effect"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(dir, "skills", "01100-01199.xml"), &list); err != nil {
		return nil, err
	}
	for _, d := range list.Skills {
		if d.ID != 1177 || d.Effect.Name != "MagicalDamage" {
			continue
		}
		w := new(windStrike)
		for dst, key := range map[*int32]string{&w.power: d.Power, &w.initial: d.Initial, &w.cost: d.Cost, &w.reach: d.Reach, &w.hit: d.Hit, &w.reuse: d.Reuse} {
			for _, tbl := range d.Tables {
				if tbl.Name == key && len(strings.Fields(tbl.Values)) > 0 {
					key = strings.Fields(tbl.Values)[0]
					break
				}
			}
			n, err := strconv.ParseInt(key, 10, 32)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("invalid Wind Strike parameter %q", key)
			}
			*dst = int32(n)
		}
		return w, nil
	}
	return nil, errors.New("missing Wind Strike effect")
}
