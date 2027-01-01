package interlude

// Adapted from CT0 GeoEngineConfig, ExperienceData and PlayerConfig. See NOTICE.
import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"l2solo/internal/gamedata"
)

const maximumPlayerLevel = 81 // PlayerConfig increments MaximumPlayerLevel (80) before applying the exclusive cap.

type experienceData struct {
	Max, PetMax int
	ToLevel     []int64
}

func loadExperience(root string) (*experienceData, error) {
	file := filepath.Join(root, "data", "stats", "players", "experience.xml")
	var table struct {
		Max  int `xml:"maxLevel,attr"`
		Pet  int `xml:"maxPetLevel,attr"`
		Rows []struct {
			Level *int   `xml:"level,attr"`
			XP    *int64 `xml:"tolevel,attr"`
		} `xml:"experience"`
	}
	err := readDataXML(file, &table)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if table.Max < 1 || table.Max > 126 || table.Pet < 1 || table.Pet > 126 {
		return nil, fmt.Errorf("%s: invalid level limits", file)
	}
	limit := min(table.Max+1, maximumPlayerLevel)
	x := &experienceData{Max: limit, PetMax: min(table.Pet+1, limit+1), ToLevel: make([]int64, limit+1)}
	seen := make([]bool, limit+1)
	for _, r := range table.Rows {
		if r.Level == nil {
			return nil, fmt.Errorf("%s: missing experience level", file)
		}
		level := *r.Level
		if level > limit {
			continue
		}
		if level < 0 || r.XP == nil || *r.XP < 0 || seen[level] {
			return nil, fmt.Errorf("%s: invalid experience row %d", file, level)
		}
		x.ToLevel[level] = *r.XP
		seen[level] = true
	}
	for n := 1; n < limit; n++ {
		if !seen[n] || x.ToLevel[n] < x.ToLevel[n-1] {
			return nil, fmt.Errorf("%s: missing or decreasing threshold at level %d", file, n)
		}
	}
	return x, nil
}

type PackReport struct {
	ProfessionTrials         int  `json:",omitempty"`
	ProfessionSagas          int  `json:",omitempty"`
	AdvancedTrials           bool `json:",omitempty"`
	PaladinTrials            bool `json:",omitempty"`
	DutyQuest                bool `json:",omitempty"`
	KnightQuest              bool `json:",omitempty"`
	FighterRanks             int  `json:",omitempty"`
	FighterTrainable         int  `json:",omitempty"`
	JSONFiles                int  `json:",omitempty"`
	JSONNPCs                 int  `json:",omitempty"`
	JSONItems                int  `json:",omitempty"`
	HuntQuests               int  `json:",omitempty"`
	QuestForFishingShot      bool `json:",omitempty"`
	RepentYourSins           bool `json:",omitempty"`
	BigAdventure             bool `json:",omitempty"`
	LittleWing               bool `json:",omitempty"`
	GetAPet                  bool `json:",omitempty"`
	BountyHunter             bool `json:",omitempty"`
	Warsmith                 bool `json:",omitempty"`
	Artisan                  bool `json:",omitempty"`
	ShamanScavenger          bool `json:",omitempty"`
	OrcPaths                 bool `json:",omitempty"`
	DarkMystics              bool `json:",omitempty"`
	DarkFighters             bool `json:",omitempty"`
	ElvenMystics             bool `json:",omitempty"`
	ElvenPaths               bool `json:",omitempty"`
	FighterPaths             bool `json:",omitempty"`
	ClericQuest              bool `json:",omitempty"`
	WizardQuest              bool `json:",omitempty"`
	HumanWizardPreview       bool `json:",omitempty"`
	AttackModifierRanks      int
	NPCs, Monsters           int
	Classes, Spawns, Regions int
	GainRows                 int
	PlayerCap, PetCap        int
}

type npcBatchReader func(string) ([]*npcData, error)

