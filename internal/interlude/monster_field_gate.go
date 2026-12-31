package interlude

import (
	"strconv"
	"strings"
)

func fieldControlSkill(id int32) bool {
	switch id {
	case 4046, 4047, 4072, 4073, 4075, 4118, 4120:
		return true
	}
	return false
}

// CT0 AttackableAI.findParameterizedSkillSlot and passesParameterizedGates.
// The NPC's named skill parameters share the XML collection with pet skills.
// Check the first matching slot, independent of XML order.
func (s *play) fieldControlAllowed(n *npc, w *attackSkill, from, to point, roll func(int32) int32) bool {
	if !fieldControlSkill(w.id) {
		return true
	}
	if w.id == 4120 && s.game.npcWeaponKind(n) != "BOW" {
		return false
	}
	slot := 7
	for _, ref := range n.data.PetSkills {
		if ref.ID != w.id || len(ref.Name) != 10 || !strings.HasPrefix(ref.Name, "Skill0") || !strings.HasSuffix(ref.Name, "_ID") {
			continue
		}
		if i := int(ref.Name[6]) - '0'; i > 0 && i < slot {
			slot = i
		}
	}
	if slot == 7 {
		return true
	}
	prefix := "Skill0" + strconv.Itoa(slot) + "_"
	value := func(key string, fallback int) int {
		for _, param := range n.data.Params {
			if param.Name == prefix+key {
				v, err := strconv.Atoi(param.Value)
				if err == nil {
					return v
				}
				break
			}
		}
		return fallback
	}
	probability := value("Probablity", 0)
	checkDist := value("Check_Dist", 0) == 1
	high := value("HighHP", 0)
	if probability == 0 {
		if !checkDist && high == 0 && value("AttackSplash", 0) != 1 && value("MainAttack", 0) != 1 && value("Target", 0) <= 0 {
			return false
		}
	} else if int(roll(10000)) >= probability {
		return false
	}
	if checkDist {
		dist := int(distance2(from, to))
		if dist < value("Dist_Min", 0) || dist > value("Dist_Max", 2147483647) {
			return false
		}
	}
	if high > 0 {
		hp, maximum := float64(n.hp), float64(n.maxHP)
		if value("HPTarget", 0) != 1 {
			target, _, _ := s.attributes()
			hp, maximum = s.health, target.hp
		}
		if maximum <= 0 || hp*100/maximum <= float64(high) {
			return false
		}
	}
	return true
}
