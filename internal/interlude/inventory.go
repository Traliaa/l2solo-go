// Adapted from CT0 InitialEquipmentData, Inventory, AbstractItemPacket and ItemList.
package interlude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/interlude/profession"
	"l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

type itemDef struct {
	shadowMinutes, shadowMS              int32 // Per-object copy in the bag only.
	crystalBase                          int32
	temporary                            bool
	poleAngle, poleExtra                 int32
	noTrade, noDestroy, noDrop           bool
	marketName                           string
	petSpecies                           string
	pvp                                  *weaponPvP
	enchant                              *enchantGear
	etcType                              string
	petRestricted                        bool
	petLevel                             uint16 // Per-bag copy only. CT0 encodes the control level in the enchant field.
	lure, nonCombatRod                   bool
	archery                              bowStats
	weaponType                           string
	price, ss, sps, shotSkill, shotLevel int32
	grade, handler                       string
	noSale                               bool
	potion                               *potionEffect
	stackable, bow, pole, arrow, sigil   bool
	herb                                 []herbEffect
	robe, light, heavy                   bool
	hit                                  float64
	slot, mask, weight                   int32
	kind, category                       uint16
	stats                                map[string]int32
}
type itemDefs map[int32]itemDef
type kitItem struct {
	ID       int32 `json:"item_id" xml:"id,attr"`
	Count    int32 `json:"quantity" xml:"count,attr"`
	Equipped bool  `json:"-" xml:"equipped,attr"`
	Slot     int32 `json:"equipped_slot"`
}

type itemBatch gamedata.Batch