type gamePack struct {
	darkPages        darkPages
	gmEffects        map[int32]herbEffect
	gmSkills         map[[2]int32]skillDefinition
	partyRevival     []skillLearn
	weakness         *weaknessTable
	fighterRanks     map[[2]int32]*strikeRank
	relic            *npc
	headquarters     *npcData
	gludio           *castleMap
	striders         [3]petTemplate
	alliancePages    [5]string
	nobleSkills      []skillDefinition
	enchants         map[int32]enchantScroll
	dwarves          *dwarfPack
	noStore          []territory
	bounty           [13]string
	warsmith         [13]string
	careers          *careerPack
	advanced         *advancedPack
	dots             map[[2]int32]*attackSkill
	darkRepeat       map[int32]*darkRepeatQuest
	hunts            map[int32]*huntQuest
	repent           *repentPack
	wing             *wingPack
	wolf             *wolfPack
	trialRecipesOnly bool
	recipes          map[int32]craftRecipe
	scrolls          map[int32]int32
	callZones        *gateZones
	damageArea       *damageArea
	trials           map[string]string
	duty             *dutyData
	knightPages      map[string]string
	npcWeapons       map[int32]string
	catalog          *gamedata.Catalog
	fighters         map[int32]fighterMenu
	tomaData         *npcData
	pathSummons      map[int32]*npcData
	warehouseMasters map[int32]map[string]string
	kuruka           *npcData
	orcPages         map[int32]map[string]string
	orcMasters       map[int32]map[string]string
	oracleMobs       map[int32]*npcData
	darkMysticPages  map[string]string
	darkMasters      map[int32]map[string]string
	mageMasters      map[int32]map[string]string
	pathPages        map[string]string
	clericPages      map[string]string
	wizardPages      map[string]string
	levian           map[int]string
	humanMasters     map[int32]map[int]string
	stories
	services
	tutorial    map[string]string
	restart     restartMap
	townWalkers []*npc
	mobiles     []*npc
	bonus       hitBonus
	mods        *statMods
	npcs        cells
	defs        itemDefs
	kits        map[int32]json.RawMessage
	classes     roster
	geo         *region
	experience  *experienceData
	report      PackReport
}

// CheckPack uses the same loader as ListenGame, without opening a socket or database.
// Unlike preview mode, readiness requires terrain.
func CheckPack(root, dir string) (PackReport, error) {
	p, err := loadGamePack(root, dir)
	if err != nil {
		return PackReport{}, err
	}
	if p.geo == nil {
		return p.report, errors.New("no geodata: set GEODATA_DIR or provide geodata under CT0_DATAPACK")
	}
	wizard, err := p.previewHumanWizard(root)
	if err != nil {
		return PackReport{}, fmt.Errorf("preview Human Wizard: %w", err)
	}
	p.report.HumanWizardPreview = wizard != nil
	return p.report, nil
}
func loadGamePack(root, dir string) (gamePack, error) {
	catalog, err := gamedata.Optional("/var/lib/l2gamedata/game/items.json")
	if err != nil {
		return gamePack{}, err
	}
	return buildGamePack(root, dir, catalog)
}

