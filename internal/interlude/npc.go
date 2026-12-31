// Adapted from CT0 World, Spawn, ZoneNPoly, NpcSpawnTerritory and AbstractNpcInfo.
package interlude

import (
	"errors"
	"fmt"
	"l2solo/internal/gamedata"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type npcData struct {
	cruma          bool
	farm           *farmSupport
	Race           string `xml:"race"`
	elementDefence [6]int32
	PetSkills      []struct {
		Name  string `xml:"name,attr"`
		ID    int32  `xml:"id,attr"`
		Level int32  `xml:"level,attr"`
	} `xml:"parameters>skill"`
	CorpseTime int32             `xml:"corpseTime"`
	Privates   []raidPrivateList `xml:"parameters>minions"`
	Params     []struct {
		Value string `xml:"value,attr"`
		Name  string `xml:"name,attr"`
	} `xml:"parameters>param"`
	dotSkills  [2][]*attackSkill
	SkillList  []npcSkillRef `xml:"skillList>skill"`
	bowDefence bowResistance
	armed      bool
	Equipment  struct {
		RightHand int32 `xml:"rhand,attr"`
	} `xml:"equipment"`
	fractionalWalk float64 // Only set for fractional local JSON values.
	Name           string  `xml:"name,attr"`
	pages          map[int]string
	ID             int32  `xml:"id,attr"`
	Display        int32  `xml:"displayId,attr"`
	Level          int32  `xml:"level,attr"`
	Type           string `xml:"type,attr"`
	Title          string `xml:"title,attr"`
	Reward         struct {
		XP int64 `xml:"exp,attr"`
		SP int32 `xml:"sp,attr"`
	} `xml:"acquire"`
	Spoil  []dropEntry `xml:"dropLists>spoil>item"`
	Groups []dropGroup `xml:"dropLists>drop>group"`
	AI     struct {
		IgnoreClan []int32  `xml:"clanList>ignoreNpcId"`
		HelpRange  int32    `xml:"clanHelpRange,attr"`
		Clans      []string `xml:"clanList>clan"`
		Aggressive bool     `xml:"isAggressive,attr"`
		AggroRange int32    `xml:"aggroRange,attr"`
	} `xml:"ai"`
	Stats struct {
		Attribute struct {
			Kind  string `xml:"type,attr"`
			Value int32  `xml:"value,attr"`
		} `xml:"attribute>attack"`
		Int int32 `xml:"int,attr"`
		Wit int32 `xml:"wit,attr"`
		Str int32 `xml:"str,attr"`
		Dex int32 `xml:"dex,attr"`
		Con int32 `xml:"con,attr"`
		Men int32 `xml:"men,attr"`
		HP  struct {
			MP      float64 `xml:"mp,attr"`
			MPRegen float64 `xml:"mpRegen,attr"`
			Value   float64 `xml:"hp,attr"`
			Regen   float64 `xml:"hpRegen,attr"`
		} `xml:"vitals"`
		Attack struct {
			Kind     string  `xml:"type,attr"`
			Magic    float64 `xml:"magical,attr"`
			Speed    int32   `xml:"attackSpeed,attr"`
			Power    float64 `xml:"physical,attr"`
			Spread   int32   `xml:"random,attr"`
			Critical int32   `xml:"critical,attr"`
			Hit      float64 `xml:"accuracy,attr"`
			Reach    int32   `xml:"range,attr"`
		} `xml:"attack"`
		Defence struct {
			Physical float64 `xml:"physical,attr"`
			Magic    float64 `xml:"magical,attr"`
		} `xml:"defence"`
		Run struct {
			Speed int32 `xml:"ground,attr"`
		} `xml:"speed>run"`
		Walk struct {
			Speed int32 `xml:"ground,attr"`
		} `xml:"speed>walk"`
	} `xml:"stats"`
	Radius struct {
		Value float64 `xml:"normal,attr"`
	} `xml:"collision>radius"`
	Height struct {
		Value float64 `xml:"normal,attr"`
	} `xml:"collision>height"`
}
type npc struct {
	tomb         *tombRoom
	tombFrozen   int64
	forestPeriod string

	fieldOwner  int32
	spawnSlot   string
	guardSkill  *attackSkill
	castleTower bool
	destroyed   atomic.Bool
	control     *npc
	mobileHire  bool
	castleGuard bool
	flagClan    int32
	soulBit     int32
	dwarfOwner  int32
	trialSummon bool
	raid        *raidParty
	walkTown    *townWalk
	moved       atomic.Pointer[point]
	orimHit     bool // guarded by dutySpirits.mu
	battle
	point
	data               *npcData
	id, heading, maxHP int32
	respawn            time.Duration
	mu                 sync.Mutex
	hp                 int32
	revive             time.Time
}
type xy struct {
	X int32 `xml:"x,attr"`
	Y int32 `xml:"y,attr"`
}
type territory struct {
	Min   int32 `xml:"minZ,attr"`
	Max   int32 `xml:"maxZ,attr"`
	Nodes []xy  `xml:"node"`
}

func (z territory) contains(x, y int32) bool {
	inside := false
	j := len(z.Nodes) - 1
	for i, a := range z.Nodes {
		b := z.Nodes[j]
		if (a.Y > y) != (b.Y > y) && float64(x-a.X) < float64(b.X-a.X)*float64(y-a.Y)/float64(b.Y-a.Y) {
			inside = !inside
		}
		j = i
	}
	return inside
}
func (z territory) roll(g *region) (point, bool) {
	if len(z.Nodes) < 3 || z.Max < z.Min {
		return point{}, false
	}
	lo, hi := z.Nodes[0], z.Nodes[0]
	for _, a := range z.Nodes {
		if a.X < -131072 || a.X >= 229376 || a.Y < -262144 || a.Y >= 262144 {
			return point{}, false
		}
		lo.X = min(lo.X, a.X)
		lo.Y = min(lo.Y, a.Y)
		hi.X = max(hi.X, a.X)
		hi.Y = max(hi.Y, a.Y)
	}
	for i := 0; i <= 100; i++ {
		var p point
		for j := 0; j <= 1000; j++ {
			p = point{lo.X + rand.Int32N(hi.X-lo.X+1), lo.Y + rand.Int32N(hi.Y-lo.Y+1), (z.Min + z.Max) / 2}
			if z.contains(p.x, p.y) {
				break
			}
			if j == 1000 {
				return point{}, false
			}
		}
		h, ok := g.nearest(p)
		if !ok {
			return point{}, false
		}
		if h.z <= z.Max || i == 100 {
			p.z = min(h.z, z.Max)
			return p, true
		}
	}
	return point{}, false
}

type cells map[point][]*npc

func cellID(p point) point { return point{p.x >> 11, p.y >> 11, (p.z + 16000) / 2000} }
func (c cells) near(key point, visit func(*npc)) {
	for x := key.x - 1; x <= key.x+1; x++ {
		for y := key.y - 1; y <= key.y+1; y++ {
			for z := key.z - 1; z <= key.z+1; z++ {
				for _, n := range c[point{x, y, z}] {
					visit(n)
				}
			}
		}
	}
}
func (c cells) crowded(p point) bool {
	close := false
	c.near(cellID(p), func(n *npc) {
		dx, dy := int64(p.x-n.x), int64(p.y-n.y)
		if n.monster() && dx*dx+dy*dy < 150*150 {
			close = true
		}
	})
	return close
}

type spawnList struct {
	Enabled bool `xml:"enabled,attr"`
	Groups  []struct {
		Zone territory `xml:"territory"`
		NPCs []struct {
			ID      int32  `xml:"id,attr"`
			X       *int32 `xml:"x,attr"`
			Y       *int32 `xml:"y,attr"`
			Z       *int32 `xml:"z,attr"`
			Heading int32  `xml:"heading,attr"`
			Count   int    `xml:"count,attr"`
			Period  string `xml:"periodOfDay,attr"`
			Delay   int32  `xml:"respawnDelay,attr"`
		} `xml:"npc"`
	} `xml:"spawn"`
}

// Npc.getActiveWeaponItem uses the template's right hand, not its visual override.
// Resolve once per definition without adding NPC equipment to the player's item set.
func (p *gamePack) recordWeapon(item gamedata.Item) bool {
	if item.Type != "Weapon" {
		return false
	}
	for _, v := range item.Sets {
		if v.Key == "weapon_type" {
			if p.npcWeapons == nil {
				p.npcWeapons = make(map[int32]string)
			}
			p.npcWeapons[item.ID] = v.Value
			break
		}
	}
	return true
}
func (p *gamePack) monsterArmed(root string, id int32) (bool, error) {
	if id < 1 {
		return false, nil
	}
	if p.catalog != nil {
		item, ok := p.catalog.Lookup(id)
		return ok && p.recordWeapon(item), nil
	}
	batch, err := p.itemBatch(root, id)
	if err != nil {
		return false, err
	}
	for _, item := range batch.Items {
		if item.ID == id {
			return p.recordWeapon(item), nil
		}
	}
	return false, nil
}

func (p *gamePack) loadNPCs(root string) error {
	if p.knightPages != nil || p.duty != nil {
		return p.loadWorldNPCs(root, func(id int32) bool { return id == 30653 || p.knightPages != nil && knightHunt(id) })
	}
	return p.loadWorldNPCs(root, nil)
}

// Load additional monsters only for an explicitly enabled quest.
func (p *gamePack) loadWorldNPCs(root string, include func(int32) bool) error {
	return p.loadSpawnSet(root, include, nil)
}

// appendProfessionSpawns uses an explicit allowlist in a separate pass so
// starter object IDs and already loaded populations are not duplicated.
func (p *gamePack) appendProfessionSpawns(root string, wanted map[int32]bool) error {
	missing := map[int32]bool{}
	for id, enabled := range wanted {
		if enabled {
			missing[id] = true
		}
	}
	for _, cell := range p.npcs {
		for _, n := range cell {
			delete(missing, n.data.ID)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if p.npcs == nil || p.mods == nil || p.geo == nil {
		return errors.New("profession spawns require loaded world")
	}
	return p.loadSpawnSet(root, nil, missing)
}

func (p *gamePack) loadSpawnSet(root string, include func(int32) bool, missing map[int32]bool) error {
	read, count, err := localNPCSource()
	if err != nil {
		return err
	}
	if read == nil {
		read = readXMLNPCBatch
	}
	p.report.JSONNPCs = count
	dir := filepath.Join(root, "data")
	if _, err := os.Stat(filepath.Join(dir, "spawns")); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if p.geo == nil {
		return nil
	}
	if err := readDataXML(filepath.Join(dir, "stats", "hitConditionBonus.xml"), &p.bonus); err != nil {
		return err
	}
	files, err := definitionGlob(filepath.Join(dir, "spawns", "*", "*NPCs.xml"))
	if err != nil {
		return err
	}
	files = append(files, filepath.Join(dir, "spawns", "Others", "Gremlins.xml"))
	for _, name := range []string{"TalkingIsland/TalkingIslandMonsters.xml", "ElvenTerritory/ElvenStarting.xml", "DarkElfTerritory/DarkElfStarting.xml", "OrcTerritory/OrcStarting.xml", "DwarvenTerritory/DwarvenStarting.xml", "Others/17_25.xml"} {
		files = append(files, filepath.Join(dir, "spawns", name))
	}
	// Append only the fixed spawns used by quest 404, after all starter IDs.
	first404 := len(files)
	tiles := []string{"17_20", "17_21", "18_20", "18_21", "18_22", "18_23", "19_21", "19_22"}
	if include != nil {
		tiles = append(tiles, "17_22", "17_23")
		if include(20024) || include(20027) {
			tiles = append(tiles, "18_24", "19_20")
		}
		if include(30653) {
			tiles = append(tiles, "19_24")
		}
		if include(20404) {
			tiles = append(tiles, "21_25")
		}
	}
	for _, tile := range tiles {
		file := filepath.Join(dir, "spawns", "Others", tile+".xml")
		if _, err := os.Stat(definitionPath(file)); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		files = append(files, file)
	}
	firstDuty := len(files)
	if p.duty != nil {
		for _, name := range []string{"Dion/PlainsOfDion.xml", "Gludio/Wasteland.xml", "Dion/ExecutionGrounds.xml", "Oren/PlainsOfTheLizardmen.xml", "Giran/BrekasStronghold.xml"} {
			files = append(files, filepath.Join(dir, "spawns", name))
		}
	}
	firstTrials := len(files)
	if p.trials != nil {
		for _, file := range []string{"Others/20_21", "Others/19_23", "Dion/CrumaMarshlands", "Giran/DeathPass", "Giran/HardinsAcademy", "Gludio/Wasteland", "ElvenTerritory/ElvenStarting"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	// Execution Grounds and Plains of the Lizardmen are already loaded for Duty.
	firstAdvanced := len(files)
	if p.advanced != nil {
		for _, file := range []string{"Dion/PlainsOfDion", "Giran/BrekasStronghold", "Giran/GorgonFlowerGarden", "Giran/HardinsAcademy", "Giran/DragonValleyMonsters", "Others/21_22", "Others/19_23", "Others/23_20", "Oren/SeaOfSpores", "Oren/IvoryTower", "Gludio/Wasteland"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	firstCleric := len(files)
	if p.clericPages != nil {
		files = append(files, filepath.Join(dir, "spawns", "Others", "18_21.xml"))
	}
	firstPath := len(files)
	if p.pathPages != nil {
		for _, tile := range []string{"17_20", "17_21", "17_22", "17_23", "18_20", "18_21", "18_22", "18_23", "19_20"} {
			files = append(files, filepath.Join(dir, "spawns", "Others", tile+".xml"))
		}
	}
	if p.report.DarkFighters {
		files = append(files, filepath.Join(dir, "spawns", "Others", "18_19.xml"))
	}
	if p.report.DarkMystics {
		for _, tile := range []string{"19_18", "19_19", "19_22"} {
			files = append(files, filepath.Join(dir, "spawns", "Others", tile+".xml"))
		}
	}
	if p.report.OrcPaths {
		for _, file := range []string{"OrcTerritory/OrcStarting", "Others/18_24", "Others/20_14", "Others/21_14"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	if p.report.ShamanScavenger {
		files = append(files, filepath.Join(dir, "spawns", "DwarvenTerritory", "DwarvenStarting.xml"))
	}
	if p.report.Artisan {
		for _, file := range []string{"23_13", "24_12"} {
			files = append(files, filepath.Join(dir, "spawns", "Others", file+".xml"))
		}
	}
	if p.wolf != nil {
		for _, file := range []string{"TalkingIsland/TalkingIslandMonsters", "ElvenTerritory/ElvenStarting"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	firstMage := len(files)
	if p.report.ElvenMystics {
		files = append(files, filepath.Join(dir, "spawns", "ElvenTerritory", "ElvenStarting.xml"), filepath.Join(dir, "spawns", "Others", "20_20.xml"))
	}
	firstWing := len(files)
	if p.wing != nil {
		for _, file := range []string{"Dion/CrumaMarshlands", "Dion/ExecutionGrounds", "Giran/BrekasStronghold", "Giran/DeathPass", "Oren/PlainsOfTheLizardmen", "Hunters/EnchantedValley", "Others/21_20", "Others/21_21", "Others/22_19", "Others/23_19"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	firstTrees := len(files)
	if p.report.BigAdventure {
		files = append(files, filepath.Join(dir, "spawns", "Others", "23_20.xml"))
	}
	firstRepent := len(files)
	if p.repent != nil {
		for _, name := range []string{"Others/19_23", "Others/19_24", "Others/19_20", "Gludin/TurekOrcs", "Gludio/Wasteland", "Oren/SeaOfSpores", "Innadril/FieldOfWhispers"} {
			files = append(files, filepath.Join(dir, "spawns", name+".xml"))
		}
	}
	firstHunts := len(files)
	if p.hunts[431] != nil {
		files = append(files, filepath.Join(dir, "spawns/Innadril/FieldOfSilence.xml"))
	}
	if p.hunts[432] != nil {
		files = append(files, filepath.Join(dir, "spawns/Others/20_22.xml"), filepath.Join(dir, "spawns/Others/20_23.xml"))
	}
	if p.hunts[601] != nil || p.hunts[602] != nil {
		files = append(files, filepath.Join(dir, "spawns/Goddard/WallOfArgos.xml"))
	}
	firstStarter := len(files)
	if os.Getenv("CT0_STARTER_ZONES") == "1" {
		for _, file := range []string{"TalkingIsland/TalkingIslandMonsters", "ElvenTerritory/ElvenStarting", "DarkElfTerritory/DarkElfStarting", "OrcTerritory/OrcStarting", "DwarvenTerritory/DwarvenStarting", "DwarvenTerritory/MithrilMines", "Dion/ExecutionGrounds"} {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
		for _, tile := range []string{"17_20", "17_21", "17_22", "17_23", "18_19", "18_20", "18_21", "18_22", "18_23", "18_24", "19_18", "19_19", "19_20", "19_21", "19_22", "19_24", "20_14", "20_20", "20_22", "21_25", "24_12"} {
			files = append(files, filepath.Join(dir, "spawns", "Others", tile+".xml"))
		}
	}
	firstDwarf := len(files)
	if _, e := os.Stat(filepath.Join(dir, "scripts/village_master/DwarfWarehouseChange2")); e == nil {
		for _, file := range strings.Fields("Goddard/HotSprings Goddard/KetraOrcOutpost Goddard/VarkaSlenosOutpost Dion/CrumaMarshlands Dion/ExecutionGrounds Dion/PlainsOfDion Giran/BrekasStronghold Giran/DeathPass Gludio/Wasteland Oren/SeaOfSpores Others/19_24 Others/20_21 Others/20_14 Others/20_22 Others/20_23 Others/21_16 Others/22_15 Others/22_23 Others/23_18 Others/24_15 Others/25_15 Others/25_16 Rune/ValleyOfSaints") {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	destiny := hasDestiny(root)
	if destiny {
		for _, file := range strings.Fields("Aden/GiantsCave Castles/Aden Others/21_22 Aden/TowerOfInsolence Aden/BlazingSwamp Aden/SilentValley Giran/DragonValley Giran/DragonValleyMonsters Giran/AntharasLair Rune/SwampOfScreams Others/22_18") {
			files = append(files, filepath.Join(dir, "spawns", file+".xml"))
		}
	}
	var preDwarf map[int32]bool
	routes, err := loadTownRoutes(dir)
	if err != nil {
		return err
	}
	water, err := loadSpawnWater(dir)
	if err != nil {
		return err
	}
	towns, err := loadSpawnZones(dir, "TownZone", "custom_town.xml")
	if err != nil {
		return err
	}
	money, err := p.readItem(root, 57)
	if err != nil {
		return err
	}
	money.category = 4
	if p.defs == nil {
		return errors.New("missing initial equipment")
	}
	p.defs[57] = money
	data := map[int32]*npcData{}
	var resist bowResistanceTable
	weapons := map[int32]bool{}
	if missing == nil {
		p.npcs = cells{}
		p.townWalkers = nil
	} else {
		files, err = definitionGlob(filepath.Join(dir, "spawns", "*", "*.xml"))
		if err != nil {
			return err
		}
	}
	occurrences := map[string]int{}
	for index, file := range files {
		occurrences[file]++
		dwarfZone := index >= firstDwarf
		if index == firstDwarf {
			preDwarf = map[int32]bool{}
			for _, cell := range p.npcs {
				for _, n := range cell {
					preDwarf[n.data.ID] = true
				}
			}
		}
		starterZone := index >= firstStarter && !dwarfZone
		repentZone := index >= firstRepent && index < firstHunts
		huntZone := missing == nil && index >= firstHunts && index < firstStarter
		wingZone := index >= firstWing && index < firstRepent
		mageZone := index >= firstMage && index < firstWing
		pathZone := index >= firstPath && index < firstMage
		clericZone := index >= firstCleric && index < firstPath
		trialZone := index >= firstTrials && index < firstCleric
		dutyZone := index >= firstDuty && index < firstTrials
		extra := index >= first404 && index < firstDuty || clericZone || pathZone
		if missing != nil {
			dwarfZone, repentZone = false, false
			starterZone, wingZone, mageZone, pathZone, clericZone, trialZone, dutyZone, extra = false, false, false, false, false, false, false, false
		}
		parent := filepath.Base(filepath.Dir(file))
		if parent == "SevenSigns" || parent == "Others" && strings.HasSuffix(file, "NPCs.xml") {
			continue
		}
		field := !strings.HasSuffix(file, "NPCs.xml") && !strings.HasSuffix(file, "Gremlins.xml")
		var doc spawnList
		if err := readDataXML(file, &doc); err != nil {
			return err
		}
		if !doc.Enabled {
			continue
		}
		for groupIndex, group := range doc.Groups {
			for rowIndex, row := range group.NPCs {
				if missing != nil && !missing[row.ID] {
					continue
				}
				if dwarfZone && (!dwarfField(row.ID) && (!destiny || !destinyField(row.ID)) || preDwarf[row.ID]) {
					continue
				}
				if huntZone && p.huntFor(row.ID) == nil {
					continue
				}
				if repentZone {
					if !repentHunt(row.ID) && row.ID != 20790 && row.ID != 20793 && row.ID != 30612 && row.ID != blackJudge {
						continue
					}
				} else if index == firstTrees && wingZone {
					if !fairyTree(row.ID) {
						continue
					}
				} else if wingZone && (!wingSpawn(row.ID) || p.duty != nil && dutyHunt(row.ID) || p.trials != nil && trialField(row.ID)) {
					continue
				}
				if mageZone && (!mageHunt(row.ID) || p.trials != nil && trialField(row.ID)) {
					continue
				}
				// Knight may have loaded the same spider spawns already.
				if pathZone && (!p.fighterSpawn(row.ID) || include != nil && include(row.ID)) {
					continue
				}
				if clericZone && !clericMob(row.ID) {
					continue
				}
				if starterZone && (p.wing != nil && wingSpawn(row.ID) || row.ID < 20000 || row.ID >= 27000 || quest404Spawn(row.ID) || p.report.ElvenMystics && mageHunt(row.ID) || p.fighterSpawn(row.ID) || p.clericPages != nil && clericMob(row.ID) || include != nil && include(row.ID) || p.trials != nil && trialField(row.ID) || p.duty != nil && dutyHunt(row.ID)) {
					continue
				}
				if trialZone && (index < firstAdvanced && !trialField(row.ID) || index >= firstAdvanced && advancedMob(row.ID) == 0 && row.ID != 30612 && row.ID != 30631 && row.ID != 30632) {
					continue
				}
				trialNPC := p.trials != nil && (row.ID == 30674 || row.ID == 30665)
				additional := extra && !pathZone && !clericZone && include != nil && include(row.ID)
				forestSpawn := missing != nil && (row.ID == 32053 || row.ID == 32055 || row.ID == 32018 || skullMob(row.ID) || totemMob(row.ID) || row.ID == 31386 || row.ID == 31389 || row.ID == 31532) && (row.Period == "day" || row.Period == "night")
				if dutyZone && !dutyHunt(row.ID) || row.Period != "" && !forestSpawn || extra && !pathZone && !clericZone && !trialNPC && !quest404Spawn(row.ID) && !additional {
					continue
				}
				if data[row.ID] == nil {
					lo := row.ID / 100 * 100
					path := filepath.Join(dir, "stats", "npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
					rows, err := read(path)
					if err != nil {
						return err
					}
					for _, d := range rows {
						data[d.ID] = d
					}
				}
				d := data[row.ID]
				if d == nil {
					return fmt.Errorf("unknown npc %d", row.ID)
				}
				validType := quest404Type(d) || trialNPC && d.Type == "Folk"
				if additional {
					validType = (d.ID == 30653 && d.Type == "Folk") || (knightHunt(d.ID) && d.Type == "Monster")
				}
				orcSpawn := pathZone && (p.wolf != nil && wolfExtra(row.ID) || p.report.Artisan && artisanRat(row.ID) || p.report.OrcPaths && orcFixed(row.ID) || p.report.ShamanScavenger && northernSpawn(row.ID) && row.ID != 32090)
				if orcSpawn && (d.Type != "Monster" || row.Delay <= 0) {
					return fmt.Errorf("invalid orc spawn %d", row.ID)
				}
				if extra && !orcSpawn && (row.X == nil || row.Y == nil || row.Z == nil || row.Count > 1 || row.Delay <= 0 || !validType) {
					return fmt.Errorf("%s: invalid fixed quest spawn %d", file, d.ID)
				}
				if dutyZone && (d.Type != "Monster" || row.Delay <= 0 || len(group.Zone.Nodes) == 0) {
					return fmt.Errorf("invalid duty spawn %d", row.ID)
				}
				if huntZone {
					if d.Type != "Monster" || row.Delay <= 0 {
						return fmt.Errorf("invalid hunt spawn %d", d.ID)
					}
				} else if repentZone {
					if row.Delay <= 0 || (repentHunt(d.ID) || d.ID == 20790 || d.ID == 20793) != (d.Type == "Monster") {
						return fmt.Errorf("invalid penance spawn %d", row.ID)
					}
				} else if wingZone {
					if row.Delay <= 0 || (wingHunt(d.ID) || fairyTree(d.ID)) != (d.Type == "Monster") {
						return fmt.Errorf("invalid little wing spawn %d", d.ID)
					}
				} else if mageZone {
					if d.Type != "Monster" || row.Delay <= 0 {
						return fmt.Errorf("invalid mage spawn %d", row.ID)
					}
				} else if starterZone {
					if d.Type != "Monster" || d.Level > 20 || d.Level <= 4 || row.Delay <= 0 {
						continue
					}
				} else if dwarfZone {
					if (dwarfHunt(d.ID) || destinyMob(d.ID)) != (d.Type == "Monster") {
						return fmt.Errorf("invalid dwarf spawn %d", d.ID)
					}
				} else if missing != nil {
					trainer := d.ID == 30512 && d.Type == "VillageMasterDwarf" || d.Type == "Trainer" && (row.ID == 30298 || row.ID == 30526 || row.ID == 30116 || row.ID == 30156 || row.ID == 30144 || row.ID == 30572 || row.ID == 31979)
					sentinel := d.Type == "Guard" && (row.ID == 30580 || row.ID == 30218 || row.ID == 30284 || medicineFor[row.ID] != 0 || mirrorGuard(row.ID))
					thifiell := d.Type == "VillageMasterDElf" && row.ID == 30358
					newyear := d.Type == "VillageMasterDwarf" && row.ID == 31961
					drikus := d.Type == "VillageMasterOrc" && row.ID == 30505
					petVendor := d.Type == "PetManager" && (row.ID >= 30827 && row.ID <= 30829)
					baitVendor := d.Type == "Fisherman" && baitFisherman(row.ID)
					if row.Delay <= 0 || d.Type != "FeedableBeast" && d.Type != "Monster" && d.Type != "Folk" && d.Type != "VillageMaster" && d.Type != "Merchant" && (d.Type != "Warehouse" || (row.ID != 30521 && row.ID != 30522)) && !baitVendor && !petVendor && !newyear && !drikus && !thifiell && !trainer && !darkSpawn(row.ID, d.Type) && !sentinel {
						continue
					}
				} else if field && !extra && !dutyZone && !trialZone {
					if p.trials != nil && trialField(row.ID) {
						continue
					}
					questSpawn := include != nil && filepath.Base(file) == "TalkingIslandMonsters.xml" && include(d.ID)
					if d.Type != "Monster" || d.AI.Aggressive || (d.Level > 4 && !questSpawn) {
						continue
					}
				}
				if err := d.loadPages(dir); err != nil {
					return err
				}
				if err := resist.apply(dir, d); err != nil {
					return fmt.Errorf("NPC %d: %w", d.ID, err)
				}
				if d.Type == "FeedableBeast" || d.Type == "Monster" {
					if !d.validMonster() && missing != nil {
						// Only scripted CT0 quest mobs with no ordinary XP/SP/drop table.
						if row.ID < 27000 || row.ID >= 28000 || !d.validateCombat(true) {
							continue
						}
					} else if !d.validMonster() || p.mods == nil {
						return fmt.Errorf("unsupported monster %d", d.ID)
					}
					if id := d.Equipment.RightHand; id > 0 {
						armed, ok := weapons[id]
						if !ok {
							armed, err = p.monsterArmed(root, id)
							if err != nil {
								return fmt.Errorf("monster %d equipment %d: %w", d.ID, id, err)
							}
							weapons[id] = armed
						}
						d.armed = armed
					}
					for _, item := range d.Spoil {
						if item.Min < 1 || item.Max < item.Min || item.Max > 1000000 || !(item.Chance > 0 && item.Chance <= 100) {
							return fmt.Errorf("invalid spoil %d/%d", d.ID, item.ID)
						}
						if _, ok := p.defs[item.ID]; !ok {
							def, e := p.readItem(root, item.ID)
							if e != nil {
								return fmt.Errorf("spoil %d: %w", item.ID, e)
							}
							p.defs[item.ID] = def
						}
					}
					for _, g := range d.Groups {
						for _, it := range g.Items {
							if _, ok := p.defs[it.ID]; ok {
								continue
							}
							def, err := p.readItem(root, it.ID)
							if err != nil {
								return fmt.Errorf("loot %d: %w", it.ID, err)
							}
							p.defs[it.ID] = def
						}
					}
				}
				if row.Count < 0 || row.Count > 10000 {
					return fmt.Errorf("invalid spawn count %d", row.Count)
				}
				for slot := range max(row.Count, 1) {
					n := &npc{forestPeriod: row.Period, id: 0x20000000 + int32(p.report.NPCs), data: d, heading: row.Heading, respawn: time.Duration(row.Delay) * time.Second}
					if row.X != nil && row.Y != nil && row.Z != nil {
						n.point = point{*row.X, *row.Y, *row.Z}
						if extra {
							if !n.place404(p.geo, water) {
								return fmt.Errorf("%s: no open geodata for NPC %d at %v", file, d.ID, n.point)
							}
						} else if _, ok := p.geo.nearest(n.point); !ok {
							continue
						}
						if !n.monster() && !field {
							if w := routes.walker(d.ID, n.point); w != nil {
								n.walkTown = w
								p.townWalkers = append(p.townWalkers, n)
							}
							n.alignTownFloor(p.geo, towns, water)
						}
					} else if len(group.Zone.Nodes) > 0 {
						var ok bool
						for range 10 {
							n.point, ok = group.Zone.roll(p.geo)
							if !ok || !p.npcs.crowded(n.point) {
								break
							}
						}
						if !ok {
							continue
						}
						n.heading = rand.Int32N(61794)
					} else {
						continue
					}
					n.maxHP = int32(float64(float32(d.Stats.HP.Value)) * p.mods.conAt(d.Stats.Con))
					n.hp = n.maxHP
					if n.monster() {
						n.spawnSlot = fmt.Sprintf("%s/%s/%d/%d/%d/%d", parent, filepath.Base(file), occurrences[file], groupIndex, rowIndex, slot)
						p.mobiles = append(p.mobiles, n)
						p.report.Monsters++
					}
					key := cellID(n.point)
					p.npcs[key] = append(p.npcs[key], n)
					p.report.NPCs++
				}
			}
		}
	}
	if missing != nil {
		return nil
	}
	if p.report.BigAdventure {
		if err := p.addTreeGuards(data[27189]); err != nil {
			return err
		}
	}
	if destiny {
		if err := p.destinyBosses(root); err != nil {
			return err
		}
	}
	return p.loadLocalRaid(root, read)
}
func (n *npc) combatResponder() bool {
	return n.data.farm == nil && n.monster() || n.data.Type == "RaidBoss" && n.data.hasDots()
}
func (d *npcData) hasDots() bool { return len(d.dotSkills[0])+len(d.dotSkills[1]) > 0 }
func (n *npc) monster() bool {
	return n.data.farm != nil || n.castleTower || n.castleGuard || n.data.Type == "Monster" || n.data.Type == "FeedableBeast" || n.raid != nil
}
func (n *npc) info(m *statMods) packet { return n.infoGear(m, [2]int32{}) }
func (n *npc) infoGear(m *statMods, gear [2]int32) packet {
	d := n.data
	id := d.Display
	if id == 0 {
		id = d.ID
	}
	var attackable int32
	if n.monster() || n.flagClan != 0 {
		attackable = 1
	}
	speed := max(d.Stats.Attack.Speed, 1)
	dex := m.dexAt(d.Stats.Dex)
	atk := int32(math.Round(float64(speed) * dex))
	var running byte
	if n.walkTown != nil {
		running = 1
	}
	pos, heading := n.pose()
	walk := d.Stats.Walk.Speed
	if d.fractionalWalk != 0 {
		// CT0 AbstractNpcInfo: round at the packet boundary. See NOTICE.
		walk = int32(math.Round(d.fractionalWalk))
	}
	p := packet{0x16}.ints(n.id, id+1000000, attackable, pos.x, pos.y, pos.z, heading, 0, 333, atk, d.Stats.Run.Speed, walk, 0, 0, 0, 0, 0, 0)
	p = p.doubles(dex, float64(float32(1.1*float64(atk)/float64(speed))), d.Radius.Value, d.Height.Value).ints(gear[0], gear[1], 0).bytes(1, running, 0, 0, 0).text("").text(d.Title)
	return p.zero(34).doubles(d.Radius.Value, d.Height.Value).zero(8)
}
func (n *npc) inPeriod(night bool) bool {
	if n.forestPeriod == "night" && n.raid != nil {
		return night || n.raid.dawnCheck.Load() != 0
	}
	return n.forestPeriod == "" || (n.forestPeriod == "night") == night
}

func (s *play) loseNPCSelection(id int32) {
	if s.target != id {
		return
	}
	s.target = 0
	if !s.keepsCastTarget() || s.pending[0].target == s.visible[id] {
		s.pending = nil
	}
}

func (s *play) syncNPCs() error {
	if !s.inside || len(s.game.npcs) == 0 && s.arrival == nil {
		return nil
	}
	now := s.commandTime()
	var msgs []packet
	if a := s.arrival; a != nil {
		if !a.ready && now.Before(a.deadline) {
			return nil
		}
		for _, id := range a.previous {
			msgs = append(msgs, packet{0x12}.ints(id, 0))
		}
		s.visible = nil // Force a rebuild even when the cell did not change.
		s.arrival = nil
	}
	k := cellID(position(s.selected))
	night := gameMinutes(s.game.reference, now) < 360
	if d := s.game.dwarves; d != nil && d.hellmann != nil {
		d.hellmann.hellmannCycle(s.game.reference, now, night)
	}
	var ghosts []*npc
	if s.game.dwarves != nil && (s.game.dwarves.pages[21] != nil || s.game.dwarves.pages[115] != nil || s.game.dwarves.pages[114] != nil) || s.game.careers != nil || s.game.wing != nil || s.game.duty != nil || s.game.report.ElvenMystics || s.game.report.OrcPaths {
		ghosts = s.game.temporaryNPCs(time.Now())
	}
	if s.game.fishing != nil {
		ghosts = s.game.visibleCatches(ghosts, time.Now())
	}
	ghosts = s.nearbyFlags(ghosts)
	for _, n := range s.game.townWalkers {
		if !n.inPeriod(night) {
			continue
		}
		if len(n.walkTown.stops) > 0 || nearCell(k, cellID(n.location())) {
			n.stepTown(s.game.geo, now)
		}
		if nearCell(k, cellID(n.location())) {
			ghosts = append(ghosts, n)
		}
	}
	if s.visible != nil && s.cell == k {
		// A temporary spirit elsewhere must not invalidate every player's view.
		nearby := 0
		dirty := false
		if s.forestNight != night {
			s.forestNight = night
			s.game.npcs.near(k, func(n *npc) {
				if !n.monster() && n.forestPeriod != "" {
					dirty = true
				}
			})
		}
		for _, n := range ghosts {
			loc := n.location()
			if nearCell(k, cellID(loc)) {
				nearby++
				if prev, seen := s.observed[n.id]; !seen || prev != loc || (n.castleTower || n.castleGuard) && s.visible[n.id] != n {
					dirty = true
					break
				}
			}
		}
		dirty = dirty || nearby != s.spiritCount
		for _, n := range s.game.mobiles {
			loc := n.location()
			prev, seen := s.observed[n.id]
			if (n.inPeriod(night) && nearCell(k, cellID(loc))) != seen || seen && prev != loc {
				dirty = true
				break
			}
		}
		if !dirty {
			return nil
		}
	}
	next := map[int32]*npc{}
	seen := map[int32]point{}
	for _, n := range s.game.mobiles {
		if !n.inPeriod(night) {
			continue
		}
		loc := n.location()
		if !nearCell(k, cellID(loc)) {
			continue
		}
		seen[n.id] = loc
		next[n.id] = n
		if prev, ok := s.observed[n.id]; !ok {
			msgs = append(msgs, n.info(s.game.mods))
		} else if prev != loc {
			msgs = append(msgs, packet{1}.ints(n.id, loc.x, loc.y, loc.z, prev.x, prev.y, prev.z))
		}
	}
	s.spiritCount = 0
	for _, n := range ghosts {
		loc := n.location()
		if !nearCell(k, cellID(loc)) {
			continue
		}
		s.spiritCount++
		if (n.castleTower || n.castleGuard) && s.visible[n.id] != nil && s.visible[n.id] != n {
			delete(s.observed, n.id)
			delete(s.hp, n.id)
			msgs = append(msgs, packet{0x12}.ints(n.id, 0))
		}
		next[n.id] = n
		seen[n.id] = loc
		if prev, ok := s.observed[n.id]; !ok {
			msgs = append(msgs, n.info(s.game.mods))
		} else if prev != loc {
			msgs = append(msgs, packet{1}.ints(n.id, loc.x, loc.y, loc.z, prev.x, prev.y, prev.z))
		}
	}
	s.forestNight = night
	s.observed = seen
	s.game.npcs.near(k, func(n *npc) {
		if s.game.wing != nil && s.game.wing.mimyu == n {
			return
		}
		if n.walkTown != nil || n.monster() || !n.inPeriod(night) {
			return
		}
		next[n.id] = n
		if s.visible[n.id] == nil {
			msgs = append(msgs, n.info(s.game.mods))
		}
	})
	for id := range s.visible {
		if next[id] == nil {
			delete(s.hp, id)
			msgs = append(msgs, packet{0x12}.ints(id, 0))
			s.loseNPCSelection(id)
		}
	}
	s.cell, s.visible = k, next
	return s.send(msgs...)
}

func readXMLNPCBatch(path string) ([]*npcData, error) {
	var batch struct {
		Rows []*npcData `xml:"npc"`
	}
	if err := readDataXML(path, &batch); err != nil {
		return nil, err
	}
	return batch.Rows, nil
}
