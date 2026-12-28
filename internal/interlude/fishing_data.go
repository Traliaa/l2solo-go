// Living Worlds CT0 0.1.27 FishData, FishingRodsData and RestorationRandom.
// Keep all definitions inside the operator's datapack.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"l2solo/internal/gamedata"
)

type fishKind struct {
	Item     int32   `xml:"itemId,attr"`
	Level    int32   `xml:"fishLevel,attr"`
	Group    string  `xml:"fishGroup,attr"`
	Grade    string  `xml:"fishGrade,attr"`
	HP       int32   `xml:"fishHp,attr"`
	Guts     float64 `xml:"fishGuts,attr"`
	Regen    float64 `xml:"hpRegen,attr"`
	Delay    int32   `xml:"gutsCheckTime,attr"`
	Start    int32   `xml:"startCombatTime,attr"`
	Duration int32   `xml:"combatDuration,attr"`
}
type fishRod struct {
	ID     int32   `xml:"fishingRodItemId,attr"`
	Level  int32   `xml:"fishingRodLevel,attr"`
	Damage float64 `xml:"fishingRodDamage,attr"`
}
type fishMonster struct {
	Min         int32 `xml:"userMinLevel,attr"`
	Max         int32 `xml:"userMaxLevel,attr"`
	ID          int32 `xml:"fishingMonsterId,attr"`
	Probability int   `xml:"probability,attr"`
	data        *npcData
}
type fishReward struct {
	Chance float32     `xml:"chance,attr"`
	Items  []craftItem `xml:"item"`
}
type fishKey struct{ level, group, grade int32 }
type fishingData struct {
	contest bool
	pages   map[string]string
	potions map[int32]fishingPotion
	speech  [3][]string
	fish    map[fishKey][]fishKind
	rewards map[int32][]fishReward
	rods    map[int32]fishRod
	water   []spawnWater
	spots   []territory
	enemies []fishMonster
	skills  []skillLearn
}

func (p *gamePack) fishingFile(root, path string, v any) error {
	if p.report.JSONFiles == 0 {
		return readDataXML(filepath.Join(root, "data", path), v)
	}
	raw, err := os.ReadFile(filepath.Join(root, "extra", path+".json"))
	if err != nil {
		return err
	}
	return gamedata.DecodeDefinition(raw, v)
}

