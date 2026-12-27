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
	"time"
)

type skillLearn struct {
	Def   skillDefinition `xml:"-"`
	Cost  int32           `xml:"levelUpSp,attr"`
	Books []struct {
		ID    int32 `xml:"id,attr"`
		Count int32 `xml:"count,attr"`
	} `xml:"item"`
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
	MagicFactor, MagicBonus, PoleSpeed, PolePenalty float64       `xml:"-"`
	Bonus, Drain, Factor, Evasion                   float64       `xml:"-"`
	Period                                          time.Duration `xml:"-"`
	Hit, Delay, Initial, Cost                       int32         `xml:"-"`
	RawHit                                          string        `xml:"hitTime"`
	RawDelay                                        string        `xml:"reuseDelay"`
	RawInitial                                      string        `xml:"mpInitialConsume"`
	RawCost                                         string        `xml:"mpConsume"`
	Tables                                          []struct {
		Name   string `xml:"name,attr"`
		Values string `xml:",chardata"`
	} `xml:"table"`
	Effects []struct {
		Name  string `xml:"name,attr"`
		Ticks int    `xml:"ticks,attr"`
		Power string `xml:"power"`
		Add   struct {
			Stat  string `xml:"stat,attr"`
			Value string `xml:",chardata"`
		} `xml:"add"`
		Sub struct {
			Value float64 `xml:"value"`
		} `xml:"sub"`
		Mul []struct {
			Stat  string `xml:"stat,attr"`
			Raw   string `xml:",chardata"`
			Value string `xml:"value"`
		} `xml:"mul"`
	} `xml:"effects>effect"`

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
			future := s.Required > 1 && s.Auto && (s.ID == 1320 || s.ID == 239)
			train := s.NPC && !s.Auto && !s.initial() && s.Cost >= 0 && s.Level > 0
			if !s.initial() && !future && !train {
				continue
			}
			if s.ID <= 0 || s.ID > 99999 || seen[s.ID] && !future && !train {
				return fmt.Errorf("invalid or duplicate initial skill %d for class %d", s.ID, id)
			}
			if !train {
				seen[s.ID] = true
			}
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
				w, err := loadWind(dir, s.Level)
				if err != nil {
					return err
				}
				d.Wind = w
			}
			if err := d.resolve(); err != nil {
				return err
			}
			if train {
				s.Def = d
				t.training = append(t.training, s)
			} else if future {
				t.unlocks = append(t.unlocks, unlock{s.Required, d})
			} else {
				t.skills = append(t.skills, d)
			}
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

type unlock struct {
	level int32
	skill skillDefinition
}

