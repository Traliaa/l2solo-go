package interlude

import "os"

func (s *play) bartzGear() bool {
	return s.worldBot && s.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_GEAR") == "1"
}

// Class families use the second profession for characters after a saga.
func bartzMage(class int32) bool {
	return class >= 10 && class <= 17 || class >= 25 && class <= 30 ||
		class >= 38 && class <= 43 || class >= 49 && class <= 52
}

// Bartz-1000 Supplies.suitable, restricted to equipment understood by CT0.
// Before the second transfer the server has no guaranteed future profession.
func bartzSuitable(class int32, d itemDef) bool {
	if class < 0 || class > 57 || d.sigil {
		return false
	}
	tank := class == 4 || class == 5 || class == 6 || class == 20 || class == 33
	switch d.slot {
	case 8:
		return tank && d.isShield()
	case 7:
		kind := d.weaponType
		if bartzMage(class) {
			// CT0 itemDef has no isMagicWeapon flag. The evaluator ranks by mAtk.
			return (kind == "SWORD" || kind == "BLUNT") && d.stats["mAtk"] > 0
		}
		if tank {
			return d.mask == 128 && (kind == "SWORD" || kind == "BLUNT")
		}
		switch class {
		case 2:
			return kind == "DUAL" || kind == "SWORD"
		case 3:
			return kind == "POLE"
		case 7, 22, 35:
			return kind == "DAGGER" || kind == "BOW" && d.bow
		case 8, 23, 36:
			return kind == "DAGGER"
		case 9, 24, 37:
			return kind == "BOW" && d.bow
		case 34:
			return kind == "DUAL"
		case 44, 45, 46:
			return kind == "SWORD" || kind == "BLUNT"
		case 47, 48:
			return kind == "DUALFIST"
		case 53, 54, 55, 56, 57:
			return kind == "BLUNT"
		default:
			return kind == "SWORD"
		}
	case 1, 3, 4:
		return d.category == 2
	case 6, 9, 10, 11, 12:
		if d.kind != 1 {
			return false
		}
		if !d.light && !d.heavy && !d.robe {
			return d.slot != 10 && d.slot != 11
		}
		if bartzMage(class) {
			return d.robe
		}
		switch class {
		case 7, 8, 9, 22, 23, 24, 35, 36, 37, 47, 48:
			return d.light
		default:
			return d.heavy || d.light && (d.grade == "" || d.grade == "NONE")
		}
	}
	return false
}

// GearItem.value for the enchant levels supported by the CT0 inventory.
func bartzGearValue(v *held) int64 {
	base := int64(v.def.price)
	if v.ItemID >= 6656 && v.ItemID <= 6662 || v.ItemID == 8191 {
		base *= 20
	}
	safe := int64(3)
	if v.def.mask == 0x8000 {
		safe = 4
	}
	plus := int64(min(16, max(0, v.EnchantLevel)))
	risk := max(0, plus-safe)
	return base + base*(4*min(safe, plus)+12*risk+3*risk*risk)/100
}

// Apply GearPlan.priority only to a positive CT0 upgrade after accounting for
// all displaced slots. UseItem replaces the first ring/earring when both
// slots are occupied, so compare against that exact item. No manual unequip.
func bartzGearPriority(class int32, candidate, old *held, level int32) int64 {
	d := candidate.def
	grade := shotGrade[d.grade]
	urgent := 3
	if old != nil && wearableGrade(old.def.grade, level) && bartzSuitable(class, old.def) {
		previous := shotGrade[old.def.grade]
		if previous > grade || previous == grade && d.price <= old.def.price || bartzGearValue(candidate) <= bartzGearValue(old) {
			return 0
		}
		urgent = 1
		if grade > previous {
			urgent = 2
		}
	}
	core, special := 4, 0
	switch d.slot {
	case 7:
		core = 9
		if urgent >= 2 {
			special = 5000
		}
		if class == 2 && d.weaponType == "DUAL" {
			special += 2
		}
	case 10:
		core = 8
	case 11:
		core = 7
	case 8:
		core = 6
	case 1, 3, 4:
		core = 2
	}
	priority := urgent*1000 + core*50 + int(grade)*4 + special
	// Reference price breaks ties. Keep the score below production's 1<<50
	// bonus for recipes whose materials are already available.
	return int64(priority)<<32 + int64(d.price)
}
