// Adapted from CT0 0.1.27 Q00101–Q00108. See NOTICE.
package interlude

import "fmt"

var villageKills = map[int32]int32{
	20361: 101, 20362: 101, 20013: 102, 20019: 102,
	20015: 103, 20020: 103, 20455: 103, 20517: 103, 20518: 103,
	27003: 104, 27004: 104, 27005: 104,
	27059: 105, 27060: 105, 27061: 105, 27062: 105, 27064: 105, 27065: 105, 27067: 105, 27068: 105,
	27070: 106, 27041: 107, 20323: 108, 20324: 108, 20480: 108,
}
var medicineFor = map[int32]int32{30217: 1131, 30219: 1132, 30221: 1133, 30285: 1134}

// Persist deliveries with the same conditional update as the item debit.
// Stage 5 starts with no deliveries. Intermediate masks still display cond 5.
const (
	medicineBase = 500
	allMedicines = 0b1111
)

func villageOrIsland(q int32) bool {
	return villageWeapon(q) || q >= 109 && q <= 111 || q == 115 || q == 116 || q == 117 || q == 118
}
func villageWeapon(q int32) bool { return q >= 101 && q <= 108 }

func (p *gamePack) loadVillageWeapon(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	ids := []int32{1060, 4412, 4413, 4414, 4415, 4416, 5789, 5790}
	var npcs []int32
	var links [][2]string
	var required []string
	// Validate both direct talk pages and event links.
	switch q.id {
	case 101:
		ids = append(ids, 738, 739, 740, 741, 742, 796, 937)
		npcs = []int32{30008, 30283}
		links = [][2]string{{"30008-02", "30008-02a"}, {"30008-02a", "30008-02b"}, {"30008-02b", "30008-03"}, {"30283-01", "30283-02"}, {"30283-05", "30283-06"}}
		required = []string{"30008-01", "30008-01a", "30008-03a", "30008-04", "30008-05", "30008-05a", "30008-06", "30283-03", "30283-04", "30283-04a"}
	case 102:
		ids = append(ids, 743, 744, 746, 964, 965, 966, 1130, 1131, 1132, 1133, 1134, 1835, 2509)
		npcs = []int32{30284, 30156, 30217, 30219, 30221, 30285}
		links = [][2]string{{"30284-07", "30284-02"}}
		required = []string{"30284-00", "30284-03", "30284-04", "30284-05", "30284-06", "30284-08", "30284-09", "30156-03", "30156-04", "30156-05", "30156-06", "30156-07", "30217-01", "30219-01", "30221-01", "30285-01"}
	case 103:
		ids = append(ids, 968, 969, 970, 971, 972, 973, 974, 975, 1107, 1835, 2509)
		npcs = []int32{30307, 30132, 30144}
		links = [][2]string{{"30307-03", "30307-04"}, {"30307-04", "30307-05"}}
		required = []string{"30307-00", "30307-02", "30307-06", "30307-07", "30132-01", "30132-02", "30132-03", "30132-04", "30132-05", "30132-06", "30144-01", "30144-02", "30144-03", "30144-04"}
	case 104:
		ids = append(ids, 747, 748, 1135, 1136, 1137, 1835, 2509)
		npcs = []int32{30017, 30041, 30043, 30045}
		links = [][2]string{{"30017-02", "30017-03"}}
		required = []string{"30017-00", "30017-01", "30017-04", "30017-05", "30041-01", "30043-01", "30045-01"}
	case 105:
		ids = append(ids, 754, 981, 1836, 1837, 1838, 1839, 1840, 1841, 1842, 1843, 1844, 1845)
		npcs = []int32{30218}
		links = [][2]string{{"30218-02", "30218-03"}, {"30218-03", "30218-04"}}
		required = []string{"30218-00", "30218-01", "30218-05", "30218-06", "30218-07", "30218-08"}
	case 106:
		ids = append(ids, 984, 985, 986, 987, 988, 989, 1835, 2509)
		npcs = []int32{30358, 30133}
		links = [][2]string{{"30358-03", "30358-04"}, {"30358-04", "30358-05"}}
		required = []string{"30358-00", "30358-02", "30358-06", "30358-07", "30133-01", "30133-02", "30133-03", "30133-04"}
	case 107:
		ids = append(ids, 1510, 1553, 1554, 1555, 1556, 1557, 1558)
		npcs = []int32{30568, 30580}
		links = [][2]string{{"30568-02", "30568-03"}, {"30568-05", "30568-06"}, {"30568-05", "30568-07"}, {"30568-08", "30568-06"}, {"30568-08", "30568-09"}}
		required = []string{"30568-00", "30568-01", "30568-04", "30568-10", "30580-01"}
	case 108:
		ids = append(ids, 1511, 1559, 1560, 1561, 1562, 1563, 1564, 1565, 1566, 1567, 1568, 1569, 1570, 1571)
		npcs = []int32{30523, 30516, 30521, 30522, 30526, 30529, 30555}
		links = [][2]string{{"30523-02", "30523-03"}, {"30555-01", "30555-02"}, {"30526-01", "30526-02"}}
		for n, last := range map[int32]int{30523: 8, 30516: 2, 30521: 3, 30522: 4, 30526: 8, 30529: 3, 30555: 5} {
			for i := 1; i <= last; i++ {
				required = append(required, fmt.Sprintf("%d-%02d", n, i))
			}
		}
		required = append(required, "30523-00")
	case 109:
		ids = []int32{57, 7246, 7247, 8083}
		npcs = []int32{31553, 31554, 32015}
		required = []string{"31553-00", "31553-00a", "31553-01", "31553-01a", "31553-02", "31553-03", "31554-01", "31554-02", "32015-01", "32015-02"}
		links = [][2]string{
			{"31553-00", "31553-01"},
			{"31553-02", "31553-03"},
			{"31554-01", "31554-02"},
			{"32015-01", "32015-02"},
		}
	case 110:
		ids = []int32{57, 8777}
		npcs = []int32{31338, 32113}
		required = []string{"31338-00", "31338-01", "31338-01a", "31338-01b", "31338-01c", "31338-02", "32113-01", "32113-02", "32113-02a", "32113-03"}
		links = [][2]string{
			{"31338-01", "31338-01a"},
			{"31338-01a", "31338-01b"},
			{"31338-01b", "31338-02"},
			{"32113-01", "32113-02"},
			{"32113-02", "32113-02a"},
			{"32113-02a", "32113-03"},
		}
	case 115:
		// This bypass is a Java event, not a file. It returns Sculpture-04.htm.
		if !hasBypass(pages["Sculpture-06.htm"], "Script "+q.name+" Sculpture-04a.htm") {
			return fmt.Errorf("missing sculpture search event")
		}
		ids = []int32{57, 8079, 8080, 8081, 8082}
		npcs = []int32{32018, 32020, 32021, 32022, 32077, 32078, 32079}
		required = []string{"32018-01", "32018-02", "32018-03", "32018-04", "32018-05", "32020-00", "32020-01", "32020-02", "32020-03", "32020-04", "32020-05", "32020-06", "32020-07", "32020-07a", "32020-08", "32020-08a", "32020-09", "32020-10", "32020-11", "32020-12", "32020-13", "32020-14", "32020-15", "32020-16", "32020-17", "32020-18", "32020-19", "32020-20", "32022-01", "32022-02", "32022-03", "Sculpture-01", "Sculpture-02", "Sculpture-03", "Sculpture-04", "Sculpture-05", "Sculpture-06", "Sculpture-07", "Sculpture-08"}
		links = [][2]string{{"32018-03", "32018-04"}, {"32020-01", "32020-02"}, {"32020-04", "32020-05"}, {"32020-04", "32020-06"}, {"32020-05", "32020-07"}, {"32020-05", "32020-07a"}, {"32020-07", "32020-08"}, {"32020-07", "32020-08a"}, {"32020-07a", "32020-09"}, {"32020-07a", "32020-10"}, {"32020-07a", "32020-12"}, {"32020-08", "32020-09"}, {"32020-08", "32020-10"}, {"32020-08", "32020-12"}, {"32020-09", "32020-10"}, {"32020-09", "32020-12"}, {"32020-10", "32020-09"}, {"32020-10", "32020-12"}, {"32020-11", "32020-09"}, {"32020-11", "32020-10"}, {"32020-11", "32020-12"}, {"32020-15", "32020-16"}, {"32020-17", "32020-18"}, {"32020-17", "32020-19"}, {"32022-01", "32022-02"}, {"Sculpture-03", "Sculpture-04"}, {"Sculpture-03", "Sculpture-05"}}
	case 116:
		ids = []int32{57, 1463, 1661, 1833, 5589, 8098}
		npcs = []int32{30535, 32052}
		required = []string{"30535-00", "30535-01", "30535-02", "30535-03", "30535-04", "30535-05", "32052-00", "32052-01", "32052-02"}
		links = [][2]string{{"30535-01", "30535-02"}, {"30535-03", "30535-05"}, {"32052-00", "32052-01"}}
		for _, choice := range []string{"materials", "adena"} {
			if !hasBypass(pages["32052-01.htm"], "Script "+q.name+" "+choice) {
				return fmt.Errorf("missing Obi reward %s", choice)
			}
		}
	case 117:
		ids = []int32{8495, 8488}
		npcs = []int32{32052, 32053, 32054, 32055, 32076, 22023, 22024}
		if err := checkNorthernPages(q, pages, []string{"32052-01.htm", "32052-02.htm", "32052-03.htm", "32052-04.htm", "32052-05.htm", "32052-06.htm", "32053-00.htm", "32053-01.htm", "32053-02.htm", "32053-03.htm", "32053-04.htm", "32053-05.htm", "32053-06.htm", "32054-01.htm", "32054-02.htm", "32054-03.htm", "32055-01.htm", "32055-02.htm", "32055-03.htm", "32055-04.htm", "32055-05.htm", "32076-01.htm", "32076-02.htm", "32076-03.htm"}, [][2]string{{"32052-01.htm", "32052-02.htm"}, {"32052-03.htm", "32052-04.htm"}, {"32052-05.htm", "32052-06.htm"}, {"32053-01.htm", "32053-02.htm"}, {"32053-03.htm", "32053-04.htm"}, {"32053-05.htm", "32053-06.htm"}, {"32054-01.htm", "32054-02.htm"}, {"32054-02.htm", "32054-03.htm"}, {"32055-01.htm", "32055-02.htm"}, {"32055-03.htm", "32055-04.htm"}, {"32076-01.htm", "32076-02.htm"}}); err != nil {
			return err
		}
	case 118:
		ids = []int32{1458, 8062, 8063, 7850, 7851, 7852, 7853, 7854, 7855, 7856, 7857, 7858, 7859}
		npcs = []int32{30298, 20919, 20920, 20921, 20927}
		if err := checkNorthernPages(q, pages, []string{"30298-01.htm", "30298-02.htm", "30298-02a.htm", "30298-02b.html", "30298-03.htm", "30298-04.html", "30298-05.html", "30298-05a.html", "30298-05b.html", "30298-05c.html", "30298-05d.html", "30298-05e.html", "30298-05f.html", "30298-05g.html", "30298-06.html", "30298-06a.html", "30298-06b.html", "30298-06c.html", "30298-06d.html", "30298-06e.html", "30298-07.html", "30298-08.html", "30298-09.html", "30298-10.html", "30298-11.html", "30298-11a.html", "30298-12.html", "30298-14.html", "30298-15.html", "30298-16.html", "30298-17.html"}, [][2]string{{"30298-01.htm", "30298-03.htm"}, {"30298-05.html", "30298-05a.html"}, {"30298-05.html", "30298-05b.html"}, {"30298-05.html", "30298-05c.html"}, {"30298-05a.html", "30298-05d.html"}, {"30298-05a.html", "30298-05g.html"}, {"30298-05b.html", "30298-05e.html"}, {"30298-05b.html", "30298-05g.html"}, {"30298-05c.html", "30298-05f.html"}, {"30298-05c.html", "30298-05g.html"}, {"30298-08.html", "30298-10.html"}}); err != nil {
			return err
		}
	case 111:
		ids = []int32{57, 8763, 8764, 8768, 8769, 8770, 8771, 8772, 8773}
		npcs = []int32{32113, 32114, 32115, 32116}
		for id := range elrokianDrops {
			extra[id] = true
		}
		required = []string{"32113-000", "32113-001", "32113-001a", "32113-001b", "32113-001c", "32113-002", "32113-003", "32113-004", "32113-005", "32113-006", "32113-007", "32113-008", "32113-009", "32113-010", "32113-011", "32113-012", "32113-013", "32113-014", "32113-015", "32113-016", "32113-017", "32113-018", "32114-001", "32115-001", "32115-002", "32115-003", "32115-004", "32115-005", "32115-006", "32115-007", "32116-001", "32116-002", "32116-003", "32116-004", "32116-005", "32116-006", "32116-007", "32116-008"}
		links = [][2]string{
			{"32113-001", "32113-001a"},
			{"32113-001a", "32113-001b"},
			{"32113-001a", "32113-001c"},
			{"32113-001b", "32113-002"},
			{"32113-003", "32113-004"},
			{"32113-004", "32113-005"},
			{"32113-005", "32113-006"},
			{"32113-006", "32113-007"},
			{"32113-007", "32113-008"},
			{"32113-008", "32113-009"},
			{"32113-010", "32113-011"},
			{"32113-011", "32113-012"},
			{"32113-012", "32113-013"},
			{"32113-013", "32113-014"},
			{"32113-014", "32113-015"},
			{"32113-015", "32113-016"},
			{"32113-016", "32113-017"},
			{"32113-017", "32113-018"},
			{"32115-001", "32115-002"},
			{"32115-003", "32115-004"},
			{"32115-004", "32115-005"},
			{"32115-005", "32115-006"},
			{"32116-001", "32116-002"},
			{"32116-002", "32116-003"},
			{"32116-004", "32116-005"},
			{"32116-006", "32116-007"},
		}
	default:
		return fmt.Errorf("unknown village quest %d", q.id)
	}
	for _, name := range required {
		if pages[name+".htm"] == "" {
			return fmt.Errorf("quest %d missing page %s", q.id, name)
		}
	}
	for _, link := range links {
		if !hasBypass(pages[link[0]+".htm"], "Script "+q.name+" "+link[1]+".htm") || pages[link[1]+".htm"] == "" {
			return fmt.Errorf("quest %d missing link %s", q.id, link[0])
		}
	}
	if q.id == 104 {
		localizeMirrors(pages)
	}
	for _, id := range npcs {
		extra[id] = true
	}
	for id, quest := range villageKills {
		if q.id == quest {
			extra[id] = true
		}
	}
	for _, id := range ids {
		if _, ok := p.defs[id]; !ok {
			d, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = d
		}
	}
	if d := p.defs[748]; q.id == 104 && (d.stackable || d.slot != 7 || d.mask != 16384) {
		return fmt.Errorf("invalid Gallint wand 748")
	}
	return nil
}

