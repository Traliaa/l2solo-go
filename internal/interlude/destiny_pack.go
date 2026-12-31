package interlude

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
)

func hasDestiny(root string) bool {
	_, err := os.Stat(filepath.Join(root, "data/destiny.json"))
	return err == nil
}
func destinyQuest(q int32) bool {
	switch q {
	case 234, 235, 241, 242, 246, 247, 348, 373:
		return true
	}
	return false
}
func destinyNPC(id int32) bool {
	switch id {
	case 30864, 30144, 31001, 30645, 30977, 30978, 30979, 30980, 30760, 30832, 30969, 30166, 30178, 30182, 30692, 30718, 30721, 30738, 30753, 30754, 30759, 30833, 30847, 31002, 31042, 31149, 31272, 31336:
		return true
	}
	return id >= 31027 && id <= 31030 || id >= 31739 && id <= 31748 || id == 31751 || id == 31752
}
func destinyMob(id int32) bool {
	switch id {
	case 20657, 20658, 20829, 20244, 20245, 20813, 20822, 20828, 20965, 20966, 21061, 21066, 21090, 21111, 21115, 21541, 21544, 27113, 27317:
		return true
	}
	return id >= 21508 && id <= 21512
}
func destinyField(id int32) bool { return destinyNPC(id) || destinyMob(id) }
func destinyMenu(h string) string {
	if h == "" {
		h = "<html><body></body></html>"
	}
	return strings.Replace(h, "</body>", `<br><a action="bypass Script">Quest</a></body>`, 1)
}
func destinyDefs(root string, ids ...int32) (map[int32]*npcData, error) {
	defs := map[int32]*npcData{}
	for _, id := range ids {
		if defs[id] != nil {
			continue
		}
		lo := id / 100 * 100
		rows, e := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if e != nil {
			return nil, e
		}
		for _, d := range rows {
			defs[d.ID] = d
		}
		if defs[id] == nil {
			return nil, fmt.Errorf("missing NPC %d", id)
		}
	}
	return defs, nil
}
func (p *gamePack) loadDestiny(root string, d *dwarfPack) error {
	for i, file := range []string{"12526_Wind_Strider.xml.json", "12527_Star_Strider.xml.json", "12528_Twilight_Strider.xml.json"} {
		if err := p.loadPet(root, 4422+int32(i), 12526+int32(i), 55, file, &p.striders[i]); err != nil {
			return err
		}
	}
	if e := p.loadCastle(root); e != nil {
		return e
	}
	if e := p.loadNobleSkills(root); e != nil {
		return e
	}
	if e := p.indexSoulObjects(); e != nil {
		return e
	}
	ids := []int32{31027, 31028, 31029, 31030, 31747, 27182, 27183, 27184}
	defs, e := destinyDefs(root, ids...)
	if e != nil {
		return e
	}
	for _, id := range ids {
		def := defs[id]
		def.pages = map[int]string{0: destinyMenu("")}
		d.summons[id] = def
	}
	for _, r := range [][2]int32{{1419, 1419}, {3870, 3870}, {3874, 3874}, {8594, 8599}, {2131, 2131}, {5806, 5806}, {1785, 1785}, {3031, 3031}, {5592, 5592}, {1061, 1061}, {1831, 1831}, {4287, 4295}, {4397, 4399}, {1460, 1460}, {4665, 4673}, {5011, 5011}, {5904, 5905}, {6007, 6034}, {6317, 6322}, {7587, 7599}, {7677, 7679}, {7694, 7694}, {729, 729}} {
		for id := r[0]; id <= r[1]; id++ {
			if _, ok := p.defs[id]; !ok {
				item, e := p.readItem(root, id)
				if e != nil {
					return e
				}
				p.defs[id] = item
			}
		}
	}
	for _, id := range []int32{8176, 8871, 79, 97, 171, 175, 210, 234, 268, 287, 2626, 7883, 7889, 7893, 7901, 80, 288, 98, 150, 212, 235, 269, 2504, 5233, 7884, 7894, 7899} {
		if _, ok := p.defs[id]; !ok {
			item, e := p.readItem(root, id)
			if e != nil {
				return e
			}
			p.defs[id] = item
		}
	}
	return nil
}
func (p *gamePack) destinyBosses(root string) error {
	for _, i := range []int{1, 2, 3, 4} {
		page, err := os.ReadFile(filepath.Join(root, "data/scripts/village_master/AllianceMaster", fmt.Sprintf("9001-%02d.htm", i)))
		if i == 3 && os.IsNotExist(err) {
			continue
		}
		if i == 1 && os.IsNotExist(err) {
			break
		}
		if err != nil {
			return err
		}
		p.alliancePages[i] = string(page)
	}
	raw, e := os.ReadFile(filepath.Join(root, "data/destiny.json"))
	if e != nil {
		return e
	}
	var raids map[int32][]int32
	if e = json.Unmarshal(raw, &raids); e != nil {
		return e
	}
	ids := []int32{25035, 25054, 25126, 25220, 25325, 29020, 20965}
	defs, e := destinyDefs(root, ids...)
	if e != nil {
		return e
	}
	var resist bowResistanceTable
	for _, id := range ids {
		d := defs[id]
		group := []*npcData{d}
		for _, list := range d.Privates {
			for _, ref := range list.Members {
				if defs[ref.ID] == nil {
					return fmt.Errorf("guard %d", ref.ID)
				}
				group = append(group, defs[ref.ID])
			}
		}
		for _, mob := range group {
			if e := resist.apply(filepath.Join(root, "data"), mob); e != nil {
				return e
			}
			mob.armed, e = p.monsterArmed(root, mob.Equipment.RightHand)
			if e != nil {
				return e
			}
			for _, g := range mob.Groups {
				for _, i := range g.Items {
					if _, ok := p.defs[i.ID]; !ok {
						item, e := p.readItem(root, i.ID)
						if e != nil {
							return e
						}
						p.defs[i.ID] = item
					}
				}
			}
		}
		if id == 20965 {
			// Chimera Piece is a minion of Black Shadow, not a standalone spawn.
			var shadows []*npc
			for _, cell := range p.npcs {
				for _, n := range cell {
					if n.data.ID == 20966 {
						shadows = append(shadows, n)
					}
				}
			}
			if len(shadows) == 0 {
				return fmt.Errorf("missing Black Shadow")
			}
			for _, shadow := range shadows {
				hp := int32(float64(float32(d.Stats.HP.Value)) * p.mods.conAt(d.Stats.Con))
				n := &npc{id: 0x20000000 + int32(p.report.NPCs), data: d, spawnSlot: "chimera/" + shadow.spoilSlot(), point: shadow.point, respawn: shadow.respawn, hp: hp, maxHP: hp}
				k := cellID(n.point)
				p.npcs[k] = append(p.npcs[k], n)
				p.mobiles = append(p.mobiles, n)
				p.report.Monsters++
				p.report.NPCs++
			}
			continue
		}
		v := raids[id]
		if id == 29020 && len(v) == 6 && d.Type == "GrandBoss" {
			// Only the active combat phase is modeled by the raid engine.
			v = []int32{v[0], v[1], v[2], v[3], 168 * 3600, 8 * 3600, v[4], v[5]}
			d.Type = "RaidBoss"
		}
		if len(v) != 8 {
			return fmt.Errorf("invalid destiny raid %d", id)
		}
		if _, e = p.addRaid(raidSpawn{id, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]}, defs, rand.Int32N); e != nil {
			return e
		}
	}
	return nil
}

var reagentBags = [][]fishReward{
	{{30, []craftItem{{6019, 2}}}, {30, []craftItem{{6013, 2}}}, {20, []craftItem{{6014, 1}}}, {20, []craftItem{{6016, 1}}}},
	{{10, []craftItem{{6017, 2}}}, {20, []craftItem{{6020, 2}}}, {35, []craftItem{{6014, 1}}}, {35, []craftItem{{6016, 1}}}},
	{{20, []craftItem{{6012, 1}}}, {20, []craftItem{{6018, 2}}}, {20, []craftItem{{6019, 2}}}, {40, []craftItem{{6013, 1}}}},
	{{20, []craftItem{{6017, 2}}}, {20, []craftItem{{6020, 2}}}, {35, []craftItem{{6016, 1}}}, {25, []craftItem{{6015, 2}}}},
}