func (p *gamePack) itemBatch(root string, id int32) (itemBatch, error) {
	if p.catalog != nil {
		if _, ok := p.catalog.Lookup(id); !ok {
			return itemBatch{}, fmt.Errorf("unknown item %d", id)
		}
		return itemBatch(p.catalog.Batch(id)), nil
	}
	var items itemBatch
	lo := id / 100 * 100
	file := filepath.Join(root, "data", "stats", "items", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
	err := readDataXML(file, &items)
	return items, err
}

func (p *gamePack) readItem(root string, id int32) (itemDef, error) {
	items, err := p.itemBatch(root, id)
	if err != nil {
		return itemDef{}, err
	}
	return items.lookup(root, id)
}
func (items itemBatch) lookup(root string, id int32) (itemDef, error) {
	for _, i := range items.Items {
		if i.ID != id {
			continue
		}
		d := itemDef{marketName: i.Name, slot: -1, stats: map[string]int32{}}
		switch i.Type {
		case "Armor":
			d.kind, d.category = 1, 1
		case "EtcItem":
			d.kind, d.category = 4, 5
		case "Weapon":
		default:
			return d, fmt.Errorf("unknown item type %s", i.Type)
		}
		for _, attr := range i.Sets {
			switch attr.Key {
			case "price", "soulshots", "spiritshots":
				v, e := strconv.ParseInt(attr.Value, 10, 32)
				if e != nil || v < 0 {
					return d, fmt.Errorf("invalid item %d %s", id, attr.Key)
				}
				switch attr.Key {
				case "price":
					d.price = int32(v)
				case "soulshots":
					d.ss = int32(v)
				case "spiritshots":
					d.sps = int32(v)
				}
			case "crystal_count":
				n, err := strconv.ParseInt(attr.Value, 10, 32)
				if err != nil || n < 0 {
					return d, fmt.Errorf("invalid crystal count for %d", id)
				}
				d.crystalBase = int32(n)
			case "duration", "time":
				d.temporary = d.temporary || attr.Value != "-1"
			case "crystal_type":
				if attr.Value != "NONE" {
					d.grade = attr.Value
				}
			case "is_dropable", "is_droppable", "is_destroyable", "is_tradable", "is_tradeable":
				if attr.Value == "false" {
					switch attr.Key {
					case "is_dropable", "is_droppable":
						d.noDrop = true
					case "is_destroyable":
						d.noDestroy = true
					default:
						d.noTrade = true
					}
				}
				d.petRestricted = d.petRestricted || attr.Value == "false"
			case "is_sellable":
				d.noSale = attr.Value == "false"
			case "handler":
				d.handler = attr.Value
				if len(i.Skills) > 0 {
					d.shotSkill = i.Skills[0].ID
					d.shotLevel = i.Skills[0].Level
				}
			case "is_questitem":
				if attr.Value == "true" {
					d.category = 3
				}
			case "is_stackable":
				d.stackable = attr.Value == "true"
			case "etcitem_type":
				d.etcType = attr.Value
				d.lure = i.Type == "EtcItem" && attr.Value == "LURE"
				d.arrow = i.Type == "EtcItem" && attr.Value == "ARROW"
			case "isAttackWeapon":
				d.nonCombatRod = attr.Value == "false"
			case "weapon_type":
				d.weaponType = attr.Value
				d.bow = attr.Value == "BOW"
				d.pole = attr.Value == "POLE"
			case "ex_immediate_effect":
				if attr.Value == "true" {
					if len(i.Skills) == 0 {
						return d, errors.New("invalid herb skill")
					}
					for _, skill := range i.Skills {
						h, err := loadHerb(root, skill.ID, skill.Level)
						if err != nil {
							return d, err
						}
						d.herb = append(d.herb, *h)
					}
				}
			case "armor_type":
				d.sigil = attr.Value == "SIGIL"
				d.robe = attr.Value == "MAGIC"
				d.light = attr.Value == "LIGHT"
				d.heavy = attr.Value == "HEAVY"
			case "weight":
				n, e := strconv.ParseInt(attr.Value, 10, 32)
				if e != nil || n < 0 {
					return d, fmt.Errorf("bad weight for %d", id)
				}
				d.weight = int32(n)
			case "bodypart":
				switch attr.Value {
				case "underwear", "shirt":
					d.slot, d.mask = 0, 1
				case "rhand":
					d.slot, d.mask = 7, 128
				case "lrhand":
					d.slot, d.mask = 7, 16384
				case "hair":
					d.slot, d.mask = 15, 0x10000
				case "head":
					d.slot, d.mask = 6, 64
				case "feet":
					d.slot, d.mask = 12, 4096
				case "gloves":
					d.slot, d.mask = 9, 512
				case "lhand":
					d.slot, d.mask = 8, 256
				case "alldress":
					d.slot, d.mask = 10, formalMask
				case "onepiece", "fullarmor":
					d.slot, d.mask = 10, 0x8000
				case "chest":
					d.slot, d.mask = 10, 1024
				case "neck":
					d.slot, d.mask, d.kind, d.category = 3, 8, 0, 2
				case "rfinger;lfinger":
					d.slot, d.mask, d.kind, d.category = 4, 48, 0, 2
				case "rear;lear":
					d.slot, d.mask, d.kind, d.category = 1, 6, 0, 2
				case "legs":
					d.slot, d.mask = 11, 2048
				default:
					return d, fmt.Errorf("unsupported initial slot %s", attr.Value)
				}
			}
		}
		for _, s := range i.Stats {
			switch s.Key {
			case "accCombat":
				n, e := strconv.ParseFloat(s.Value, 64)
				if e != nil {
					return d, e
				}
				d.hit = n
			case "pAtk", "mAtk", "pDef", "mDef", "pAtkSpd", "pAtkRange", "critRate", "randomDamage", "rShld", "sDef", "rEvas":
				n, e := strconv.ParseInt(s.Value, 10, 32)
				if e != nil {
					return d, e
				}
				if s.Key == "randomDamage" && (n < 0 || n > 100) {
					return d, fmt.Errorf("invalid damage spread %d", id)
				}
				d.stats[s.Key] = int32(n)
			}
		}
		if d.pole {
			for _, attr := range i.Sets {
				if attr.Key != "damage_range" {
					continue
				}
				fields := strings.Split(attr.Value, ";")
				if len(fields) != 4 {
					return d, fmt.Errorf("invalid pole range %d", id)
				}
				angle, err := strconv.ParseInt(fields[3], 10, 32)
				if err != nil || angle < 0 || angle > 360 {
					return d, fmt.Errorf("invalid pole angle %d", id)
				}
				d.poleAngle = int32(angle)
			}
			for _, ref := range i.Skills {
				if ref.ID == 3599 && ref.Type == "" && ref.Level == 1 {
					d.poleExtra = 4 // CT0 0.1.27 Polearm Multi-attack, verified at pack load.
				}
			}
		}
		if d.bow {
			if err := d.archery.load(i); err != nil {
				return d, err
			}
		}
		if id == 1060 {
			if len(i.Skills) != 1 || i.Skills[0].ID != 2031 || i.Skills[0].Level != 1 {
				return d, errors.New("invalid potion skill")
			}
			d.potion = new(potionEffect)
			if err := d.potion.load(root); err != nil {
				return d, err
			}
		}
		return d, nil
	}
	return itemDef{}, fmt.Errorf("unknown initial item %d", id)
}
func (p *gamePack) loadEquipment(root string) error {
	path := filepath.Join(root, "data", "stats", "players", "initialEquipment.xml")
	var list struct {
		Groups []struct {
			Class *int32    `xml:"classId,attr"`
			Items []kitItem `xml:"item"`
		} `xml:"equipment"`
	}
	err := readDataXML(path, &list)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	p.defs = itemDefs{}
	p.kits = map[int32]json.RawMessage{}
	for _, group := range list.Groups {
		if group.Class == nil {
			return errors.New("missing initial class")
		}
		class := *group.Class
		if _, ok := p.classes[class]; !ok {
			continue
		}
		if p.kits[class] != nil || len(group.Items) == 0 {
			return fmt.Errorf("invalid equipment group %d", class)
		}
		used := map[int32]bool{}
		for n := range group.Items {
			item := &group.Items[n]
			if item.Count <= 0 || item.ID <= 0 {
				return errors.New("invalid initial item")
			}
			d, ok := p.defs[item.ID]
			if !ok {
				d, err = p.readItem(root, item.ID)
				if err != nil {
					return err
				}
				p.defs[item.ID] = d
			}
			item.Slot = -1
			if item.Equipped && d.slot >= 0 {
				if used[d.slot] || d.mask == 0x8000 && used[11] || item.Count != 1 {
					return fmt.Errorf("invalid slot %d", d.slot)
				}
				used[d.slot] = true
				if d.mask == 0x8000 {
					used[11] = true
				}
				item.Slot = d.slot
			}
		}
		p.kits[class], err = json.Marshal(group.Items)
		if err != nil {
			return err
		}
	}
	if len(p.kits) != len(p.classes) {
		return errors.New("missing initial equipment group")
	}
	// Saved bags are decoded before NPCs or quest interactions are needed.
	batch, err := p.itemBatch(root, quest404.FirstItem)
	if err != nil {
		return err
	}
	return p.defs.addQuest404Items(root, batch)
}

func (defs itemDefs) addQuest404Items(root string, batch itemBatch) error {
	var found [quest404.Proof - quest404.FirstItem + 1]bool
	for _, row := range batch.Items {
		if row.ID < quest404.FirstItem || row.ID > quest404.Proof {
			continue
		}
		idx := row.ID - quest404.FirstItem
		if found[idx] {
			return fmt.Errorf("duplicate quest 404 item %d", row.ID)
		}
		found[idx] = true
	}
	var items [len(found)]itemDef
	for i := range items {
		id := int32(quest404.FirstItem + i)
		d, err := batch.lookup(root, id)
		if err != nil {
			return fmt.Errorf("quest 404 item %d: %w", id, err)
		}
		if d.kind != 4 || d.category != 3 || !d.stackable || !d.noSale || d.slot != -1 {
			return fmt.Errorf("invalid quest 404 item %d", id)
		}
		items[i] = d
	}
	for i, d := range items {
		defs[int32(quest404.FirstItem+i)] = d
	}
	return nil
}

type held struct {
	storage.InterludeItem
	def itemDef
}
type bag []held

func (s *play) loadBags(ctx context.Context) error {
	if s.game.kits == nil {
		return nil
	}
	for _, c := range s.chars {
		if profession.IsAdvanced(int(c.ClassID)) || promotedFighter(c.ClassID) || c.ClassID == 13 || c.ClassID == 11 || c.ClassID == 15 || c.ClassID == 26 || c.ClassID == 29 || c.ClassID == 39 || c.ClassID == 42 || c.ClassID == 50 {
			if _, ok := s.game.classes[c.ClassID]; !ok {
				return errors.New("promoted character requires class pack")
			}
			// Promoted characters already have bags. Never claim a starter kit again.
			continue
		}
		if err := s.game.q.InitInterludeBag(ctx, storage.InitInterludeBagParams{OwnerName: s.user, ObjectID: c.ObjectID, Kit: s.game.kits[c.ClassID]}); err != nil {
			return err
		}
	}
	rows, err := s.game.q.ListInterludeItems(ctx, s.user)
	if err != nil {
		return err
	}
	s.bags = map[int32]bag{}
	for _, i := range rows {
		d, ok := s.game.defs[i.ItemID]
		if !ok || i.EquippedSlot >= 0 && d.petSpecies != "" || i.EquippedSlot >= 0 && i.EquippedSlot != d.slot && ((d.mask != 6 && d.mask != 48) || i.EquippedSlot != d.slot+1) {
			return errors.New("unknown or invalid stored equipment")
		}
		if i.EquippedSlot == 11 || d.mask == 0x8000 && i.EquippedSlot == 10 {
			for _, prev := range s.bags[i.CharacterID] {
				if prev.EquippedSlot == 11 || prev.EquippedSlot == 10 && prev.def.mask == 0x8000 {
					return errors.New("incompatible full armor and legs")
				}
			}
		}
		if i.EnchantLevel != 0 && (d.enchant == nil || i.EnchantLevel < 0 || i.EnchantLevel > 16 || i.Quantity != 1) {
			return fmt.Errorf("invalid stored enchant %d", i.ObjectID)
		}
		if p := s.game.shadow; p != nil && p.minutes[i.ItemID] > 0 {
			clock, e := s.game.q.ShadowWeapon(ctx, i.ObjectID)
			if e != nil {
				return e
			}
			if i.Quantity != 1 || clock.Minutes > p.minutes[i.ItemID] {
				return errors.New("invalid shadow weapon")
			}
			d.shadowMinutes, d.shadowMS = clock.Minutes, clock.TickMs
		}
		s.bags[i.CharacterID] = append(s.bags[i.CharacterID], held{i, d.enchanted(s.effectiveEnchant(i.CharacterID, i.EnchantLevel))})
	}
	if s.career != nil && s.selected != nil {
		return s.loadControlLevels(ctx)
	}
	return nil
}
func (s *play) bag() bag               { return s.bags[s.selected.ObjectID] }
func (p packet) short(v uint16) packet { return le.AppendUint16(p, v) }
func (b bag) list(show uint16) packet {
	p := packet{0x1b}.short(show).short(uint16(len(b)))
	for _, i := range b {
		p = i.appendInventoryItem(p)
	}
	return p
}

// ItemList and InventoryUpdate share CT0 AbstractItemPacket.writeItem.
func (i held) appendInventoryItem(p packet) packet {
	var equipped uint16
	if i.EquippedSlot >= 0 {
		equipped = 1
	}
	grade := uint16(i.EnchantLevel)
	if i.def.petLevel != 0 {
		grade = i.def.petLevel
	}
	mana := int32(-1)
	if i.def.shadowMinutes > 0 {
		mana = i.def.shadowMinutes
	}
	return p.short(i.def.kind).ints(i.ObjectID, i.ItemID, i.Quantity).short(i.def.category).short(0).short(equipped).ints(i.def.mask).short(grade).short(0).ints(0, mana)
}

func (b bag) doll(p packet) packet {
	var ids, types [17]int32
	for _, i := range b {
		if i.EquippedSlot >= 0 {
			ids[i.EquippedSlot], types[i.EquippedSlot] = i.ObjectID, i.ItemID
		}
	}
	ids[14], types[14] = ids[7], types[7]
	return p.ints(ids[:]...).ints(types[:]...)
}
func (s *play) changeGear(ctx context.Context, b []byte) error {
	bag := s.bag()
	if len(b) == 0 {
		return errPacket
	}
	if len(s.pending) > 0 {
		return s.send(packet{0x25})
	}
	valid := len(b) == 5 && b[0] == 0x11 || len(b) == 9 && b[0] == 0x14
	if !valid {
		return errPacket
	}
	id := int32(le.Uint32(b[1:]))
	var target *held
	for i := range bag {
		v := &bag[i]
		if b[0] == 0x14 && id == v.ObjectID || b[0] == 0x11 && id >= 0 && id == v.EquippedSlot {
			target = v
			break
		}
	}
	if target != nil && b[0] == 0x14 {
		s.summonSpawnUntil = time.Time{}
	}
	if target != nil && b[0] == 0x14 && target.ItemID == 736 {
		return s.useTownScroll(target, s.commandTime())
	}
	if target != nil && b[0] == 0x14 && target.ItemID == 3889 && s.game.dwarves != nil && s.game.dwarves.pages[501] != nil {
		return s.cureProof(target)
	}
	if target != nil && b[0] == 0x14 && target.ItemID >= 7554 && target.ItemID <= 7558 {
		return s.useHomeScroll(target, s.commandTime())
	}
	if target != nil && b[0] == 0x14 && s.game.gludio != nil && s.game.gludio.tickets[target.ItemID].Item != 0 {
		return s.manageGludio("", target)
	}
	if target != nil && b[0] == 0x14 && target.ItemID >= 8594 && target.ItemID <= 8599 {
		return s.recoverPenalty(target, s.commandTime())
	}
	if target != nil && b[0] == 0x14 && (target.ItemID == 6643 || target.ItemID == 6644) && s.career != nil {
		return s.feedFarm(target)
	}
	if target != nil && b[0] == 0x14 && target.ItemID == 5592 {
		return s.drinkCP(target, s.commandTime())
	}
	if target != nil && b[0] == 0x14 && s.game.dwarves != nil && s.game.dwarves.destiny && target.ItemID >= 6007 && target.ItemID <= 6010 {
		return s.openCatch(target, reagentBags[target.ItemID-6007], 100*rand.Float64())
	}
	if target != nil && b[0] == 0x14 && s.game.enchants[target.ItemID].ID != 0 {
		return s.chooseEnchant(target)
	}
	if f := s.anglingData(); f != nil && target != nil && b[0] == 0x14 {
		if potion, ok := f.potions[target.ItemID]; ok {
			return s.drinkFishing(target, potion, time.Now())
		}
		if target.def.handler == "FishShots" {
			return s.fishShot(target)
		}
		if rows := f.rewards[target.ItemID]; len(rows) > 0 {
			return s.openCatch(target, rows, 100*rand.Float64())
		}
	}
	if target != nil && target.ItemID == wolfScroll && b[0] == 0x14 && s.career != nil {
		return s.startWolfRevival(target, s.commandTime())
	}
	if target != nil && target.ItemID == 6387 && b[0] == 0x14 {
		return s.revivePet(s.commandTime())
	}
	if target != nil && s.game.petFor(target.ItemID) != nil && b[0] == 0x14 {
		return s.callPet(target)
	}
	if target != nil && b[0] == 0x14 && s.game.scrolls[target.ItemID] != 0 {
		return s.recipeAction(0x14, s.game.scrolls[target.ItemID], target)
	}
	if target != nil && b[0] == 0x14 && target.def.shot() != 0 {
		return s.charge(target.ItemID, false)
	}
	if target != nil && target.def.potion != nil && b[0] == 0x14 {
		return s.drink(ctx, target, s.commandTime())
	}
	if target == nil || target.def.petSpecies != "" || target.def.slot < 0 || (target.def.slot == 8 && !target.def.isShield() && !target.def.lure) {
		return s.send(packet{0x25})
	}
	rod, _ := s.fishingGear()
	if target.def.lure && target.EquippedSlot < 0 && (rod == nil || lureDelay(target.ItemID) == 0) {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	slot := target.def.slot
	if target.def.mask == 6 || target.def.mask == 48 {
		if target.EquippedSlot >= 0 {
			slot = target.EquippedSlot
		} else {
			var left, right bool
			for _, i := range bag {
				left = left || i.EquippedSlot == slot
				right = right || i.EquippedSlot == slot+1
			}
			if left && !right {
				slot++
			}
		}
	}
	var arrow *held
	switchBow := slot == 7 && (target.def.bow || bag.hasBow())
	wear := target.EquippedSlot < 0
	putOn := wear && target.def.mask == formalMask
	wasDressed := bag.dressed()
	takeOff := wear && (slot == 7 || slot == 8) && wasDressed
	if wear && dressConflict(slot) && !takeOff && wasDressed {
		return s.send(packet{37})
	}
	if putOn || takeOff {
		if err := s.changeDress(ctx, q, putOn); err != nil {
			if errors.Is(err, errRefused) {
				return s.send(packet{37})
			}
			return err
		}
	}
	clearOther := int32(-1)
	if wear && target.def.mask == 0x8000 {
		clearOther = 11
	} else if wear && slot == 11 {
		for _, v := range bag {
			if v.EquippedSlot == 10 && v.def.mask == 0x8000 {
				clearOther = 10
			}
		}
	} else if wear && slot == 8 && !target.def.lure {
		for _, v := range bag {
			if v.EquippedSlot == 7 && v.def.mask == 16384 {
				clearOther = 7
			}
		}
	} else if slot == 7 && !switchBow && (rod != nil || wear && target.def.mask == 16384) {
		clearOther = 8
	}
	armor := slot == 10 || slot == 11
	if !putOn && (armor || switchBow || slot == 8 || clearOther >= 0) {
		if switchBow {
			arrow, err = s.switchQuiver(ctx, q, target)
		} else {
			if armor {
				err = s.lockArmor(ctx, q, target)
			} else {
				err = s.lockHands(ctx, q, target)
			}
			if err == nil && clearOther >= 0 {
				_, err = q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, EquippedSlot: clearOther})
			}
		}
		if errors.Is(err, errRefused) {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return rollbackErr
			}
			return s.send(packet{0x25})
		}
		if err != nil {
			return err
		}
	}
	n, err := q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, EquippedSlot: slot})
	if err != nil {
		return err
	}
	if wear {
		n, err = q.WearInterludeItem(ctx, storage.WearInterludeItemParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, ObjectID: target.ObjectID, EquippedSlot: slot})
		if err != nil {
			return err
		}
	}
	if n != 1 {
		return errors.New("inventory changed")
	}
	shadow := wear && target.def.shadowMinutes > 0
	if shadow {
		if err := s.storeShadow(ctx, q, target, target.def.shadowMinutes-1, 60000); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if shadow {
		target.def.shadowMinutes--
		if target.def.shadowMinutes == 0 {
			return s.shadowExpired(target.ObjectID, true)
		}
		s.startShadow(target.ObjectID, s.commandTime().Add(time.Minute))
	}
	for i := range bag {
		if putOn && dressConflict(bag[i].EquippedSlot) || takeOff && bag[i].EquippedSlot == 10 || bag[i].EquippedSlot == slot || (clearOther >= 0 && bag[i].EquippedSlot == clearOther) || (switchBow && bag[i].EquippedSlot == 8) {
			bag[i].EquippedSlot = -1
		}
	}
	if arrow != nil {
		arrow.EquippedSlot = 8
	}
	if wear {
		target.EquippedSlot = slot
	}
	if putOn || slot == 7 || clearOther == 7 {
		s.fishCharged = false
		if err := s.resetWeaponShots(); err != nil {
			return err
		}
	}
	s.clampGear()
	if wasDressed != bag.dressed() {
		return s.send(bag.list(0), s.info(), s.base().skillList())
	}
	return s.send(bag.list(0), s.info())
}
func (s *play) resetWeaponShots() error {
	for _, id := range s.shots.auto {
		if id != 0 {
			if err := s.send(autoShot(id, 0)); err != nil {
				return err
			}
		}
	}
	s.shots = shots{}
	return nil
}

