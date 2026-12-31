// CT0 dwarf trials and sagas. See NOTICE.
package interlude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type dwarfQuest struct {
	id, start int32
	name      string
}

var dwarfQuests = []dwarfQuest{
	{101, 30008, "Q00101_SwordOfSolidarity"},
	{102, 30284, "Q00102_SeaOfSporesFever"},
	{103, 30307, "Q00103_SpiritOfCraftsman"},
	{104, 30017, "Q00104_SpiritOfMirrors"},
	{105, 30218, "Q00105_SkirmishWithOrcs"},
	{106, 30358, "Q00106_ForgottenTruth"},
	{107, 30568, "Q00107_MercilessPunishment"},
	{108, 30523, "Q00108_JumbleTumbleDiamondFuss"},
	{109, 31553, "Q00109_InSearchOfTheNest"},
	{110, 31338, "Q00110_ToThePrimevalIsle"},
	{111, 32113, "Q00111_ElrokianHuntersProof"},
	{112, 30572, "Q00112_WalkOfFate"},
	{113, 31979, "Q00113_StatusOfTheBeaconTower"},
	{114, 32041, "Q00114_ResurrectionOfAnOldManager"},
	{115, 32020, "Q00115_TheOtherSideOfTruth"},
	{116, 30535, "Q00116_BeyondTheHillsOfWinter"},
	{117, 32053, "Q00117_TheOceanOfDistantStars"},
	{503, 30760, "Q00503_PursuitOfClanAmbition"},
	{501, 30756, "Q00501_ProofOfClanAlliance"},
	{118, 30298, "Q00118_ToLeadAndBeLed"},
	{619, 31538, "Q00619_RelicsOfTheOldEmpire"},
	{620, 31453, "Q00620_FourGoblets"},
	{119, 31453, "Q00119_LastImperialPrince"},
	{120, managerStone, "Q00120_PavelsLastResearch"},
	{121, managerNewyear, "Q00121_PavelTheGiant"},
	{348, 30864, "Q00348_AnArrogantSearch"}, {234, 31002, "Q00234_FatesWhisper"},
	{235, 30721, "Q00235_MimirsElixir"},
	{373, 30166, "Q00373_SupplierOfReagents"},
	{241, 31739, "Q00241_PossessorOfAPreciousSoul1"},
	{242, 31742, "Q00242_PossessorOfAPreciousSoul2"},
	{246, 31740, "Q00246_PossessorOfAPreciousSoul3"},
	{247, 31740, "Q00247_PossessorOfAPreciousSoul4"},
	{216, 30103, "Q00216_TrialOfTheGuildsman"},
	{221, 30104, "Q00221_TestimonyOfProsperity"},
	{225, 30690, "Q00225_TestOfTheSearcher"},
	{231, 30531, "Q00231_TestOfTheMaestro"},
	{99, 31594, "Q00099_SagaOfTheFortuneSeeker"},
	{100, 31592, "Q00100_SagaOfTheMaestro"},
	{11, cadmon, "Q00011_SecretMeetingWithKetraOrcs"},
	{12, cadmon, "Q00012_SecretMeetingWithVarkaSilenos"},
	{13, 31274, "Q00013_ParcelDelivery"},
	{14, 31263, "Q00014_WhereaboutsOfTheArchaeologist"},
	{15, vladimir, "Q00015_SweetWhispers"}, {16, hierarch, "Q00016_TheComingDarkness"},
	{17, hierarch, "Q00017_LightAndDarkness"},
	{18, donal, "Q00018_MeetingWithTheGoldenRam"},
	{19, vladimir, "Q00019_GoToThePastureland"},
	{20, tunatun, "Q00020_BringUpWithLove"},
	{21, 31522, "Q00021_HiddenTruth"},
	{22, 31334, "Q00022_TragedyInVonHellmannForest"},
	{23, 31328, "Q00023_LidiasHeart"},
	{24, 31389, "Q00024_InhabitantsOfTheForestOfTheDead"},
	{25, 31349, "Q00025_HidingBehindTheTruth"},
	{45, 30097, "Q00045_ToTalkingIsland"},
	{46, 30097, "Q00046_OnceMoreInTheArmsOfTheMotherTree"},
	{47, 30097, "Q00047_IntoTheDarkElvenForest"},
	{48, 30097, "Q00048_ToTheImmortalPlateau"},
	{49, 30097, "Q00049_TheRoadHome"},
	{44, 30827, "Q00044_HelpTheSon"},
	{42, 30828, "Q00042_HelpTheUncle"}, {43, 30829, "Q00043_HelpTheSister"},
	{38, 30386, "Q00038_DragonFangs"}, {39, 30334, "Q00039_RedEyedInvaders"},
	{37, 30842, "Q00037_MakeFormalWear"},
	{33, 30838, "Q00033_MakeAPairOfDressShoes"},
	{34, 30088, "Q00034_InSearchOfCloth"},
	{35, 30091, "Q00035_FindGlitteringJewelry"},
	{36, 30847, "Q00036_MakeASewingKit"},
	{31, 31555, "Q00031_SecretBuriedInTheSwamp"},
	{32, 30120, "Q00032_AnObviousLie"},
	{50, 31570, "Q00050_LanoscosSpecialBait"},
	{51, 31572, "Q00051_OFullesSpecialBait"},
	{52, 31574, "Q00052_WilliesSpecialBait"},
	{53, 31577, "Q00053_LinnaeusSpecialBait"},
	{29, 31574, "Q00029_ChestCaughtWithABaitOfEarth"},
	{30, 31577, "Q00030_ChestCaughtWithABaitOfFire"},
	{27, 31570, "Q00027_ChestCaughtWithABaitOfWind"},
	{28, 31572, "Q00028_ChestCaughtWithABaitOfIcyAir"},
	{605, 31371, "Q00605_AllianceWithKetraOrcs"},
	{611, 31378, "Q00611_AllianceWithVarkaSilenos"},
	{609, 31371, "Q00609_MagicalPowerOfWaterPart1"},
	{615, 31378, "Q00615_MagicalPowerOfFirePart1"},
	{631, 31537, "Q00631_DeliciousTopChoiceMeat"},
	{624, 31521, "Q00624_TheFinestIngredientsPart1"},
}

