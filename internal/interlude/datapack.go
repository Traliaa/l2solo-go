package interlude

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// PlayerTemplateData reads data/stats/players/templates below the game root.
// No built-in class stats or location are substituted for missing data.
type roster map[int32]template
type levelGain struct {
	Level   int     `xml:"val,attr"`
	HP      float32 `xml:"hp"`
	MP      float32 `xml:"mp"`
	CP      float32 `xml:"cp"`
	HPRegen float64 `xml:"hpRegen"`
	MPRegen float64 `xml:"mpRegen"`
	CPRegen float64 `xml:"cpRegen"`
}
type template struct {
	formalWear                                      bool
	focus                                           focusFactors
	baseRes, basePower                              elements
	chainMail                                       bool
	baseFireRes                                     int32
	pass                                            passiveState
	traits                                          professionTraits
	clanID, relation, mount                         int32
	noble, hero                                     byte
	originalClass                                   int32
	currentCP                                       int32
	setRegen                                        float64
	enchantSpeed, enchantFocus                      float64
	critAdd                                         float64
	fishingRod                                      bool
	swordOrBlunt                                    bool
	jewelry                                         [6]int32
	training                                        []skillLearn
	head, gloves, feet                              int32
	boosts                                          map[int32]herbEffect
	unlocks                                         []unlock
	defence                                         float64
	curve                                           *experienceData
	level                                           int32
	stances                                         []activeStance
	soul                                            float64
	magicArmor, lightArmor, heavyArmor, night, pole bool
	mpFactor                                        float64
	mods                                            *statMods
	accuracy, evasion, reach, spread                int32
	attack, magic, atkSpeedRatio                    float64
	chest, legs                                     int32
	skills                                          []skillDefinition
	gains                                           map[int]levelGain
	maxLoad                                         int32

	race, class, str, dex, con, intel, wit, men  int32
	run, walk, swimRun, swimWalk                 int32
	pAtk, mAtk, pDef, mDef, pSpeed, mSpeed, crit int32
	hp, mp, cp                                   float64
	radius, height                               [2]float64
	points                                       []point
}

type fieldXML struct {
	XMLName  xml.Name
	Value    string     `xml:",chardata"`
	X        *int32     `xml:"x,attr"`
	Y        *int32     `xml:"y,attr"`
	Z        *int32     `xml:"z,attr"`
	Children []fieldXML `xml:",any"`
}
type templateXML struct {
	XMLName xml.Name `xml:"list"`
	Class   *int32   `xml:"classId"`
	Static  struct {
		Fields []fieldXML `xml:",any"`
	} `xml:"staticData"`
	Levels []levelGain `xml:"lvlUpgainData>level"`
}

