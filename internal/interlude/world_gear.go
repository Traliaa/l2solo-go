package interlude

import (
	"slices"
	"strings"
	"time"
)

func wearableGrade(grade string, level int32) bool {
	switch grade {
	case "", "NONE":
		return true
	case "D":
		return level >= 20
	case "C":
		return level >= 40
	case "B":
		return level >= 52
	case "A":
		return level >= 61
	case "S":
		return level >= 76
	}
	return false
}

// CT0 checks the right hand on Herod and the unicorn's death, and on
// attacks against Zeruel during the second encounter only.
func (s *play) trialWeapon() int32 {
	if s.career == nil {
		return 0
	}
	if !s.qaPilot && (!s.worldBot || s.localMapBot || s.activeSlot != 0 ||
		s.game.server.ID != 1 || !s.ownsCharacter() || !strings.HasPrefix(s.user, "w1_starter_")) {
		return 0
	}
	class := s.selected.ClassID
	switch {
	case s.journal[212] == 2 && (class == 4 || class == 19 || class == 32):
		return 3027
	case s.journal[218] == 18 && class == 19:
		return 3026
	case s.journal[229] == 9 && class == 32:
		return 3029
	}
	return 0
}

func (s *play) needsTrialWeapon() bool {
	id := s.trialWeapon()
	if id == 0 || s.dutyHand() == id {
		return false
	}
	v := s.findItem(id)
	return v != nil && v.def.slot == 7
}

// Score only usable pieces in the character's own bag. Account for other
// slots the normal UseItem command would clear.
func (s *play) gearUpgrade() int32 {
	b := s.bag()
	if len(b) == 0 {
		return 0
	}
	if s.journal[234] == 7 && s.dutyHand() == 4665 {
		return 0
	}
	if id := s.trialWeapon(); id != 0 {
		if v := s.findItem(id); v != nil && v.def.slot == 7 && s.dutyHand() != id {
			return v.ObjectID
		}
		return 0
	}
	reserveBow := s.reserveKadeshBow()
	// The quest evaluator checks the weapon actually worn at the hit.
	if s.career != nil {
		for _, id := range s.careerQuests() {
			if id >= 211 && id <= 233 && s.journal[id] > 0 {
				for item := int32(3029); item >= 3026; item-- {
					if item == 3028 && reserveBow && s.dutyHand() != 3028 && !s.needsKadeshBow(time.Now()) {
						continue
					}
					if v := s.findItem(item); v != nil && v.def.slot == 7 {
						return v.ObjectID
					}
					if s.dutyHand() == item {
						return 0
					}
				}
			}
		}
	}
	evaluate := s.gearEvaluator()
	paired := s.qaPilot || s.bartzKit()
	var best int32
	var gain int64
	for i := range b {
		v := &b[i]
		if reserveBow && v.ItemID == 3028 {
			continue
		}
		if paired && s.qaPair.blocked[v.ObjectID] {
			continue
		}
		delta := evaluate(v)
		if delta > gain || delta == gain && gain > 0 && v.ObjectID < best {
			best, gain = v.ObjectID, delta
		}
	}
	return best
}
func (t *huntingParty) upgradeGear(now time.Time) error {
	if now.Before(t.nextGear) || t.members[0].game.server.ID != 1 {
		return nil
	}
	t.nextGear = now.Add(8*time.Second + time.Duration(t.members[0].selected.ObjectID%5)*time.Second)
	for _, s := range t.members {
		if !s.partyReady(now) || len(s.move.path) != 0 || s.auto != nil || s.closingOn != nil {
			continue
		}
		if (s.qaPilot || s.bartzKit()) && s.qaPair.restore.ObjectID != 0 {
			if err := s.retryQAPair(func(b packet) error { return s.process(s.ctx, b) }); err != nil {
				return err
			}
			s.publishPeer()
			continue
		}
		if s.qaPilot && s.qaCrystal.receipt.ObjectID != 0 {
			if err := s.qaCrystallize(now); err != nil {
				return err
			}
		}
		if err := s.smithCraft(); err != nil {
			return err
		}
		if id := s.gearUpgrade(); id != 0 {
			if err := s.wearUpgrade(id, func(b packet) error { return s.process(s.ctx, b) }); err != nil {
				return err
			}
			s.publishPeer()
		}
	}
	return nil
}

// A newly transferred knight can inherit rank one without having learned it.
func qaGearSting(t template) *attackSkill {
	if !qaStrikeForClass(t.class, 223) {
		return nil
	}
	for _, d := range t.skills {
		if d.ID == 223 && qaStrikeDefinition(d) {
			return d.Attack
		}
	}
	for _, v := range t.training {
		if v.ID == 223 && v.Level == 1 && v.NPC && !v.Auto && v.Required <= t.level && v.Cost > 0 &&
			v.Def.ID == v.ID && v.Def.DisplayLevel == v.Level && qaStrikeDefinition(v.Def) {
			return v.Def.Attack
		}
	}
	return nil
}

