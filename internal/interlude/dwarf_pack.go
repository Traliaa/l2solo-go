// CT0 dwarf trials and sagas. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type dwarfQuest struct {
	id, start int32
	name      string
}

var dwarfQuests = []dwarfQuest{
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
	{605, 31371, "Q00605_AllianceWithKetraOrcs"},
	{611, 31378, "Q00611_AllianceWithVarkaSilenos"},
	{609, 31371, "Q00609_MagicalPowerOfWaterPart1"},
	{615, 31378, "Q00615_MagicalPowerOfFirePart1"},
	{631, 31537, "Q00631_DeliciousTopChoiceMeat"},
	{624, 31521, "Q00624_TheFinestIngredientsPart1"},
}

type dwarfPack struct {
	destiny  bool
	alliance map[int32][3]string
	pages    map[int32]map[string]string
	talks    map[int32]map[int32]bool
	summons  map[int32]*npcData
}

func dwarfHunt(id int32) bool {
	switch id {
	case 20079, 20080, 20083, 20154, 20155, 20156, 20168, 20200, 20201, 20202, 20269, 20270, 20271, 20223, 20228, 20157, 20230, 20232, 20234, 20231, 20233, 20144, 20551, 20555, 20781, 27093, 20225, 20229, 27133, 27214, 27215, 27216:
		return true
	}
	return supplyMob(id) || id >= 21646 && id <= 21651
}
func dwarfField(id int32) bool {
	switch id {
	case 30621, 30622, 30673, 30730, 30627, 31646, 31650, 31657, 31653, 31656:
		return true
	}
	return dwarfHunt(id)
}
func (p *gamePack) loadDwarfQuests(root string) error {
	if !p.report.Warsmith || !p.report.BountyHunter {
		return nil
	}
	d := &dwarfPack{hasDestiny(root), map[int32][3]string{}, map[int32]map[string]string{}, map[int32]map[int32]bool{}, map[int32]*npcData{}}
	dir := filepath.Join(root, "data")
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
	for _, q := range dwarfQuests {
		if q.id == 631 || destinyQuest(q.id) && !d.destiny {
			continue
		}
		pages := map[string]string{}
		talk := map[int32]bool{}
		files, err := filepath.Glob(filepath.Join(dir, "scripts/quests", q.name, "*.htm*"))
		if err != nil {
			return err
		}
		if len(files) != map[int32]int{348: 98, 234: 58, 235: 34, 241: 59, 242: 37, 246: 15, 247: 12, 373: 57, 216: 52, 221: 109, 225: 54, 231: 40, 99: 72, 100: 72, 605: 28, 611: 28, 609: 13, 615: 13, 624: 7}[q.id] {
			return fmt.Errorf("incomplete dwarf pages %d: %d", q.id, len(files))
		}
		for _, f := range files {
			name := filepath.Base(f)
			prefix, _, _ := strings.Cut(name, "-")
			id, err := strconv.Atoi(prefix)
			if err != nil {
				return err
			}
			if q.id >= 200 {
				talk[int32(id)] = true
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
	for _, pair := range [][2]int32{{1661, 1661}, {7202, 7205}, {7211, 7216}, {7221, 7226}, {7237, 7238}, {7242, 7243}, {2784, 2809}, {2864, 2878}, {2916, 2916}, {3023, 3025}, {3030, 3030}, {3119, 3139}, {3238, 3275}, {3428, 3428}, {7562, 7562}, {1867, 1867}, {6622, 6622}, {7080, 7081}, {7108, 7109}, {7297, 7298}, {7328, 7329}, {7359, 7360}, {7390, 7391}, {7421, 7422}, {7452, 7453}, {7514, 7515}, {7607, 7608}} {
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
		if err := p.loadDestiny(root, d); err != nil {
			return err
		}
	}
	seen := map[int32]bool{30556: p.tomaData != nil}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			seen[id] = true
			if pages, ok := d.alliance[id]; ok {
				n.data.pages = map[int]string{0: pages[1]}
			}
			for _, talk := range d.talks {
				if !talk[id] || hasBypass(n.data.pages[0], "Script") {
					continue
				}
				for _, folder := range []string{"default", "merchant", "warehouse", "trainer", "villagemaster", "guard"} {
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
	for _, id := range []int32{20150, 27092, 30628, 27259, 27248, 27309, 27260, 27249, 27308, 31601, 31596} {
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
				if def.Type != "Monster" || !def.validMonster() {
					return fmt.Errorf("invalid dwarf summon %d %s", id, def.Type)
				}
				def.armed, err = p.monsterArmed(root, def.Equipment.RightHand)
				if err != nil {
					return err
				}
			} else if err = def.loadPages(dir); err != nil {
				return err
			}
			d.summons[id] = def
			seen[id] = true
		}
		if d.summons[id] == nil {
			return fmt.Errorf("missing dwarf summon %d", id)
		}
	}
	missing := map[int32]bool{}
	for _, talk := range d.talks {
		for id := range talk {
			if !seen[id] && d.summons[id] == nil {
				missing[id] = true
			}
		}
	}
	for id := int32(20000); id < 30000; id++ {
		if dwarfHunt(id) && !seen[id] {
			missing[id] = true
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing dwarf spawns %v", missing)
	}
	p.dwarves = d
	return nil
}
func dwarfQuestMonster(id int32) bool {
	switch id {
	case 27182, 27183, 27184, 27113, 27317, 27092, 27093, 27133, 27214, 27215, 27216, 27248, 27249, 27259, 27260, 27308, 27309:
		return true
	}
	return false
}