type dwarfPack struct {
	waves                    [4][9][]tombSpawn
	tombEffects              [4][4]territory
	ghostPages               map[string]string
	secondRoom               [4][]tombSpawn
	tombDoors                [4][6]tombDoor
	gatePages                map[int32]string
	noTombKey                string
	firstRoom                [4][]tombSpawn
	sepulchers               [4]territory
	managers                 map[int32]map[string]string
	academyLink, academyForm string
	hellmann                 *raidParty
	babies                   map[int32]*petTemplate
	petManagers              map[int32]bool
	ticketList               packet
	forestLines              map[int32][]string
	destiny                  bool
	abercrombie              [3]string
	alliance                 map[int32][3]string
	pages                    map[int32]map[string]string
	talks                    map[int32]map[int32]bool
	summons                  map[int32]*npcData
}

func warsmithTrial(q int32) bool { return q == 216 || q == 221 || q == 231 }

// Java addKillId for the three Artisan trials, including shared monsters.
func warsmithHunt(id int32) bool {
	return warsmithTarget(216, id) || warsmithTarget(221, id) || warsmithTarget(231, id)
}

func warsmithTarget(q, id int32) bool {
	switch id {
	case 20079, 20080, 20083, 20168, 20200, 20201, 20202, 20269, 20270, 20271:
		return q == 216
	case 20154, 20155, 20156:
		return q == 216 || q == 221
	case 20223, 20228, 20157, 20230, 20232, 20234, 20231:
		return q == 221
	case 20233:
		return q == 221 || q == 231
	case 20225, 20229, 27133:
		return q == 231
	}
	return false
}

