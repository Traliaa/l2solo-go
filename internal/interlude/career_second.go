package interlude

// The first rank of these spell lines may be inherited. Use the same
// abnormal group and rank tables for the starter and advanced trees.
func advancedModifier(id int32) bool {
	switch id {
	case 77, 91, 1040, 1068, 1164, 1304:
		return true
	}
	return secondBoon(id).ranks != 0
}

// CT0 single-stat boons use the same single-target cast path.
// Each line has its own abnormal group even when an herb raises the same stat.
type boonLine struct {
	stat, group string
	ranks       int32
}

func secondBoon(id int32) boonLine {
	switch id {
	case 1045:
		return boonLine{"maxHp", "MAX_HP_UP", 6}
	case 1268:
		return boonLine{"absorbDam", "VAMPIRIC_ATTACK", 4}
	case 1036:
		return boonLine{"mDef", "MD_UP", 2}
	case 1059:
		return boonLine{"mAtk", "MA_UP", 3}
	case 1077:
		return boonLine{"critRate", "CRITICAL_PROB_UP", 3}
	case 1085:
		return boonLine{"mAtkSpd", "CASTING_TIME_DOWN", 3}
	case 1086:
		return boonLine{"pAtkSpd", "ATTACK_TIME_DOWN", 2}
	case 1087:
		return boonLine{"rEvas", "AVOID_UP", 3}
	case 1182:
		return boonLine{"waterRes", "ARMOR_WATER", 3}
	case 1189:
		return boonLine{"windRes", "ARMOR_WIND", 3}
	case 1191:
		return boonLine{"fireRes", "ARMOR_FIRE", 3}
	case 1240:
		return boonLine{"accCombat", "HIT_UP", 3}
	case 1242:
		return boonLine{"critDmg", "CRITICAL_DMG_UP", 3}
	}
	return boonLine{}
}

func singleUndead(id int32) bool { return id == 49 || id == 1031 || id == 1028 || id == 1042 }