func (b bag) attributes(t template) (template, int32, int32) {
	var hit float64
	var shieldEvasion int32
	var full, chest, legs, robe, light, heavy bool
	var hood, shirt, gaiters bool
	baseSpeed := t.pSpeed
	var load int32
	weapon := int32(20)
	for _, i := range b {
		load += i.def.weight * i.Quantity
		stats := i.def.stats
		switch i.EquippedSlot {
		case 0:
			t.pDef += stats["pDef"]
		case 1, 2, 3, 4, 5:
			t.mDef += stats["mDef"] - t.jewelry[i.EquippedSlot]
		case 7:
			weapon = 40
			t.pass.weapon = i.def.weaponType
			t.pass.twoHand = i.def.mask == 16384
			t.fishingRod = i.def.weaponType == "FISHINGROD" && i.def.nonCombatRod
			t.pole = i.def.pole
			t.swordOrBlunt = i.def.weaponType == "SWORD" || i.def.weaponType == "BLUNT"
			hit = i.def.hit
			t.reach, t.spread = stats["pAtkRange"], stats["randomDamage"]
			t.pAtk, t.mAtk, t.pSpeed, t.crit = stats["pAtk"], stats["mAtk"], stats["pAtkSpd"], stats["critRate"]
		case 8:
			if i.def.isShield() {
				t.pass.shield = true
				shieldEvasion = stats["rEvas"]
			}
		case 6:
			hood = i.ItemID == 2413
			t.pDef += stats["pDef"] - t.head
		case 9:
			t.pDef += stats["pDef"] - t.gloves
		case 12:
			t.pDef += stats["pDef"] - t.feet
		case 10:
			shirt = i.ItemID == 354
			chest = true
			full = i.def.mask == 0x8000 || i.def.mask == formalMask
			t.magicArmor = i.def.robe
			t.lightArmor = i.def.light
			t.heavyArmor = i.def.heavy
			t.pDef += stats["pDef"] - t.chest
			if full {
				t.pDef -= t.legs
			}
		case 11:
			gaiters = i.ItemID == 381
			legs = true
			robe, light, heavy = i.def.robe, i.def.light, i.def.heavy
			t.pDef += stats["pDef"] - t.legs
		}
	}
	if !chest {
		t.magicArmor, t.lightArmor, t.heavyArmor = robe, light, heavy
	} else if !full || legs {
		t.magicArmor = t.magicArmor && robe
		t.lightArmor = t.lightArmor && light
		t.heavyArmor = t.heavyArmor && heavy
	}
	bonus := b.weaponBonus()
	if bonus != nil {
		switch bonus.skill {
		case 3046:
			hit += bonus.power
		case 3044:
			t.enchantFocus = bonus.power
		case 3045:
			t.enchantSpeed = bonus.power
		case 3042:
			t.critAdd = bonus.power
		}
	}
	t.chainMail = hood && shirt && gaiters
	t.calculate(hit, baseSpeed)
	if set := b.armorBonus(); set != nil {
		t.setRegen = set.regen
		t.defence += float64(set.physical)
		t.pDef += set.physical
		t.mDef += set.magic
		t.evasion += set.evade
	}
	t.evasion += shieldEvasion
	return t, load, weapon
}