func dwarfHunt(id int32) bool {
	switch id {
	case 20144, 20551, 20555, 20781, 27093, 27214, 27215, 27216:
		return true
	}
	return warsmithHunt(id) || supplyMob(id) || id >= 21646 && id <= 21651
}
func dwarfField(id int32) bool {
	switch id {
	case 30621, 30622, 30673, 30730, 30627, 31646, 31650, 31657, 31653, 31656:
		return true
	}
	return dwarfHunt(id)
}
func (p *gamePack) fullDwarfPack() bool { return p.report.Warsmith && p.report.BountyHunter }

func (p *gamePack) loadDwarfQuests(root string, farm bool) error {
	full := p.fullDwarfPack()
	d := &dwarfPack{forestLines: map[int32][]string{}, destiny: full && hasDestiny(root), alliance: map[int32][3]string{}, pages: map[int32]map[string]string{}, talks: map[int32]map[int32]bool{}, summons: map[int32]*npcData{}}
	dir := filepath.Join(root, "data")
	if full {
		for id, folder := range map[int32]string{31371: "KetraOrcOutpust/KetraOrcSupport", 31378: "VarkaSilenosBarracks/VarkaSilenosSupport"} {
			for offset, names := range [2][3]string{{"no", "friend", "friend"}, {"03", "01", "04"}} {
				npcID := id + int32(offset)
				var pages [3]string
				for k, name := range names {
					h, err := pathHTML(filepath.Join(dir, "scripts/ai/areas", folder, fmt.Sprintf("%d-%s.html", npcID, name)))
					if err != nil {
						return err
					}
					pages[k] = h
				}
				d.alliance[npcID] = pages
			}
		}
	}
	var tunatunMenu string
	extraNPCs := map[int32]bool{}
	for _, q := range dwarfQuests {
		if !full && !northernQuest(q.id) && !villageOrIsland(q.id) && (!p.report.Warsmith || !warsmithTrial(q.id)) {
			continue
		}
		if clanProof(q.id) && !d.destiny {
			continue
		}
		if q.id == 631 || q.id == 20 && !farm || destinyQuest(q.id) && !d.destiny {
			continue
		}
		route, meeting := meetings[q.id]
		delivery, isDelivery := deliveries[q.id]
		if clanProof(q.id) || q.id >= 11 && q.id <= 25 || q.id >= 31 && q.id <= 39 || familyRoutes[q.id] != nil || homeQuest(q.id) || northernQuest(q.id) || villageOrIsland(q.id) || baitFor(q.id) != nil || !full && warsmithTrial(q.id) {
			if _, err := os.Stat(filepath.Join(dir, "scripts/quests", q.name)); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return err
			}
		}
		pages := map[string]string{}
		talk := map[int32]bool{}
		files, err := filepath.Glob(filepath.Join(dir, "scripts/quests", q.name, "*.htm*"))
		if err != nil {
			return err
		}
		if q.id == 620 {
			files = slices.DeleteFunc(files, func(f string) bool { return strings.HasPrefix(filepath.Base(f), "31452-") })
			files, err = p.loadSepulcherManagers(root, d, files, extraNPCs)
			if err != nil {
				return err
			}
		}
		if len(files) != map[int32]int{501: 40, 503: 86, 11: 9, 12: 9, 13: 5, 14: 5, 15: 9, 16: 23, 17: 23, 18: 9, 19: 7, 20: 12, 21: 44, 22: 77, 23: 55, 24: 69, 25: 80, 27: 12, 28: 12, 29: 12, 30: 12, 31: 25, 32: 25, 33: 19, 34: 20, 35: 13, 36: 10, 37: 24, 38: 22, 39: 12, 42: 15, 43: 15, 44: 15, 45: 22, 46: 22, 47: 22, 48: 22, 49: 22, 50: 7, 51: 7, 52: 7, 53: 7, 101: 18, 102: 18, 103: 17, 104: 9, 105: 9, 106: 11, 108: 34, 107: 12, 109: 10, 110: 10, 111: 38, 115: 39, 116: 9, 117: 24, 118: 31, 112: 6, 113: 6, 114: 106, 119: 16, 120: 177, 121: 6, 619: 9, 620: 29, 348: 98, 234: 58, 235: 34, 241: 59, 242: 37, 246: 15, 247: 12, 373: 57, 216: 52, 221: 109, 225: 54, 231: 40, 99: 72, 100: 72, 605: 28, 611: 28, 609: 13, 615: 13, 624: 7}[q.id] {
			return fmt.Errorf("incomplete dwarf pages %d: %d", q.id, len(files))
		}
		for _, f := range files {
			name := filepath.Base(f)
			if (q.id != 16 || name != "altar_nocrystal.htm") && (q.id != 115 || !strings.HasPrefix(name, "Sculpture-")) {
				prefix, _, _ := strings.Cut(name, "-")
				id, err := strconv.Atoi(prefix)
				if err != nil {
					return err
				}
				if q.id >= 200 || q.id >= 11 && q.id <= 25 || q.id >= 31 && q.id <= 39 || familyRoutes[q.id] != nil || homeQuest(q.id) || northernQuest(q.id) || villageOrIsland(q.id) || baitFor(q.id) != nil {
					talk[int32(id)] = true
				}
			}
			h, err := pathHTML(f)
			if err != nil {
				return err
			}
			if q.id == 348 && name == "30864-35.htm" {
				h = strings.Split(h, `<a action="bypass Script Q00348_AnArrogantSearch 30864-37.htm"`)[0] + "</body></html>"
			}
			pages[name] = h
		}
		if clanProof(q.id) {
			for id := range talk {
				if id == 30765 {
					continue
				}
				extraNPCs[id] = true
			}
			for _, id := range proofMobs[q.id] {
				extraNPCs[id] = true
			}
			for _, id := range proofItems[q.id] {
				item, e := p.readItem(root, id)
				if e != nil {
					return e
				}
				p.defs[id] = item
			}
		}
		if q.id == 118 {
			folder := filepath.Join(dir, "scripts/village_master/ClanMaster")
			menu, err := pathHTML(filepath.Join(folder, "9000-12.htm"))
			if err != nil {
				return err
			}
			d.academyForm, err = pathHTML(filepath.Join(folder, "9000-12a.htm"))
			if err != nil {
				return err
			}
			for _, line := range strings.Split(menu, "\n") {
				if hasBypass(line, academyOpen) {
					d.academyLink = strings.TrimSpace(line)
					break
				}
			}
			if d.academyLink == "" || !hasBypass(d.academyForm, "npc_%objectId%_create_academy $name") {
				return fmt.Errorf("incomplete academy form")
			}
		}
		if q.id == 115 {
			for id := range iceSculptures {
				talk[id] = true
			}
			raw, err := os.ReadFile(filepath.Join(dir, "scripts/quests", q.name, "speech.json"))
			if err != nil {
				return err
			}
			var lines []string
			if json.Unmarshal(raw, &lines) != nil || len(lines) != 4 {
				return fmt.Errorf("invalid Rafforty speech")
			}
			d.forestLines[115] = lines
		}
		if q.id == 619 {
			if err := p.loadRelics(root, q, pages, extraNPCs); err != nil {
				return err
			}
		} else if q.id == 620 {
			extraNPCs[31453] = true
			if err := p.loadGoblets(root, d, pages, q.name); err != nil {
				return err
			}
		} else if northernQuest(q.id) {
			if err := p.loadNorthern(root, q, pages, extraNPCs); err != nil {
				return err
			}
		}
		if villageOrIsland(q.id) {
			if err := p.loadVillageWeapon(root, q, pages, extraNPCs); err != nil {
				return err
			}
		}
		if homeQuest(q.id) {
			if err := p.loadHome(root, q, pages, extraNPCs); err != nil {
				return err
			}
		}
		if route := familyRoutes[q.id]; route != nil {
			if err := p.loadFamily(root, d, q, pages, extraNPCs); err != nil {
				return err
			}
		}
		if formalSteps[q.id] != nil {
			if q.id != 37 && d.pages[37] == nil {
				return fmt.Errorf("quest %d missing formal wear", q.id)
			}
			if err := p.loadFormal(root, q, pages, extraNPCs); err != nil {
				return err
			}
		}
		if q.id == 31 || q.id == 32 || q.id == 38 || q.id == 39 {
			items := []int32{7252}
			if q.id == 32 {
				items = []int32{7165, 7166, 3031, 1866, 1868, 6843, 7680, 7683}
				extraNPCs[20135] = true
			}
			if q.id == 38 {
				items = []int32{7173, 7174, 7175, 7176, 7177, 45, 627, 1123, 605}
			}
			if q.id == 39 {
				items = []int32{7178, 7179, 7180, 7181, 6521, 6529, 6535}
			}
			for _, id := range gludioMobs[q.id] {
				extraNPCs[id] = true
			}
			for id := range talk {
				extraNPCs[id] = true
			}
			for _, id := range items {
				if _, ok := p.defs[id]; ok {
					continue
				}
				item, err := p.readItem(root, id)
				if err != nil {
					return err
				}
				p.defs[id] = item
			}
			if err := checkCollectionPages(q, pages); err != nil {
				return err
			}
		}
		if r := baitFor(q.id); r != nil {
			if err := r.checkPages(q, pages); err != nil {
				return err
			}
			extraNPCs[r.fisherman] = true
			items := []int32{r.lure, r.material}
			if q.id == r.delivery {
				if d.pages[r.prerequisite] == nil {
					return fmt.Errorf("quest %d missing special bait quest", q.id)
				}
				extraNPCs[r.customer] = true
				items = []int32{r.chest, r.parcel, r.reward}
			} else {
				extraNPCs[r.monster] = true
			}
			for _, id := range items {
				if _, ok := p.defs[id]; ok {
					continue
				}
				item, err := p.readItem(root, id)
				if err != nil {
					return err
				}
				p.defs[id] = item
			}
		}
		if meeting || isDelivery {
			itemID, validate := route.box, route.validate
			if isDelivery {
				itemID, validate = delivery.item, delivery.validate
				extraNPCs[delivery.recipient] = true
			}
			if err := validate(q, pages); err != nil {
				return err
			}
			item, err := p.readItem(root, itemID)
			if err != nil {
				return err
			}
			p.defs[itemID] = item
		}
		if q.id >= 21 && q.id <= 25 {
			items := []int32{7140, 7141}
			lineCount := 5
			if q.id > 21 && d.pages[q.id-1] == nil {
				return fmt.Errorf("quest %d missing prequel", q.id)
			}
			switch q.id {
			case 25:
				items = []int32{7066, 7155, 7157, 7158, 874, 905, 936}
				lineCount = 2
			case 23:
				items = []int32{7063, 7064, 7148, 7149, 7150}
				lineCount = 1
			case 24:
				items = []int32{7065, 7151, 7152, 7153, 7154, 7156}
				lineCount = 1
				for id := int32(21557); id <= 21567; id++ {
					if totemMob(id) {
						extraNPCs[id] = true
					}
				}
			case 22:
				items = []int32{7142, 7143, 7144, 7145, 7146, 7147}
				lineCount = 2
				for id := int32(21553); id <= 21561; id++ {
					if skullMob(id) {
						extraNPCs[id] = true
					}
				}
			}
			for id := range talk {
				if id != 31524 && id != 31525 && id != 31528 && id != 31536 {
					extraNPCs[id] = true
				}
			}
			for _, id := range items {
				item, err := p.readItem(root, id)
				if err != nil {
					return err
				}
				p.defs[id] = item
			}
			raw, err := os.ReadFile(filepath.Join(dir, "scripts/quests", q.name, "speech.json"))
			if err != nil {
				return err
			}
			var lines []string
			if json.Unmarshal(raw, &lines) != nil || len(lines) != lineCount {
				return fmt.Errorf("invalid quest %d speech", q.id)
			}
			d.forestLines[q.id] = lines
			if err := validateForest(q, pages); err != nil {
				return err
			}
		}
		if q.id == 19 || q.id == 20 {
			if err := validateFarmPages(q, pages); err != nil {
				return err
			}
			if tunatunMenu == "" {
				tunatunMenu, err = pathHTML(filepath.Join(dir, "scripts/ai/areas/BeastFarm/Tunatun/31537.html"))
				if err != nil {
					return err
				}
				if !hasBypass(tunatunMenu, "Script") {
					return fmt.Errorf("missing Tunatun quest menu")
				}
				extraNPCs[tunatun] = true
			}
			id := int32(youngMeat)
			if q.id == 20 {
				id = jewelOfInnocence
			}
			item, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = item
		}
		if q.id >= 15 && q.id <= 18 {
			if err := validateRunePages(q, pages); err != nil {
				return err
			}
			if q.id == 18 {
				for i, file := range []string{"31555-09.html", "31555-01.html", "31555-07.html"} {
					h, err := pathHTML(filepath.Join(dir, "scripts/ai/others/Abercrombie", file))
					if err != nil {
						return err
					}
					if !hasBypass(h, "Script") {
						return fmt.Errorf("missing quest menu in %s", file)
					}
					d.abercrombie[i] = h
				}
			}
			for npcID := range talk {
				extraNPCs[npcID] = true
			}
			for _, itemID := range map[int32][]int32{16: {sealCrystal}, 17: {saintBlood}, 18: {supplyBox, 7246, 7247}}[q.id] {
				item, err := p.readItem(root, itemID)
				if err != nil {
					return err
				}
				p.defs[itemID] = item
			}
		}
		if q.id == 99 {
			for _, id := range []int32{31594, 31623, 31600, 31601, 31646, 31649, 31650, 31654, 31655, 31657} {
				talk[id] = true
			}
		}
		if q.id == 100 {
			for _, id := range []int32{31592, 31273, 31597, 31596, 31646, 31648, 31653, 31654, 31655, 31656} {
				talk[id] = true
			}
		}
		d.pages[q.id] = pages
		d.talks[q.id] = talk
	}
	if len(d.pages) == 0 && !p.report.Warsmith {
		return nil
	}
	trials := p.report.Warsmith
	var ranges [][2]int32
	if trials {
		for _, id := range []int32{216, 221, 231} {
			if d.pages[id] == nil {
				return fmt.Errorf("missing Warsmith trial %d", id)
			}
		}
		if err := p.ensureTrialRecipes(root); err != nil {
			return err
		}
		ranges = [][2]int32{{2864, 2878}, {2916, 2916}, {3023, 3025}, {3030, 3030}, {3119, 3139}, {3238, 3275}, {3428, 3428}, {7562, 7562}, {1867, 1867}}
		if !full {
			// npc.go preloads these fields only with DwarfWarehouseChange2.
			for id := int32(20000); id < 30000; id++ {
				if warsmithHunt(id) {
					extraNPCs[id] = true
				}
			}
			for _, id := range []int32{30621, 30622, 30673} {
				extraNPCs[id] = true
			}
		}
	}
	if full {
		ranges = append(ranges, [][2]int32{{1661, 1661}, {7202, 7205}, {7211, 7216}, {7221, 7226}, {7237, 7238}, {7242, 7243}, {2784, 2809}, {6622, 6622}, {7080, 7081}, {7108, 7109}, {7297, 7298}, {7328, 7329}, {7359, 7360}, {7390, 7391}, {7421, 7422}, {7452, 7453}, {7514, 7515}, {7607, 7608}}...)
	}
	for _, pair := range ranges {
		for id := pair[0]; id <= pair[1]; id++ {
			if _, ok := p.defs[id]; ok {
				continue
			}
			item, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = item
		}
	}
	if d.destiny {
		// Blood Queen drops the Blood Mark needed to reach clan level 3.
		extraNPCs[18001] = true
		if err := p.loadDestiny(root, d); err != nil {
			return err
		}
	}
	if len(d.managers) > 0 {
		if err := d.loadTombDoors(root, extraNPCs); err != nil {
			return err
		}
	}
	if err := p.appendProfessionSpawns(root, extraNPCs); err != nil {
		return err
	}
	seen := map[int32]bool{30556: p.tomaData != nil}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			seen[id] = true
			if id == tunatun && tunatunMenu != "" {
				n.data.pages = map[int]string{0: tunatunMenu}
			}
			if id == abercrombie && d.pages[18] != nil {
				n.data.pages = map[int]string{0: d.abercrombie[0]}
			}
			if h := d.gatePages[id]; h != "" {
				if !d.sepulchers[(id-31925)/5].includes(n.point) {
					return fmt.Errorf("misplaced sepulcher gatekeeper %d", id)
				}
				n.data.pages = map[int]string{0: h}
			}
			if h := d.managers[id]; h != nil {
				n.data.pages = map[int]string{0: h[""]}
			}
			if pages, ok := d.alliance[id]; ok {
				n.data.pages = map[int]string{0: pages[1]}
			}
			for _, talk := range d.talks {
				if !talk[id] || hasBypass(n.data.pages[0], "Script") {
					continue
				}
				if id == 32020 && d.pages[115] != nil {
					h, err := pathHTML(filepath.Join(dir, "scripts/ai/areas/FrozenLabyrinth/Rafforty/32020.html"))
					if err != nil {
						return err
					}
					n.data.pages = map[int]string{0: h}
				}
				if id == 31453 && (d.pages[119] != nil || d.pages[620] != nil) {
					h, err := pathHTML(filepath.Join(dir, "scripts/ai/areas/ImperialTomb/FourSepulchers/31453.html"))
					if err != nil {
						return err
					}
					n.data.pages = map[int]string{0: h}
				}
				if id == 30144 && d.pages[103] != nil {
					h, err := pathHTML(filepath.Join(dir, "scripts/ai/others/HealerTrainer/30144.html"))
					if err != nil {
						return err
					}
					if n.data.pages == nil {
						n.data.pages = map[int]string{}
					}
					n.data.pages[0] = h
				}
				if id == 30116 {
					if err := loadDustinMenu(dir, n); err != nil {
						return err
					}
				}
				for _, folder := range []string{"default", "fisherman", "merchant", "warehouse", "trainer", "villagemaster", "guard", "petmanager"} {
					f := filepath.Join(dir, "html", folder, fmt.Sprint(id)+".htm")
					if h, err := pathHTML(f); err == nil && hasBypass(h, "Script") {
						if n.data.pages == nil {
							n.data.pages = map[int]string{}
						}
						n.data.pages[0] = h
						break
					}
				}
				if d.destiny && destinyNPC(id) && !hasBypass(n.data.pages[0], "Script") {
					if n.data.pages == nil {
						n.data.pages = map[int]string{}
					}
					n.data.pages[0] = destinyMenu(n.data.pages[0])
				}
				if !hasBypass(n.data.pages[0], "Script") {
					return fmt.Errorf("missing dwarf menu %d", id)
				}
			}
		}
	}
	var summons []int32
	if trials {
		summons = append(summons, 20150)
	}
	if full {
		summons = append(summons, 27092, 30628, 27259, 27248, 27309, 27260, 27249, 27308, 31601, 31596)
	}
	if d.pages[21] != nil {
		summons = append(summons, 31524, 31525)
	}
	if d.pages[22] != nil {
		summons = append(summons, 31528, 27217)
	}
	if d.pages[114] != nil {
		summons = append(summons, managerGolem)
	}
	if d.pages[25] != nil {
		summons = append(summons, 31536, 27218)
	}
	if d.pages[115] != nil {
		summons = append(summons, 32019)
	}
	for _, q := range dwarfQuests {
		if clanProof(q.id) && d.pages[q.id] != nil {
			summons = append(summons, proofSummons[q.id]...)
		}
	}
	for _, id := range summons {
		lo := id / 100 * 100
		rows, err := readXMLNPCBatch(filepath.Join(dir, "stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			return err
		}
		for _, def := range rows {
			if def.ID != id {
				continue
			}
			if id < 30000 {
				if def.Type != "Monster" || !def.validateCombat(id == 27217 || id == 27218 || id == managerGolem) {
					return fmt.Errorf("invalid dwarf summon %d %s", id, def.Type)
				}
				def.armed, err = p.monsterArmed(root, def.Equipment.RightHand)
				if err != nil {
					return err
				}
			} else if err = def.loadPages(dir); err != nil {
				return err
			}
			if (id == 31524 || id == 31525 || id == 31528 || id == 31536) && !hasBypass(def.pages[0], "Script") {
				return fmt.Errorf("missing forest menu %d", id)
			}
			d.summons[id] = def
			seen[id] = true
		}
		if d.summons[id] == nil {
			return fmt.Errorf("missing dwarf summon %d", id)
		}
	}
	missing := map[int32]bool{}
	for q, mobs := range proofMobs {
		if d.pages[q] != nil {
			for _, id := range mobs {
				if !seen[id] {
					missing[id] = true
				}
			}
		}
	}
	for id := range d.gatePages {
		if !seen[id] {
			missing[id] = true
		}
	}
	for id := range d.managers {
		if !seen[id] {
			missing[id] = true
		}
	}
	for _, talk := range d.talks {
		for id := range talk {
			if !seen[id] && d.summons[id] == nil {
				missing[id] = true
			}
		}
	}
	for id := int32(20000); id < 30000; id++ {
		if !seen[id] && (full && dwarfHunt(id) || trials && warsmithHunt(id)) {
			missing[id] = true
		}
	}
	if d.pages[22] != nil {
		var day, night bool
		for _, mob := range p.mobiles {
			if skullMob(mob.data.ID) {
				day = day || mob.inPeriod(false)
				night = night || mob.inPeriod(true)
			}
		}
		if !day || !night {
			return fmt.Errorf("missing forest skull monsters: day=%t night=%t", day, night)
		}
	}
	if d.pages[117] != nil {
		for _, id := range []int32{22023, 22024} {
			if !seen[id] {
				missing[id] = true
			}
		}
	}
	if d.pages[619] != nil {
		for _, id := range []int32{21798, 21799, 21800} {
			if !seen[id] {
				missing[id] = true
			}
		}
	}
	if d.pages[118] != nil {
		for _, id := range []int32{20919, 20920, 20921, 20927} {
			if !seen[id] {
				missing[id] = true
			}
		}
	}
	if d.pages[111] != nil {
		sources := map[int32]bool{}
		for mob, drop := range elrokianDrops {
			if seen[mob] {
				sources[drop.item] = true
			}
		}
		for _, item := range []int32{8768, 8770, 8771, 8772} {
			if !sources[item] {
				return fmt.Errorf("quest 111 missing monster for %d", item)
			}
		}
	}
	for mob, q := range villageKills {
		if d.pages[q] != nil && !seen[mob] {
			missing[mob] = true
		}
	}
	for q, r := range familyRoutes {
		if d.pages[q] != nil {
			for _, id := range r.mobs {
				if !seen[id] {
					missing[id] = true
				}
			}
		}
	}
	for q, mobs := range gludioMobs {
		for _, id := range mobs {
			if d.pages[q] != nil && !seen[id] {
				missing[id] = true
			}
		}
	}
	for npc, drop := range formalHunts {
		if d.pages[drop.quest] != nil && !seen[npc] {
			missing[npc] = true
		}
	}
	if d.pages[32] != nil && !seen[20135] {
		missing[20135] = true
	}
	for _, r := range baitRoutes {
		if d.pages[r.prerequisite] != nil && !seen[r.monster] {
			missing[r.monster] = true
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing dwarf spawns %v", missing)
	}
	if d.pages[24] != nil {
		if err := p.loadHellmann(root, d); err != nil {
			return err
		}
	}
	if len(d.babies) > 0 {
		if err := p.loadTickets(root, d); err != nil {
			return err
		}
	}
	p.dwarves = d
	return nil
}
func dwarfQuestMonster(id int32) bool {
	switch id {
	case 27178, 27179, 27180, 27181, 27173, 27174, 27175, 27176, 27177, 27182, 27183, 27184, 27113, 27317, 27092, 27093, 27133, 27214, 27215, 27216, 27248, 27249, 27259, 27260, 27308, 27309:
		return true
	}
	return false
}