func (t template) skillList() packet {
	if t.level > 1 {
		known := map[int32]int{}
		t.skills = append([]skillDefinition(nil), t.skills...)
		for _, u := range t.unlocks {
			if t.level < u.level {
				continue
			}
			if i, ok := known[u.skill.ID]; ok {
				if t.skills[i].DisplayLevel < u.skill.DisplayLevel {
					t.skills[i] = u.skill
				}
			} else {
				known[u.skill.ID] = len(t.skills)
				t.skills = append(t.skills, u.skill)
			}
		}
	}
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

// Resolve the requested level of Wind Strike from SkillData tables.
type windStrike struct{ rank, magicLevel, power, initial, cost, reach, hit, reuse int32 }

func loadWind(dir string, rank int32) (*windStrike, error) {
	var list struct {
		Skills []struct {
			ID     int32 `xml:"id,attr"`
			Tables []struct {
				Name   string `xml:"name,attr"`
				Values string `xml:",chardata"`
			} `xml:"table"`
			MagicLevel string `xml:"magicLevel"`
			Power      string `xml:"power"`
			Initial    string `xml:"mpInitialConsume"`
			Cost       string `xml:"mpConsume"`
			Reach      string `xml:"castRange"`
			Hit        string `xml:"hitTime"`
			Reuse      string `xml:"reuseDelay"`
			Effect     struct {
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
		w := &windStrike{rank: rank}
		for dst, key := range map[*int32]string{&w.magicLevel: d.MagicLevel, &w.power: d.Power, &w.initial: d.Initial, &w.cost: d.Cost, &w.reach: d.Reach, &w.hit: d.Hit, &w.reuse: d.Reuse} {
			for _, tbl := range d.Tables {
				if tbl.Name == key && len(strings.Fields(tbl.Values)) > 0 {
					if rank < 1 || int(rank) > len(strings.Fields(tbl.Values)) {
						return nil, errors.New("invalid Wind Strike rank")
					}
					key = strings.Fields(tbl.Values)[rank-1]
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

// Resolve only the CT0 starting levels. Unrelated skills can have nonnumeric
// table references and must not be interpreted as literals.
func (d *skillDefinition) resolve() error {
	if d.ID == 1001 || d.ID == 1216 {
		for dst, ref := range map[*int32]string{&d.Hit: d.RawHit, &d.Delay: d.RawDelay, &d.Initial: d.RawInitial, &d.Cost: d.RawCost} {
			if ref == "" {
				continue
			}
			for _, tbl := range d.Tables {
				if tbl.Name == ref && len(strings.Fields(tbl.Values)) > 0 {
					idx := max(1, d.DisplayLevel) - 1
					if int(idx) >= len(strings.Fields(tbl.Values)) {
						return errors.New("invalid skill level")
					}
					ref = strings.Fields(tbl.Values)[idx]
					break
				}
			}
			n, err := strconv.ParseInt(ref, 10, 32)
			if err != nil {
				return err
			}
			*dst = int32(n)
		}
	}
	for _, e := range d.Effects {
		switch d.ID {
		case 141, 142, 244, 249, 250:
			if e.Name != "Buff" {
				continue
			}
			for _, tbl := range d.Tables {
				if tbl.Name != "#pAtk" && tbl.Name != "#pDef" && tbl.Name != "#rEvas" && tbl.Name != "#mAtk" {
					continue
				}
				vals := strings.Fields(tbl.Values)
				if d.DisplayLevel < 1 || int(d.DisplayLevel) > len(vals) {
					return errors.New("invalid mastery rank")
				}
				val, err := strconv.ParseFloat(vals[d.DisplayLevel-1], 64)
				if err != nil {
					return err
				}
				switch tbl.Name {
				case "#mAtk":
					d.MagicBonus = val
				case "#rEvas":
					d.Evasion = val
				default:
					d.Bonus = val
				}
			}
			for _, m := range e.Mul {
				raw := strings.TrimSpace(m.Raw)
				if raw == "" {
					raw = m.Value
				}
				factor, err := strconv.ParseFloat(raw, 64)
				if err != nil || !finitePositive(factor) {
					return errors.New("invalid mastery multiplier")
				}
				switch m.Stat {
				case "pAtk":
					d.Factor = factor
				case "mAtk":
					d.MagicFactor = factor
				case "mAtkSpd":
					d.PoleSpeed = factor
					d.PolePenalty = e.Sub.Value
				}
			}
			if (d.ID == 141 || d.ID == 249 || d.ID == 250) && d.Factor == 0 {
				return errors.New("missing weapon multiplier")
			}
			if (d.ID == 249 || d.ID == 250) && (d.MagicFactor == 0 || d.PoleSpeed == 0) {
				return errors.New("missing magic multiplier")
			}
			if !finitePositive(d.Bonus) {
				return errors.New("invalid mastery bonus")
			}
			return nil
		case 1216:
			if e.Name != "Heal" {
				continue
			}
			power, err := strconv.ParseFloat(e.Power, 64)
			if err != nil || !finitePositive(power) || d.Hit <= 0 || d.Delay <= 0 || d.Initial < 0 || d.Cost <= 0 {
				return errors.New("invalid Self Heal")
			}
			d.Bonus = power
			return nil
		case 1001:
			if e.Name != "ManaDamOverTime" {
				continue
			}
			for dst, ref := range map[*float64]string{&d.Drain: e.Power, &d.Bonus: e.Add.Value} {
				for _, tbl := range d.Tables {
					if tbl.Name == ref && len(strings.Fields(tbl.Values)) > 0 {
						idx := max(1, d.DisplayLevel) - 1
						if int(idx) >= len(strings.Fields(tbl.Values)) {
							return errors.New("invalid skill level")
						}
						*dst, _ = strconv.ParseFloat(strings.Fields(tbl.Values)[idx], 64)
					}
				}
				if !finitePositive(*dst) {
					return errors.New("invalid Soul Cry table")
				}
			}
			d.Period = time.Duration(e.Ticks) * 666 * time.Millisecond
			if d.Period <= 0 || d.Initial <= 0 || e.Add.Stat != "pAtk" {
				return errors.New("invalid Soul Cry")
			}
			return nil
		case 214, 118, 163:
			if e.Name != "Buff" {
				continue
			}
			if len(e.Mul) == 0 {
				return errors.New("missing passive multiplier")
			}
			v, err := strconv.ParseFloat(e.Mul[0].Value, 64)
			if err != nil || !finitePositive(v) {
				return errors.New("invalid starting passive")
			}
			d.Bonus = v
			return nil
		}
	}
	switch d.ID {
	case 141, 142, 244, 249, 250, 1216, 1001, 214, 118, 163:
		return fmt.Errorf("missing effect for %d", d.ID)
	}
	return nil
}