func loadRoster(root string, limit int) (roster, error) {
	dir := filepath.Join(root, "data", "stats", "players", "templates")
	suffix := definitionSuffix(dir)
	result := roster{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(path, suffix) || !strings.EqualFold(filepath.Ext(strings.TrimSuffix(path, suffix)), ".xml") {
			return nil
		}
		var doc templateXML
		if err := readDataXML(strings.TrimSuffix(path, suffix), &doc); err != nil {
			return err
		}
		if doc.Class == nil {
			return fmt.Errorf("%s: missing classId", path)
		}
		base, ok := starter(*doc.Class)
		if !ok {
			return nil
		}
		if _, ok := result[*doc.Class]; ok {
			return fmt.Errorf("duplicate template %d", *doc.Class)
		}
		t, err := doc.build(base, limit)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		result[t.class] = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, v := range starters {
		if _, ok := result[v.class]; !ok {
			return nil, fmt.Errorf("missing starter template %d in %s", v.class, dir)
		}
	}
	return result, nil
}

func (doc templateXML) build(t template, limit int) (template, error) {
	t.maxLoad = 69000 // Neutral CON when the optional stat table is absent.
	attrs := map[string]string{}
	for _, f := range doc.Static.Fields {
		key := f.XMLName.Local
		if len(f.Children) == 0 {
			attrs[key] = strings.TrimSpace(f.Value)
		}
		for _, c := range f.Children {
			name := c.XMLName.Local
			attr := key + name
			switch name {
			case "node":
				if key != "creationPoints" {
					continue
				}
				if c.X == nil || c.Y == nil || c.Z == nil {
					return t, errors.New("incomplete creation point")
				}
				p := point{*c.X, *c.Y, *c.Z}
				if p.x < -131072 || p.x >= 229376 || p.y < -262144 || p.y >= 262144 || p.z < -32768 || p.z > 32767 {
					return t, errors.New("creation point outside CT0 world")
				}
				t.points = append(t.points, p)
				continue
			case "walk":
				attr = "baseWalkSpd"
			case "run":
				attr = "baseRunSpd"
			case "slowSwim":
				attr = "baseSwimWalkSpd"
			case "fastSwim":
				attr = "baseSwimRunSpd"
			}
			attrs[attr] = strings.TrimSpace(c.Value)
		}
	}
	var invalid error
	num := func(k string, def int32) int32 {
		v, ok := attrs[k]
		if !ok {
			return def
		}
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			invalid = fmt.Errorf("invalid %s", k)
		}
		return int32(n)
	}
	t.str, t.dex, t.con = num("baseSTR", 0), num("baseDEX", 0), num("baseCON", 0)
	t.intel, t.wit, t.men = num("baseINT", 0), num("baseWIT", 0), num("baseMEN", 0)
	t.reach, t.spread = num("baseAtkRange", 0), num("baseRndDam", 0)
	t.run, t.walk = num("baseRunSpd", 120), num("baseWalkSpd", 50)
	t.swimRun, t.swimWalk = num("baseSwimRunSpd", t.run), num("baseSwimWalkSpd", t.walk)
	t.baseFireRes = num("baseFireRes", 0)
	for i, k := range [...]string{"Fire", "Water", "Wind", "Earth", "Holy", "Dark"} {
		t.baseRes[i] = num("base"+k+"Res", 0)
		t.basePower[i] = num("base"+k, 0)
	}
	t.pAtk, t.mAtk = num("basePAtk", 0), num("baseMAtk", 0)
	t.pSpeed, t.mSpeed, t.crit = num("basePAtkSpd", 300), num("baseMAtkSpd", 333), num("baseCritRate", 4)
	t.head, t.gloves, t.feet = num("basePDefhead", 0), num("basePDefgloves", 0), num("basePDeffeet", 0)
	t.chest, t.legs = num("basePDefchest", 0), num("basePDeflegs", 0)
	for _, part := range []string{"chest", "legs", "head", "feet", "gloves", "underwear", "cloak"} {
		t.pDef += num("basePDef"+part, 0)
	}
	t.jewelry = [6]int32{0, num("baseMDeflear", 0), num("baseMDefrear", 0), num("baseMDefneck", 0), num("baseMDeflfinger", 0), num("baseMDefrfinger", 0)}
	// The supplied Java sums rfinger twice, even if lfinger differs.
	for _, part := range []string{"rear", "lear", "rfinger", "rfinger", "neck"} {
		t.mDef += num("baseMDef"+part, 0)
	}
	if invalid != nil {
		return t, invalid
	}
	for i, sex := range []string{"Male", "Female"} {
		for key, target := range map[string]*float64{"radius": &t.radius[i], "height": &t.height[i]} {
			v, err := strconv.ParseFloat(attrs["collision"+sex+key], 32)
			if err != nil || !finitePositive(v) {
				return t, fmt.Errorf("invalid collision%s %s", sex, key)
			}
			*target = v
		}
	}
	t.gains = make(map[int]levelGain)
	for _, level := range doc.Levels {
		if level.Level >= limit {
			break
		}
		if _, exists := t.gains[level.Level]; exists || level.Level < 1 {
			return t, fmt.Errorf("invalid or duplicate level %d", level.Level)
		}
		for _, n := range []float64{float64(level.HP), float64(level.MP), float64(level.CP), level.HPRegen, level.MPRegen, level.CPRegen} {
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > math.MaxInt32 {
				return t, fmt.Errorf("invalid gain at level %d", level.Level)
			}
		}
		t.gains[level.Level] = level
		if level.Level == 1 {
			t.hp, t.mp, t.cp = float64(level.HP), float64(level.MP), float64(level.CP)
		}
	}
	if !finitePositive(t.hp) || !finitePositive(t.mp) || t.cp < 0 || math.IsNaN(t.cp) || t.cp > math.MaxInt32 || len(t.points) == 0 || t.walk <= 0 || t.run <= 0 {
		return t, errors.New("invalid level one attributes, speeds or spawn points")
	}
	return t, nil
}

func finitePositive(v float64) bool { return v > 0 && v <= math.MaxInt32 }

func (r *region) entrySurface(p point) (surface, bool) {
	z, ok := r.nearest(p)
	return z, ok && z.mask != 0 && absDelta(p.z, z.z) <= 100
}

func (classes roster) validateSpawns(geo *region) error {
	var problems []error
	for _, base := range starters {
		v := classes[base.class]
		for _, p := range v.points {
			if _, ok := geo.entrySurface(p); !ok {
				problems = append(problems, fmt.Errorf("class %d creation point %v has no accessible surface in %d_%d.l2j", v.class, p, (p.x>>15)+20, (p.y>>15)+18))
			}
		}
	}
	return errors.Join(problems...)
}
