package gamedata

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// NPC contains static identity and combat parameters only. A definition
// can be unnamed. Never substitute the file name for an absent name.
type NPC struct {
	ID      int32    `xml:"id,attr" json:"id"`
	Name    string   `xml:"name,attr" json:"name"`
	Title   string   `xml:"title,attr" json:"title"`
	Display int32    `xml:"displayId,attr" json:"displayId"`
	Level   int32    `xml:"level,attr" json:"level"`
	Type    string   `xml:"type,attr" json:"type"`
	Race    string   `xml:"race" json:"race"`
	Sex     string   `xml:"sex" json:"sex"`
	AI      NPCAI    `xml:"ai" json:"ai"`
	Stats   NPCStats `xml:"stats" json:"stats"`
	Radius  NPCSize  `xml:"collision>radius" json:"radius"`
	Height  NPCSize  `xml:"collision>height" json:"height"`
}

type NPCAI struct {
	Aggressive    bool   `xml:"isAggressive,attr" json:"isAggressive"`
	Type          string `xml:"type,attr" json:"type"`
	AggroRange    int32  `xml:"aggroRange,attr" json:"aggroRange"`
	ClanHelpRange int32  `xml:"clanHelpRange,attr" json:"clanHelpRange"`
}

type NPCSize struct {
	Value float64 `xml:"normal,attr" json:"normal"`
	Grown float64 `xml:"grown,attr" json:"grown"`
}

type NPCStats struct {
	Str     int32      `xml:"str,attr" json:"str"`
	Dex     int32      `xml:"dex,attr" json:"dex"`
	Con     int32      `xml:"con,attr" json:"con"`
	Int     int32      `xml:"int,attr" json:"int"`
	Wit     int32      `xml:"wit,attr" json:"wit"`
	Men     int32      `xml:"men,attr" json:"men"`
	HP      NPCVitals  `xml:"vitals" json:"vitals"`
	Attack  NPCAttack  `xml:"attack" json:"attack"`
	Defence NPCDefence `xml:"defence" json:"defence"`
	Run     NPCSpeed   `xml:"speed>run" json:"run"`
	Walk    NPCSpeed   `xml:"speed>walk" json:"walk"`
}

type NPCVitals struct {
	Value   float64 `xml:"hp,attr" json:"hp"`
	Regen   float64 `xml:"hpRegen,attr" json:"hpRegen"`
	MP      float64 `xml:"mp,attr" json:"mp"`
	MPRegen float64 `xml:"mpRegen,attr" json:"mpRegen"`
}

type NPCSpeed struct {
	Speed float64 `xml:"ground,attr" json:"ground"`
}

type NPCAttack struct {
	Speed      int32   `xml:"attackSpeed,attr" json:"attackSpeed"`
	Power      float64 `xml:"physical,attr" json:"physical"`
	Magic      float64 `xml:"magical,attr" json:"magical"`
	Spread     int32   `xml:"random,attr" json:"random"`
	Critical   int32   `xml:"critical,attr" json:"critical"`
	Hit        float64 `xml:"accuracy,attr" json:"accuracy"`
	Reach      int32   `xml:"range,attr" json:"range"`
	Type       string  `xml:"type,attr" json:"type"`
	Distance   int32   `xml:"distance,attr" json:"distance"`
	Width      int32   `xml:"width,attr" json:"width"`
	ReuseDelay int32   `xml:"reuseDelay,attr" json:"reuseDelay"`
}

type NPCDefence struct {
	Physical   float64 `xml:"physical,attr" json:"physical"`
	Magic      float64 `xml:"magical,attr" json:"magical"`
	Evasion    int32   `xml:"evasion,attr" json:"evasion"`
	Shield     int32   `xml:"shield,attr" json:"shield"`
	ShieldRate int32   `xml:"shieldRate,attr" json:"shieldRate"`
}

const NPCCount = 6519

// ConvertNPCs reads numbered CT0 templates only. Runtime loading is unchanged.
func ConvertNPCs(root string) ([]byte, error) {
	files, err := filepath.Glob(filepath.Join(root, "data", "stats", "npcs", "[0-9][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9][0-9].xml"))
	if err != nil {
		return nil, err
	}
	rows := make([]NPC, 0, NPCCount)
	seen := make(map[int32]bool)
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var batch struct {
			Rows []NPC `xml:"npc"`
		}
		if err = xml.Unmarshal(b, &batch); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, n := range batch.Rows {
			if seen[n.ID] || n.ID <= 0 || n.Level < 1 || n.Type == "" {
				return nil, fmt.Errorf("%s: invalid or duplicate NPC %d", file, n.ID)
			}
			seen[n.ID] = true
			rows = append(rows, n)
		}
	}
	if len(rows) != NPCCount {
		return nil, fmt.Errorf("incomplete NPC catalog: %d of %d", len(rows), NPCCount)
	}
	slices.SortFunc(rows, func(a, b NPC) int { return cmp.Compare(a.ID, b.ID) })
	return json.Marshal(struct {
		Version string `json:"version"`
		NPCs    []NPC  `json:"npcs"`
	}{"ct0-0.1.27/npc-core-v1", rows})
}
