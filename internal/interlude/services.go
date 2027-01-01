// Living Worlds SkillLearnData, MerchantPriceConfigTable and TeleporterData.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type services struct {
	shadow   *shadowPack
	fishing  *fishExchange
	shops    map[int32]storeList
	teachers map[int32][]int32
	denial   map[int32]string
	gates    map[int32][]destination
	gateHTML string
	tax      map[int32]int32
}
type storeList struct {
	NPCs  []int32   `xml:"npcs>npc"`
	Items []product `xml:"item"`
}
type product struct {
	ID    int32  `xml:"id,attr"`
	Price *int32 `xml:"price,attr"`
	Count *int32 `xml:"count,attr"`
}
type destination struct {
	Name string `xml:"name,attr"`
	X    int32  `xml:"x,attr"`
	Y    int32  `xml:"y,attr"`
	Z    int32  `xml:"z,attr"`
	Fee  int32  `xml:"feeCount,attr"`
	Item int32  `xml:"feeId,attr"`
	Min  int32  `xml:"minLevel,attr"`
	Max  int32  `xml:"maxLevel,attr"`
}

func (p *gamePack) loadServices(root string) error {
	dir := filepath.Join(root, "data")
	file := filepath.Join(dir, "SkillLearn.xml")
	if _, err := os.Stat(definitionPath(file)); os.IsNotExist(err) {
		return nil
	}
	var teachers struct {
		Rows []struct {
			ID      int32   `xml:"id,attr"`
			Classes []int32 `xml:"classId"`
		} `xml:"npc"`
	}
	if err := readDataXML(file, &teachers); err != nil {
		return err
	}
	p.teachers = map[int32][]int32{}
	p.denial = map[int32]string{}
	for _, v := range teachers.Rows {
		p.teachers[v.ID] = v.Classes
		raw, err := os.ReadFile(filepath.Join(dir, "html", "trainer", fmt.Sprintf("%d-noteach.htm", v.ID)))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		p.denial[v.ID] = string(raw)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "html", "teleporter", "teleports.htm"))
	if err != nil {
		return err
	}
	p.gateHTML = string(raw)
	p.gates = map[int32][]destination{}
	files, err := definitionGlob(filepath.Join(dir, "teleporters", "town", "*.xml"))
	if err != nil {
		return err
	}
	for _, f := range files {
		var doc struct {
			Rows []struct {
				ID    int32 `xml:"id,attr"`
				Lists []struct {
					Type string        `xml:"type,attr"`
					Dest []destination `xml:"location"`
				} `xml:"teleport"`
			} `xml:"npc"`
		}
		if err := readDataXML(f, &doc); err != nil {
			return err
		}
		for _, v := range doc.Rows {
			for _, l := range v.Lists {
				if l.Type == "NORMAL" {
					p.gates[v.ID] = l.Dest
				}
			}
		}
	}
	if err := p.loadTaxes(dir); err != nil {
		return err
	}
	p.shops = map[int32]storeList{}
	files, err = definitionGlob(filepath.Join(dir, "buylists", "*.xml"))
	if err != nil {
		return err
	}
	batches := map[int32]itemBatch{}
	for _, f := range files {
		listID, e := strconv.ParseInt(strings.TrimSuffix(filepath.Base(f), ".xml"), 10, 32)
		if e != nil {
			return e
		}
		var l storeList
		if err := readDataXML(f, &l); err != nil {
			return err
		}
		if len(l.NPCs) == 0 {
			continue
		}
		for _, it := range l.Items {
			if _, ok := p.defs[it.ID]; ok {
				continue
			}
			lo := it.ID / 100 * 100
			batch, ok := batches[lo]
			if !ok {
				batch, e = p.itemBatch(root, it.ID)
				if e != nil {
					return e
				}
				batches[lo] = batch
			}
			def, e := batch.lookup(root, it.ID)
			if e == nil {
				p.defs[it.ID] = def
			}
		}
		p.shops[int32(listID)] = l
	}
	return nil
}
func (p *gamePack) loadTaxes(dir string) error {
	var config struct {
		Default int32 `xml:"defaultPriceConfig,attr"`
		Rows    []struct {
			ID   int32 `xml:"id,attr"`
			Tax  int32 `xml:"baseTax,attr"`
			Zone int32 `xml:"zoneId,attr"`
		} `xml:"priceConfig"`
	}
	if e := readDataXML(filepath.Join(dir, "MerchantPriceConfig.xml"), &config); e != nil {
		return e
	}
	var zones struct {
		Rows []struct {
			ID    int32 `xml:"id,attr"`
			Min   int32 `xml:"minZ,attr"`
			Max   int32 `xml:"maxZ,attr"`
			Nodes []struct {
				X int32 `xml:"X,attr"`
				Y int32 `xml:"Y,attr"`
			} `xml:"node"`
		} `xml:"zone"`
	}
	if e := readDataXML(filepath.Join(dir, "zones", "custom_town.xml"), &zones); e != nil {
		return e
	}
	rates := map[int32]int32{}
	var base int32
	for _, c := range config.Rows {
		rates[c.Zone] = c.Tax
		if c.ID == config.Default {
			base = c.Tax
		}
	}
	p.tax = map[int32]int32{}
	for _, group := range p.npcs {
		for _, n := range group {
			if n.data.Type == "Merchant" || n.data.Type == "Fisherman" {
				p.tax[n.id] = base
			}
		}
	}
	for _, z := range zones.Rows {
		rate, ok := rates[z.ID]
		if !ok {
			continue
		}
		var area territory
		for _, pt := range z.Nodes {
			area.Nodes = append(area.Nodes, xy{pt.X, pt.Y})
		}
		for _, group := range p.npcs {
			for _, n := range group {
				if (n.data.Type == "Merchant" || n.data.Type == "Fisherman") && n.z >= z.Min && n.z <= z.Max && area.contains(n.x, n.y) {
					p.tax[n.id] = rate
				}
			}
		}
	}
	return nil
}