func buildGamePack(root, dir string, catalog *gamedata.Catalog) (gamePack, error) {
	p := gamePack{catalog: catalog}
	if catalog != nil {
		p.report.JSONItems = gamedata.Count
	}
	count, err := gamedata.VerifyDefinitions(root)
	if err != nil {
		return p, err
	}
	p.report.JSONFiles = count
	x, err := loadExperience(root)
	if err != nil {
		return p, err
	}
	p.experience = x
	limit := maximumPlayerLevel
	if x != nil {
		limit = x.Max
		p.report.PlayerCap = x.Max - 1
		p.report.PetCap = x.PetMax - 1
	}
	p.classes, err = loadRoster(root, limit)
	if err != nil {
		return p, err
	}
	if err := p.applyBonuses(root); err != nil {
		return p, err
	}
	if err := p.classes.loadSkills(root); err != nil {
		return p, err
	}
	if err := p.loadEquipment(root); err != nil {
		return p, err
	}
	if err := p.loadShadowWeapons(root); err != nil {
		return p, err
	}
	for id, t := range p.classes {
		t.curve = x
		p.classes[id] = t
	}
	p.report.Classes = len(p.classes)
	for _, t := range p.classes {
		p.report.Spawns += len(t.points)
		p.report.GainRows += len(t.gains)
	}
	if dir == "" {
		for _, candidate := range []string{filepath.Join(root, "geodata"), filepath.Join(root, "data", "geodata")} {
			if _, e := os.Stat(candidate); e == nil {
				dir = candidate
				break
			} else if !errors.Is(e, os.ErrNotExist) {
				return p, e
			}
		}
	}
	p.geo, err = loadRegion(dir)
	if err != nil {
		return p, err
	}
	if p.geo != nil {
		p.report.Regions = len(p.geo.tiles)
		if err = p.classes.validateSpawns(p.geo); err != nil {
			return p, err
		}
	}
	if err = p.restart.load(root); err != nil {
		return p, err
	}
	if err = p.loadTutorial(root); err != nil {
		return p, err
	}
	if dir := os.Getenv("CT0_QUEST402_DIR"); dir != "" {
		p.knightPages, err = loadKnightPages(dir)
		if err != nil {
			return p, fmt.Errorf("quest 402: %w", err)
		}
	}
	if os.Getenv("CT0_ADVANCED_DIR") != "" {
		p.advanced = &advancedPack{}
	}
	if path := os.Getenv("CT0_PALADIN_DIR"); path != "" {
		p.trials, err = loadTrials(path)
		if err != nil {
			return p, err
		}
	}
	if path := os.Getenv("CT0_QUEST212_DIR"); path != "" {
		p.duty, err = loadDutyPages(path)
		if err != nil {
			return p, fmt.Errorf("quest 212: %w", err)
		}
	}
	if err = p.loadClericPages(root); err != nil {
		return p, fmt.Errorf("quest 405: %w", err)
	}
	if err = p.loadPathPages(root); err != nil {
		return p, err
	}
	if err = p.loadOrcPages(root); err != nil {
		return p, err
	}
	if err = p.loadShamanScavenger(root); err != nil {
		return p, err
	}
	if err = p.loadArtisan(root); err != nil {
		return p, err
	}
	if err = p.loadDarkMysticPages(root); err != nil {
		return p, err
	}
	if err = p.loadMagePages(root); err != nil {
		return p, err
	}
	if err = p.loadWolf(root); err != nil {
		return p, err
	}
	if err = p.loadWing(root); err != nil {
		return p, err
	}
	if err = p.loadAdventure(root); err != nil {
		return p, err
	}
	if err = p.loadRepent(root); err != nil {
		return p, err
	}
	if err = p.loadHunts(root); err != nil {
		return p, err
	}
	if err = p.loadNPCs(root); err != nil {
		return p, err
	}
	if err = p.loadDarkRepeat(root); err != nil {
		return p, err
	}
	if err = p.checkHunts(); err != nil {
		return p, err
	}
	if p.repent != nil {
		if err = p.checkRepent(); err != nil {
			return p, err
		}
	}
	if err = p.loadMonsterDots(root); err != nil {
		return p, err
	}
	if p.wing != nil {
		if err = p.checkWing(root); err != nil {
			return p, err
		}
	}
	if p.wolf != nil {
		if err = p.checkWolf(root); err != nil {
			return p, err
		}
	}
	if err = p.loadStories(root); err != nil {
		return p, err
	}
	if err = p.loadFighters(root); err != nil {
		return p, err
	}
	if p.pathPages != nil {
		if err = p.enableFighterPaths(root); err != nil {
			return p, err
		}
	}
	if err = p.checkKnightTransfers(); err != nil {
		return p, err
	}
	if err = p.loadWarsmith(root); err != nil {
		return p, err
	}
	if p.knightPages != nil {
		if err = p.checkKnightWorld(root); err != nil {
			return p, err
		}
	}
	if p.duty != nil {
		if err = p.checkDuty(root); err != nil {
			return p, fmt.Errorf("quest 212: %w", err)
		}
	}
	if p.trials != nil {
		if err = p.checkTrials(root); err != nil {
			return p, err
		}
	}
	if err = p.loadWizardQuest(root); err != nil {
		return p, fmt.Errorf("quest 404: %w", err)
	}
	if p.advanced != nil {
		if err = p.loadAdvanced(root, os.Getenv("CT0_ADVANCED_DIR")); err != nil {
			return p, err
		}
	}
	if p.clericPages != nil {
		if err = p.enableCleric(root); err != nil {
			return p, fmt.Errorf("quest 405: %w", err)
		}
	}
	if os.Getenv("CT0_STARTER_ZONES") == "1" {
		if dir := os.Getenv("CT0_FISHING_ROOT"); dir != "" {
			if err = p.loadFishing(root, dir); err != nil {
				return p, err
			}
		}
		if p.report.Warsmith {
			if err = p.loadNoStore(root); err != nil {
				return p, err
			}
		}
		if err = p.loadRecipes(root); err != nil {
			return p, err
		}
		if err = p.loadDamageZone(root); err != nil {
			return p, err
		}
	}
	if p.report.DarkMystics {
		if err = p.enableDarkMystics(root); err != nil {
			return p, err
		}
	}
	if p.report.ElvenMystics {
		if err = p.enableMages(root); err != nil {
			return p, err
		}
	}
	if p.report.JSONFiles > 0 && p.catalog != nil || os.Getenv("CT0_STARTER_ZONES") == "1" {
		if err = p.loadEnchants(root); err != nil {
			return p, err
		}
	}
	// Gludio binds summon lessons to existing classes. Build inherited trees first.
	professions := os.Getenv("CT0_PROFESSIONS_DIR")
	if professions != "" {
		if err = p.loadProfessionTrees(root); err != nil {
			return p, err
		}
	}
	if err = p.loadDarkVillage(root); err != nil {
		return p, err
	}
	if err = p.loadDwarfQuests(root, professions != ""); err != nil {
		return p, err
	}
	if professions != "" {
		if err = p.loadCareers(root, professions); err != nil {
			return p, err
		}
	}
	// Count each skill once, including lessons bound by the optional career trees.
	p.report.AttackModifierRanks, err = p.classes.checkAttackModifiers()
	if err != nil {
		return p, err
	}
	if err = p.loadServices(root); err != nil {
		return p, err
	}
	p.gmEffects = loadGMBuffs(root)
	p.gmSkills = (&play{game: &Game{gamePack: p}}).gmSkillCatalog()
	return p, nil
}