func (p *gamePack) loadAngling(root, dir string) error {
	f := &fishingData{fish: map[fishKey][]fishKind{}, rewards: map[int32][]fishReward{}, rods: map[int32]fishRod{}}
	var doc struct {
		Fish     []fishKind    `xml:"fish"`
		Rods     []fishRod     `xml:"fishingRod"`
		Monsters []fishMonster `xml:"fishingMonster"`
		Zones    []struct {
			Shape string `xml:"shape,attr"`
			Type  string `xml:"type,attr"`
			Nodes []struct {
				X *int32 `xml:"X,attr"`
				Y *int32 `xml:"Y,attr"`
			} `xml:"node"`
		} `xml:"zone"`
		Tree []skillLearn `xml:"skillTree>skill"`
	}
	for _, file := range []string{"stats/fishing/fishes.xml", "stats/fishing/fishingRods.xml", "stats/fishing/fishingMonsters.xml", "zones/fishing.xml", "stats/players/skillTrees/fishingSkillTree.xml"} {
		if err := p.fishingFile(root, file, &doc); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	var err error
	f.water, err = loadSpawnWater(filepath.Join(root, "data"))
	if err != nil {
		return err
	}
	for _, raw := range doc.Zones {
		if raw.Shape != "NPoly" || raw.Type != "FishingZone" || len(raw.Nodes) < 3 {
			return fmt.Errorf("invalid fishing polygon")
		}
		var z territory
		for _, n := range raw.Nodes {
			if n.X == nil || n.Y == nil {
				return fmt.Errorf("missing fishing coordinates")
			}
			z.Nodes = append(z.Nodes, xy{*n.X, *n.Y})
		}
		f.spots = append(f.spots, z)
	}
	if len(f.water) == 0 || len(f.spots) == 0 {
		return fmt.Errorf("missing fishing zones")
	}
	ensure := func(id int32) error {
		if _, ok := p.defs[id]; ok {
			return nil
		}
		d, e := p.readItem(root, id)
		if e != nil {
			return e
		}
		p.defs[id] = d
		return nil
	}
	for id := int32(6519); id <= 8513; id++ {
		if lureDelay(id) == 0 && (id < 6535 || id > 6540) {
			continue
		}
		if err := ensure(id); err != nil {
			return err
		}
		d := p.defs[id]
		if lureDelay(id) != 0 {
			if !d.lure || d.slot != 8 || !d.stackable {
				return fmt.Errorf("invalid lure %d", id)
			}
		} else if d.handler != "FishShots" || d.shotSkill <= 0 || d.shotLevel <= 0 {
			return fmt.Errorf("invalid fishing shot %d", id)
		}
	}
	for _, r := range doc.Rods {
		if r.Level < 1 || !finitePositive(r.Damage) {
			return fmt.Errorf("invalid rod %d", r.ID)
		}
		if err := ensure(r.ID); err != nil {
			return err
		}
		if p.defs[r.ID].weaponType != "FISHINGROD" {
			return fmt.Errorf("not a rod %d", r.ID)
		}
		f.rods[r.ID] = r
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/18300-18399.xml"))
	if err != nil {
		return err
	}
	for _, e := range doc.Monsters {
		for _, n := range rows {
			if n.ID == e.ID {
				e.data = n
			}
		}
		if e.Min < 1 || e.Max < e.Min || e.Probability < 0 || e.Probability > 100 || e.data == nil || e.data.Type != "Monster" || !e.data.validMonster() {
			return fmt.Errorf("missing fishing monster %d", e.ID)
		}
		for _, g := range e.data.Groups {
			for _, item := range g.Items {
				if err := ensure(item.ID); err != nil {
					return err
				}
			}
		}
		f.enemies = append(f.enemies, e)
	}
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/01300-01399.xml"), &batch); err != nil {
		return err
	}
	for _, v := range doc.Tree {
		if v.ID < 1312 || v.ID > 1315 {
			continue
		}
		if !v.NPC || v.Auto || v.Cost < 0 || len(v.Books) != 1 || v.Books[0].ID != 57 || v.Books[0].Count <= 0 || v.Level < 1 {
			return fmt.Errorf("invalid fishing fee %d", v.ID)
		}
		for _, d := range batch.Skills {
			if d.ID != v.ID {
				continue
			}
			d.DisplayID, d.DisplayLevel = d.ID, v.Level
			if d.ID != 1312 {
				d.Bonus, err = d.scalar("#power")
				if err != nil {
					return err
				}
			}
			if d.ID != 1315 {
				cost, e := d.scalar(d.RawCost)
				if e != nil {
					return e
				}
				d.Cost = int32(cost)
				if d.ID != 1312 {
					delay, e := d.scalar(d.RawDelay)
					if e != nil {
						return e
					}
					d.Delay = int32(delay)
				}
			}
			v.Def = d
		}
		if v.Def.ID == 0 {
			return fmt.Errorf("missing fishing skill %d", v.ID)
		}
		f.skills = append(f.skills, v)
	}
	groups := strings.Fields("wide swift ugly fish_box easy_wide easy_swift easy_ugly hard_wide hard_swift hard_ugly")
	grades := strings.Fields("fish_easy fish_normal fish_hard")
	for _, kind := range doc.Fish {
		// Player.getRandomFishGroup never returns hs_fish (10).
		if kind.Group == "hs_fish" {
			continue
		}
		key := fishKey{kind.Level, -1, -1}
		for i, g := range groups {
			if kind.Group == g {
				key.group = int32(i)
			}
		}
		for i, g := range grades {
			if kind.Grade == g {
				key.grade = int32(i)
			}
		}
		if kind.Level < 1 || kind.Level > 27 || kind.Start <= 0 || !(kind.Guts >= 0 && kind.Guts <= 100) || !finitePositive(kind.Regen) || key.group < 0 || key.grade < 0 || kind.HP <= 0 || kind.Delay <= 0 || kind.Duration <= 0 {
			return fmt.Errorf("invalid fish %d", kind.Item)
		}
		f.fish[key] = append(f.fish[key], kind)
		if err := ensure(kind.Item); err != nil {
			return err
		}
	}
	type opening struct {
		ID  int32 `xml:"id,attr"`
		IDs []struct {
			Name string `xml:"name,attr"`
			Text string `xml:",chardata"`
		} `xml:"table"`
		Effects []struct {
			Name   string `xml:"name,attr"`
			Levels []struct {
				Rank    int32        `xml:"level,attr"`
				Rewards []fishReward `xml:"item"`
			} `xml:"items>value"`
		} `xml:"effects>effect"`
	}
	openers := map[int32]opening{}
	for _, name := range []string{"02100-02199", "02200-02299"} {
		var list struct {
			Rows []opening `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", name+".xml"), &list); err != nil {
			return err
		}
		for _, v := range list.Rows {
			openers[v.ID] = v
		}
	}
	for _, kinds := range f.fish {
		for _, kind := range kinds {
			d := p.defs[kind.Item]
			op := openers[d.shotSkill]
			for _, tbl := range op.IDs {
				if tbl.Name != "#itemConsumeId" {
					continue
				}
				ids := strings.Fields(tbl.Text)
				if d.shotLevel < 1 || int(d.shotLevel) > len(ids) || ids[d.shotLevel-1] != fmt.Sprint(kind.Item) {
					return fmt.Errorf("fish skill mismatch %d", kind.Item)
				}
				for _, e := range op.Effects {
					if e.Name == "RestorationRandom" {
						for _, v := range e.Levels {
							if v.Rank == d.shotLevel {
								f.rewards[kind.Item] = v.Rewards
							}
						}
					}
				}
			}
			if len(f.rewards[kind.Item]) == 0 {
				return fmt.Errorf("missing fish rewards %d", kind.Item)
			}
			for _, r := range f.rewards[kind.Item] {
				if !(r.Chance >= 0 && r.Chance <= 100) {
					return fmt.Errorf("invalid fish chance %d", kind.Item)
				}
				for _, v := range r.Items {
					if v.ID > 0 && v.Count > 0 {
						if err := ensure(v.ID); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	if len(f.skills) == 0 || len(f.fish) == 0 || len(f.rods) == 0 || len(f.enemies) == 0 {
		return fmt.Errorf("empty fishing data")
	}
	if err := p.loadFishPotions(root, f); err != nil {
		return err
	}
	if err := f.loadContest(dir); err != nil {
		return err
	}
	if err := f.loadCatchSpeech(dir); err != nil {
		return err
	}
	p.fishing.angling = f
	return nil
}