type npcMenu struct {
	shadowVendor, shadowList        int32
	warehouse                       *warehouseWindow
	pledgeTrainer                   *npc
	petVendor                       int32
	shotVendor                      int32
	smith                           int32
	summonQuote                     *summonSpec
	fishVendor                      int32
	shop, merchant, trainer, master int32
	selling                         bool
}

func (s *play) serviceNPC() *npc {
	n := s.visible[s.target]
	if n == nil || n.forestPeriod != "" && !n.inPeriod(gameMinutes(s.game.reference, s.commandTime()) < 360) || n.monster() || s.health <= 0 || len(s.pending) > 0 || s.auto != nil || distance3(position(s.selected), n.location()) > 250 {
		return nil
	}
	return n
}
func (s *play) service(cmd string) error {
	n := s.serviceNPC()
	if n == nil || !strings.Contains(s.page, `"bypass `+cmd+`"`) && !strings.Contains(s.page, `"bypass -h `+cmd+`"`) {
		return s.send(packet{37})
	}
	action, ok := strings.CutPrefix(cmd, fmt.Sprintf("npc_%d_", n.id))
	if !ok {
		return s.send(packet{37})
	}
	s.npcMenu = npcMenu{}
	switch action {
	case "Link default/SupportMagic.htm", "Link default/BlessingOfProtection.htm", "GiveBlessing":
		return s.newbieGuideAction(n, action)
	case "learn_clan_skills":
		return s.offerImperium(n)
	}
	if action == "multisell 306893001" || action == "multisell 306893002" || action == "multisell 306893003" {
		return s.shadowOpen(n, 306893000+int32(action[len(action)-1]-'0'))
	}
	if action == "multisell 101" && n == s.pageSource && s.ownsCharacter() && s.game.dwarves != nil && s.game.dwarves.petManagers[n.data.ID] && n.data.Type == "PetManager" {
		s.petVendor = n.id
		return s.send(slices.Clone(s.game.dwarves.ticketList))
	}
	if n.data.ID == 30300 && s.game.repent != nil && n == s.pageSource {
		switch action {
		case "Link common/crafting_01.htm":
			return s.showPage(n, s.game.repent.craftPage)
		case "multisell 1004":
			s.smith = n.id
			return s.send(slices.Clone(s.game.repent.forgeList))
		}
	}
	if action == "EnchantSkillList" {
		return s.summonList(n)
	}
	switch n.data.Type {
	case "Warehouse":
		switch action {
		case "DepositP", "WithdrawP", "DepositC", "WithdrawC":
			if n != s.pageSource || !s.ownsCharacter() {
				return s.send(packet{37})
			}
			s.page, s.pageSource = "", nil
			return s.openWarehouse(n, action == "DepositC" || action == "WithdrawC", action == "WithdrawC" || action == "WithdrawP")
		}
	case "Fisherman":
		if action == "multisell 426" && s.game.report.QuestForFishingShot && s.game.fishing.shots.offers(n.data.ID) && n == s.pageSource && s.journal[426] == 1 && s.ownsCharacter() {
			s.shotVendor = n.id
			return s.send(slices.Clone(s.game.fishing.shots.exchange.list))
		}
		if action == "multisell 009" {
			return s.openFish(n)
		}
		if s.anglingData() == nil {
			break
		}
		if action == "FishingChampionship" || action == "FishingReward" {
			return s.fishingBoard(n, action == "FishingReward", time.Now())
		}
		if action == "FishSkillList" {
			return s.fishTraining(n)
		}
		fallthrough
	case "Merchant":
		if action == "Sell" {
			return s.shopMenu(n, 0, true)
		}
		if id, ok := strings.CutPrefix(action, "Buy "); ok {
			v, e := strconv.ParseInt(id, 10, 32)
			if e == nil && slices.Contains(s.game.shops[int32(v)].NPCs, n.data.ID) {
				return s.shopMenu(n, int32(v), false)
			}
		}
	case "Trainer", "VillageMaster", "Folk":
		if action == "SkillList" {
			return s.trainingMenu(n)
		}
	case "Teleporter":
		if n.data.ID == 30484 && action == crumaExit {
			return s.crumaTravel(cmd)
		}
		if action == "showTeleports" || action == "showTeleports NORMAL" {
			return s.gateMenu(n)
		}
		if id, ok := strings.CutPrefix(action, "teleport NORMAL "); ok {
			i, e := strconv.Atoi(id)
			if e == nil {
				return s.travel(n, i)
			}
		}
	}
	return s.send(packet{37})
}