// Player.ini enables AltNewCharAlwaysIsNewbie in 0.1.27.
// These CT0 scripts share NEWBIE_SHOTS_RECEIVED. Count durable completions
// under the character lock, never the number of unspent shots.
func noviceShotQuest(id int32) bool {
	switch id {
	case 101, 102, 103, 104, 105, 106, 107, 108, 257, 260, 265, 273, 293:
		return true
	}
	return false
}
func (x *dwarfStep) villageReward() {
	mage := x.class >= 10 && x.class <= 17 || x.class >= 25 && x.class <= 30 || x.class >= 38 && x.class <= 43 || x.class >= 49 && x.class <= 52 || x.class >= 94 && x.class <= 98 || x.class >= 103 && x.class <= 105 || x.class >= 110 && x.class <= 112 || x.class == 115 || x.class == 116
	switch x.q {
	case 101:
		x.swap(738)
	case 102:
		if mage {
			x.swap(744)
		} else {
			x.swap(743)
		}
	case 103:
		x.swap(975)
	case 104:
		x.swap(747)
	case 105:
		if mage {
			x.swap(754)
		} else {
			x.swap(981)
		}
	case 106:
		x.swap(989)
	case 107:
		x.swap(1510)
		mage = false
	case 108:
		x.swap(1511)
	}
	if x.q == 102 || x.q == 103 || x.q == 104 || x.q == 106 {
		if mage {
			x.delta[2509] = 500
		} else {
			x.delta[1835] = 1000
		}
	}
	if x.noviceAwards < 2 {
		if mage {
			x.delta[5790] = 3000
		} else {
			x.delta[5789] = 7000
		}
	}
	x.delta[1060] = 100
	for id := int32(4412); id <= 4416; id++ {
		x.delta[id] = 10
	}
	x.stage = -1
}
func (x *dwarfStep) solidarity() {
	if x.action == "kill" {
		if x.stage == 2 && villageKills[x.n] == 101 && x.roll(5) == 0 {
			if !x.has(741) {
				x.swap(741)
			} else if !x.has(740) {
				x.swap(740)
			}
			if x.has(740, 741) {
				x.stage = 3
			}
		}
		return
	}
	if x.n == 30008 {
		if x.stage == 0 {
			switch {
			case x.race != 0:
				x.page = "30008-01a.htm"
			case x.level < 9:
				x.page = "30008-01.htm"
			case x.action == "talk":
				x.page = "30008-02.htm"
			case x.action == "30008-03.htm":
				x.stage = 1
				x.swap(796)
			}
		} else if x.action == "talk" && x.stage > 0 && x.stage <= 5 {
			x.page = [...]string{"", "30008-04.htm", "30008-03a.htm", "30008-06.htm", "30008-05.htm", "30008-05a.htm"}[x.stage]
			if x.stage == 4 && x.has(742) {
				x.stage = 5
				x.swap(-742, 739)
			}
		}
		return
	}
	if x.n != 30283 {
		return
	}
	switch x.action {
	case "talk":
		x.page = map[int32]string{1: "30283-01.htm", 2: "30283-03.htm", 3: "30283-04.htm", 4: "30283-04a.htm", 5: "30283-05.htm"}[x.stage]
		if x.stage == 3 && x.has(937, 740, 741) {
			x.stage = 4
			x.swap(-937, -740, -741, 742)
		}
	case "30283-02.htm":
		if x.stage == 1 && x.has(796) {
			x.stage = 2
			x.swap(-796, 937)
		}
	case "30283-06.htm":
		if x.stage == 5 && x.has(739) {
			x.swap(-739)
			x.villageReward()
		}
	}
}
func (x *dwarfStep) spores() {
	if x.action == "kill" {
		if x.stage == 2 && villageKills[x.n] == 102 && x.roll(10) < 3 {
			x.swap(966)
			if x.count(966) >= 10 {
				x.stage = 3
			}
		}
		return
	}
	if x.n == 30284 && x.stage == 0 {
		switch {
		case x.race != 1:
			x.page = "30284-00.htm"
		case x.level < 12:
			x.page = "30284-08.htm"
		case x.action == "talk":
			x.page = "30284-07.htm"
		case x.action == "30284-02.htm":
			x.stage = 1
			x.swap(964)
		}
		return
	}
	if x.action != "talk" {
		return
	}
	cond := dwarfCond(102, x.stage)
	switch x.n {
	case 30284:
		x.page = map[int32]string{1: "30284-03.htm", 2: "30284-09.htm", 3: "30284-09.htm", 4: "30284-04.htm", 5: "30284-05.htm", 6: "30284-06.htm"}[cond]
		if x.stage == 4 && x.has(1130) {
			x.stage = 5
			x.swap(-1130, 746)
		} else if x.stage == 6 && x.has(746) {
			x.swap(-746)
			x.villageReward()
		}
	case 30156:
		x.page = map[int32]string{1: "30156-03.htm", 2: "30156-04.htm", 3: "30156-05.htm", 4: "30156-06.htm", 5: "30156-07.htm"}[cond]
		if x.stage == 1 && x.has(964) {
			x.stage = 2
			x.swap(-964, 965)
		} else if x.stage == 3 && x.has(965) && x.count(966) >= 10 {
			x.stage = 4
			x.clear(966)
			x.swap(-965, 1130, 1131, 1132, 1133, 1134)
		}
	default:
		item := medicineFor[x.n]
		if item == 0 || cond != 5 {
			return
		}
		x.page = wolfFile(x.n, 1)
		var delivered int32
		if x.stage != 5 {
			delivered = x.stage - medicineBase
		}
		bit := int32(1) << (item - 1131)
		if delivered&bit != 0 || !x.has(item) {
			return
		}
		x.swap(-item)
		delivered |= bit
		if delivered == allMedicines {
			x.stage = 6
		} else {
			x.stage = medicineBase + delivered
		}
	}
}