// A Knight can be left bare-handed when the coupon sword expires in
// the field. The initial Squire's Sword cannot be transferred to a pet,
// but can still be equipped by its owner through the normal UseItem path.
func (s *play) recoverKnightStarter(v *held, level int32) bool {
	return v.ItemID == 2369 && v.ObjectID > 0 && v.Quantity == 1 && v.CharacterID == s.selected.ObjectID &&
		v.def.slot == 7 && v.def.weaponType == "SWORD" && !v.def.temporary &&
		s.worldBot && !s.localMapBot && !s.qaPilot && s.game.server.ID == 1 && s.activeSlot == 0 &&
		s.selected.ClassID == 4 && level >= 20 && level < 40 &&
		strings.HasPrefix(s.user, "w1_starter_") && s.ownsCharacter()
}

func (s *play) gearEvaluator() func(*held) int64 {
	b := s.bag()
	base := s.base()
	mage := starterFor(s.selected.ClassID) == 10
	kit := s.bartzKit()
	bartz := kit || s.bartzGear()
	qaSecond := s.qaPilot && secondParent(s.selected.ClassID) != 0
	class := s.selected.ClassID
	if bartz {
		class = classFamily(s.selected.ClassID)
		mage = bartzMage(class)
	}
	qaKnight := s.qaPilot && (class == 4 || class == 19 || class == 32)
	if qaKnight {
		class = qaGearProfile(class)
	}
	var worn [13]*held
	for i := range b {
		if slot := b[i].EquippedSlot; slot >= 0 && slot < 13 {
			worn[slot] = &b[i]
		}
	}
	// Allow an owned one-hander to unlock an existing shield or Sting.
	// Quotes have no object ID and still require an actual stat upgrade.
	keepSword := s.qaPilot && s.selected.ClassID == 32
	recoverShield, recoverSting := false, false
	if main := worn[7]; s.qaPilot && main != nil && qaFirstLesson(s.selected.ClassID, 153) {
		if main.def.mask == 16384 {
			recoverShield = slices.ContainsFunc(b, func(h held) bool {
				return h.EquippedSlot < 0 && !s.qaPair.blocked[h.ObjectID] && h.def.isShield() &&
					h.def.stats["sDef"] > 0 && qaGearGrade(h.def) && wearableGrade(h.def.grade, base.level)
			})
		}
		if w := qaGearSting(base); w != nil {
			keepSword = true
			recoverSting = !slices.Contains(w.weapons, main.def.weaponType)
		}
	}
	score := func(d itemDef) int64 {
		st := d.stats
		switch d.slot {
		case 7:
			if mage {
				return int64(st["mAtk"])*4 + int64(st["pAtk"])
			}
			return int64(st["pAtk"]) * int64(st["pAtkSpd"]) / 100
		case 1, 2, 3, 4, 5:
			return int64(st["mDef"])
		case 8:
			return int64(st["sDef"])
		default:
			return int64(st["pDef"])
		}
	}
	return func(v *held) int64 {
		d := v.def
		slot := d.slot
		if v.EquippedSlot >= 0 || slot < 0 || slot >= 13 || d.category == 3 || d.stackable || d.lure || d.nonCombatRod || d.petSpecies != "" || d.potion != nil || !wearableGrade(d.grade, base.level) {
			return 0
		}
		if d.petRestricted && !s.recoverShadowWeapon(v) && (worn[7] != nil || !s.recoverKnightStarter(v, base.level)) {
			return 0
		}
		// A drop or crafted item must meet the same class restrictions
		// as a QA purchase. Quest weapons are handled before evaluation.
		if (qaSecond || qaKnight && (slot == 7 || slot == 8)) && !bartzSuitable(class, d) {
			return 0
		}
		if keepSword && slot == 7 && d.weaponType != "SWORD" {
			return 0
		}
		if slot == 7 && (d.stats["pAtkSpd"] <= 0 || d.stats["pAtkRange"] <= 0 || d.bow && b.arrowFor(d.grade) == nil) {
			return 0
		}
		if slot == 8 && (!d.isShield() || worn[7] != nil && worn[7].def.mask == 16384) {
			return 0
		}
		if slot == 11 && worn[10] != nil && worn[10].def.mask == 0x8000 {
			return 0
		}
		if (d.mask == 6 || d.mask == 48) && worn[slot] != nil && slot < 12 && (worn[slot+1] == nil || (s.qaPilot || kit) && qaReplaceSecond(d, worn[slot], worn[slot+1])) {
			slot++
		}
		delta := score(d)
		if prev := worn[slot]; prev != nil {
			if prev.def.category == 3 {
				return 0
			}
			if slot == 7 && v.ObjectID > 0 && (recoverShield || recoverSting) {
				return delta
			}
			delta -= score(prev.def)
		} else if slot == 7 {
			if mage {
				delta -= int64(base.mAtk)*4 + int64(base.pAtk)
			} else {
				delta -= int64(base.pAtk) * int64(base.pSpeed) / 100
			}
		}
		if slot == 10 && d.mask == 0x8000 && worn[11] != nil {
			if bartz && worn[11].def.category == 3 {
				return 0
			}
			delta -= score(worn[11].def)
		}
		if slot == 7 && d.mask == 16384 && worn[8] != nil {
			if bartz && worn[8].def.category == 3 {
				return 0
			}
			delta -= score(worn[8].def)
		}
		if bartz {
			if !bartzSuitable(class, d) {
				return 0
			}
			if delta > 0 {
				if kit {
					return kitPriority(class, v, slot, &worn, base.level, delta)
				}
				return bartzGearPriority(class, v, worn[slot], base.level)
			}
		}
		return delta
	}
}
