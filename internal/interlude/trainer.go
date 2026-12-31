// SkillLearnData, Folk.showSkillList and RequestAcquireSkill (CLASS).
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func (s *play) withTraining(t template) template {
	if len(s.learned) == 0 {
		return t
	}
	t.skills = slices.Clone(t.skills)
	for _, d := range s.learned {
		if d.ID == 328 {
			t.traits.wisdom = d.Factor
		}
		if d.ID == 329 {
			t.traits.health = d.Factor
		}
		if d.ID == 150 {
			t.maxLoad = int32(float64(t.maxLoad) * d.Bonus)
		}
		i := slices.IndexFunc(t.skills, func(k skillDefinition) bool { return k.ID == d.ID })
		if i >= 0 {
			t.skills[i] = d
		} else {
			t.skills = append(t.skills, d)
		}
	}
	return t
}
func (s *play) resumeTraining(ctx context.Context) error {
	if s.game.teachers == nil && (len(s.game.gmSkills) == 0 || s.worldBot || s.localMapBot) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, e := s.game.q.LearnedSkills(ctx, storage.LearnedSkillsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID})
	if e != nil {
		return e
	}
	s.learned = nil
	training := s.game.classes[s.selected.ClassID].training
	if s.worldBot && s.selected.ClassID == 15 {
		for _, lesson := range s.game.partyRevival {
			if s.base().level >= lesson.Required {
				training = append(training[:len(training):len(training)], lesson)
			}
		}
	}
	if f := s.anglingData(); f != nil {
		training = slices.Concat(training, f.skills)
	}
rowsLoop:
	for _, row := range rows {
		if r := s.game.fighterRanks[[2]int32{row.SkillID, row.SkillLevel}]; r != nil && s.selected.ClassID >= 88 {
			for _, v := range training {
				if v.ID == row.SkillID && v.Level == r.price.Base && v.Def.Attack != nil {
					d := v.Def
					d.DisplayLevel = r.price.Rank
					d.Attack = &r.attack
					if d.ID == 302 {
						d.Debuff, d.Mode = "true", "A2"
					}
					if enchantableBoon(d.ID) || d.ID == 112 || d.ID == 28 || d.ID == 302 || d.ID == 320 {
						d.Modifier = r.attack.modifier
						d.Initial, d.Cost = r.attack.initial, r.attack.cost
					}
					s.learned = append(s.learned, d)
					continue rowsLoop
				}
			}
		}
		if m := s.game.gludio; m != nil && row.SkillLevel >= 101 && s.selected.ClassID >= 88 {
			if w := m.bySkill[[2]int32{row.SkillID, row.SkillLevel}]; w != nil {
				for _, v := range training {
					if v.ID == w.ID && v.Level == w.Base && v.Def.ID == w.ID {
						d := v.Def
						d.DisplayLevel = w.Rank
						s.learned = append(s.learned, d)
						continue rowsLoop
					}
				}
			}
		}
		for _, v := range training {
			if v.Def.ID != 0 && v.ID == row.SkillID && v.Level == row.SkillLevel {
				s.learned = append(s.learned, v.Def)
				continue rowsLoop
			}
		}
		// A GM can teach a rank from another class to the active class slot.
		if d, ok := s.game.gmSkills[[2]int32{row.SkillID, row.SkillLevel}]; ok && !s.worldBot && !s.localMapBot {
			s.learned = append(s.learned, d)
		}
	}
	return nil
}
func (s *play) available() []skillLearn {
	t := s.base()
	known := map[int32]int32{}
	for _, v := range t.skills {
		known[v.ID] = v.DisplayLevel
	}
	return s.lessons(t, known)
}

func linkOrFlareLesson(class int32, v skillLearn) bool {
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	w := v.Def.Attack
	if w == nil || w.id != v.ID || w.rank != v.Level || v.Level < 1 || w.power <= 0 || !combatBook(v) {
		return false
	}
	return v.ID == 1159 && (class == 13 || class == 40) && v.Level <= 22 || v.ID == 1231 && (class == 12 || class == 27) && v.Level <= 28
}

func combatBook(v skillLearn) bool {
	if v.Level != 1 {
		return len(v.Books) == 0
	}
	id := map[int32]int32{45: 1378, 262: 3053, 1181: 1052, 1274: 4916, 1175: 1370, 1178: 1371, 1220: 1372, 1105: 1534, 1229: 1856, 1251: 3116, 1045: 3096, 1268: 4910, 1016: 1514, 1126: 1404, 1151: 1516, 1380: 8380, 1395: 8395, 1398: 8398, 1159: 3066, 1231: 3081, 15: 1513, 1069: 1394, 1201: 1415, 1031: 1386, 1172: 1411, 1217: 3429, 1219: 3431, 1013: 1385, 1020: 3068, 1401: 8401, 1402: 8402}[v.ID]
	return len(v.Books) == 1 && v.Books[0].ID == id && v.Books[0].Count == 1
}

func mysticSpellUpgrade(class int32, v skillLearn) bool {
	if v.Required < 20 || v.Required >= 40 {
		return false
	}
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	if profession.IsAdvanced(int(class)) {
		class = int32(profession.Parent(int(class)))
	}
	return firstMysticSpell(class, v.ID, v.Level)
}

func orcSpiritRank(class int32, d skillDefinition) bool {
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	w := d.Attack
	if d.disabled || d.Mode != "A2" || d.TargetKind != "SELF" || d.MagicKind != "" || w == nil || w.id != d.ID ||
		w.rank != d.DisplayLevel || w.rank < 1 || (class != 46 && (class != 45 || w.rank != 1)) ||
		w.initial != 0 || w.cost <= 0 || w.hit <= 0 || w.reuse <= 0 || w.modifier == nil || w.modifier.priority != w.rank || w.modifier.spirit == nil {
		return false
	}
	m := w.modifier
	rules := m.spirit.rules
	if d.ID == 94 {
		return w.rank <= 2 && m.group == "PA_UP_SPECIAL" && len(rules) == 6
	}
	if d.Conditions.Player.HP != "30" || w.rank > 3 || m.group != "PINCH" {
		return false
	}
	switch d.ID {
	case 139:
		return len(rules) == 1 && rules[0].stat == "pDef" && rules[0].value > 1
	case 176:
		return len(rules) == 4
	}
	return false
}

func orcSpiritLesson(class int32, v skillLearn) bool {
	return v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0 && v.Level == v.Def.DisplayLevel && v.Def.ID == v.ID && orcSpiritRank(class, v.Def) && v.Required == v.Def.Attack.magicLevel
}

func orcLionheartClass(class int32) bool {
	return class == 45 || class == 46 || class == 113
}

func orcLionheartLesson(class int32, v skillLearn) bool {
	return v.ID == 287 && v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0 &&
		v.Level == v.Def.DisplayLevel && lionheartRank(class, v.Def) && v.Required == v.Def.Attack.magicLevel
}

func battleRoarLesson(class int32, v skillLearn) bool {
	return v.ID == 121 && v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0 &&
		v.Level == v.Def.DisplayLevel && battleRoarRank(class, v.Def) && v.Required == v.Def.Attack.magicLevel
}

// A nil rank map lists supported lessons for the GM catalog without
// restricting the learner to the next rank or a minimum character level.
func (s *play) lessons(t template, known map[int32]int32) []skillLearn {
	var list []skillLearn
	advancedClass := s.game.careers != nil && profession.IsAdvanced(int(t.class))
	dwarf := s.game.careers != nil && advancedDwarf(t.class)
	training := t.training
	if s.worldBot && t.class == 15 {
		training = slices.Concat(training, s.game.partyRevival)
	}
	for _, v := range training {
		advanced := advancedClass || dwarf && dwarfCombatSkill(v.ID)
		if v.ID != 1368 && (advanced || secondBoon(v.ID).ranks > 0) && (v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || v.Auto || !v.NPC || v.Cost <= 0) {
			continue
		}
		if promotedFighter(t.class) && t.class != 4 && t.class != 5 && v.Def.ID == 0 {
			continue
		}
		// The human Warrior line also learns Lionheart through the default branch.
		if v.ID == 287 && orcLionheartClass(t.class) && (s.game.careers == nil || !orcLionheartLesson(t.class, v)) {
			continue
		}
		// Only offer ranks whose effects are executable. Never charge for a placeholder.
		switch v.ID {
		case 94, 139, 176:
			if s.game.careers == nil || !orcSpiritLesson(t.class, v) {
				continue
			}
		case 121:
			if s.game.careers == nil || !battleRoarLesson(t.class, v) {
				continue
			}
		case 34:
			if s.game.careers == nil || !bandageLesson(t.class, v) {
				continue
			}
		case 248:
			eligible := t.class == 56 && v.Level == 1 || (t.class == 57 || t.class == 118) && v.Level >= 1 && v.Level <= 5
			if s.game.careers == nil || !eligible || v.Def.ID != 248 || v.Def.DisplayLevel != v.Level || v.Def.Mode != "P" || !v.NPC || v.Auto || v.Cost <= 0 || len(v.Books) != 0 {
				continue
			}
		case 312:
			if s.game.careers == nil || (!advanced && !firstCombatSkill(t.class, v.ID, v.Level)) ||
				v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || v.Def.stance == nil ||
				!v.NPC || v.Auto || v.Cost <= 0 || len(v.Books) != 0 {
				continue
			}
		case 1151:
			if s.game.careers == nil || !corpseDrainLesson(t.class, v) {
				continue
			}
		case 1175, 1178, 1181, 1220, 1274:
			w := v.Def.Attack
			if s.game.careers == nil || !mysticSpellUpgrade(t.class, v) || !v.NPC || v.Auto || v.Cost <= 0 || !combatBook(v) || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || w == nil || w.id != v.ID || w.rank != v.Level || w.power <= 0 || w.hate <= 0 {
				continue
			}
		case 15, 1031, 1069, 1172, 1201:
			w := v.Def.Attack
			if s.game.careers == nil || (!advanced && !firstCombatSkill(t.class, v.ID, v.Level)) ||
				v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || w == nil || w.id != v.ID || w.rank != v.Level || ((v.ID == 1069 || v.ID == 1201) && w.curse == nil) ||
				!v.NPC || v.Auto || v.Cost <= 0 || !combatBook(v) {
				continue
			}
		case 45:
			w := v.Def.Attack
			if s.game.careers == nil || (!advanced && !firstCombatSkill(t.class, v.ID, v.Level)) ||
				v.Level < 1 || v.Level > 9 || v.Def.TargetKind != "SELF" || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level ||
				w == nil || w.id != v.ID || w.rank != v.Level || w.heal <= 0 ||
				!v.NPC || v.Auto || v.Cost <= 0 || !combatBook(v) {
				continue
			}
		case 28, 92, 100, 112, 223, 255, 302, 320:
			w := v.Def.Attack
			if s.game.careers == nil || (!advanced && !firstCombatSkill(t.class, v.ID, v.Level)) ||
				v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || w == nil || w.id != v.ID || w.rank != v.Level ||
				!v.NPC || v.Auto || v.Cost <= 0 || len(v.Books) != 0 {
				continue
			}
		case 13, 25, 283, 299, 301, 448, 1111, 1128, 1129, 1154, 1225, 1226, 1227, 1228, 1276, 1277, 1278, 1331, 1332, 1333, 1334, 1406, 1407, 1408:
			if s.game.gludio == nil || v.Def.ID != v.ID || s.game.gludio.bySkill[[2]int32{v.ID, v.Level}] == nil {
				continue
			}
		case 147, 153, 217, 232, 318, 322:
			if !promotedFighter(t.class) && !advanced || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || !v.NPC || v.Auto || v.Cost <= 0 {
				continue
			}
		case 1036, 1059, 1077, 1085, 1086, 1087, 1182, 1189, 1191, 1240, 1242:
			if !advanced && (s.game.careers == nil || !firstBoonRank(t.class, v.ID, v.Level)) {
				continue
			}
			if !v.Def.Attack.peerShield() {
				continue
			}
		case 1040, 1068:
			if v.Level > 1 {
				if s.game.careers == nil || !supportLesson(t.class, v) || v.Def.Attack == nil || v.Def.Attack.modifier == nil {
					continue
				}
				break
			}
			fallthrough
		case 1010, 1164, 1304:
			if advanced && advancedModifier(v.ID) && v.Def.Attack != nil && v.Def.Attack.modifier != nil {
				break
			}
			if v.Level != 1 || v.Def.Attack == nil || v.Def.Attack.modifier == nil || len(v.Books) != 1 || v.Books[0].Count != 1 || v.Cost <= 0 {
				continue
			}
		case 172, 1368:
			capRank := dwarfCraftLimit(t.class)
			if capRank == 0 || len(s.game.recipes) == 0 || v.Def.ID != v.ID || !v.NPC || v.Auto {
				continue
			}
			if v.ID == 172 && v.Level > capRank || v.ID == 1368 && !recipeExpansion(v) {
				continue
			}
		case 295:
			if s.game.damageArea == nil || v.Def.Bonus <= 0 {
				continue
			}
		case 226:
			if v.Def.Period <= 0 {
				continue
			}
		case 1045, 1268, 1105, 1229, 1251:
			w := v.Def.Attack
			if s.game.careers == nil || !supportLesson(t.class, v) || w == nil || w.id != v.ID || w.rank != v.Level || w.cost <= 0 || w.initial <= 0 || w.reuse <= 0 {
				continue
			}
			if v.ID == 1105 {
				if w.activation != 20 || w.hate <= 0 || w.area != 0 {
					continue
				}
			} else if w.modifier == nil || careerChant(w.id) && (!w.aura || w.area != 1000) || !careerChant(w.id) && !w.peerShield() {
				continue
			}
		case 1126:
			if s.game.careers == nil || !supportLesson(t.class, v) || v.Def.Attack == nil || v.Def.Attack.id != v.ID || v.Def.Attack.rank != v.Level || v.Def.Attack.heal <= 0 {
				continue
			}
		case 1016:
			if !s.worldBot {
				if _, ok := supportRank(v.Def); !ok || s.game.careers == nil || v.Def.TargetKind != "PC_BODY" || !supportLesson(t.class, v) {
					continue
				}
				break
			}
			if v.Def.TargetKind == "PC_BODY" {
				continue
			}
			if _, ok := supportRank(v.Def); !ok || !s.worldBot || t.class != 15 || v.Def.ID != 1016 || v.Cost <= 0 || !v.NPC || v.Auto {
				continue
			}
		case 1011, 1015, 1090, 1147, 1184:
			if v.Required >= 20 {
				w := v.Def.Attack
				if s.game.careers == nil || !mysticSpellUpgrade(t.class, v) || !combatBook(v) || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || w == nil || w.id != v.ID || w.rank != v.Level {
					continue
				}
				if (v.ID == 1011 || v.ID == 1015) && w.heal <= 0 || (v.ID == 1090 || v.ID == 1147) && (w.drain <= 0 || w.power <= 0) || v.ID == 1184 && (w.curse == nil || w.power <= 0) {
					continue
				}
			}
			fallthrough
		case 1012, 42, 254, 1092, 1095, 1097, 1100, 1168, 1206, 16, 56, 58, 70, 77, 91, 1007, 1027:
			if v.Def.Attack == nil || v.Cost <= 0 || v.Auto || !v.NPC {
				continue
			}
		case 1013, 1020, 1401, 1402:
			if s.game.careers == nil || !recoveryLesson(t.class, v) {
				continue
			}
		case 1380, 1395, 1398:
			class := t.class
			if class >= 88 {
				class = int32(profession.Parent(int(class)))
			}
			w := v.Def.Attack
			if !advanced || w == nil || w.id != v.ID || w.rank != v.Level || v.Level < 1 || v.Level > 10 || !combatBook(v) {
				continue
			}
			if v.ID == 1380 {
				if class != 14 && class != 28 && class != 41 {
					continue
				}
			} else if class != 16 && class != 17 && class != 30 && class != 43 {
				continue
			}
		case 1159, 1231:
			if !advanced || !linkOrFlareLesson(t.class, v) {
				continue
			}
		case 1217, 1219:
			if !advanced || !greaterLesson(t.class, v) {
				continue
			}
		case 262, 1218, 1275:
			if !advanced || v.Def.Attack == nil || v.ID == 262 && !combatBook(v) {
				continue
			}
		case 328, 329:
			if !advanced || v.Def.Factor <= 0 {
				continue
			}
		case 3, 29, 146, 150, 251, 252, 253, 294, 141, 142, 244, 249, 250, 1001, 1177:
		default:
			toggle := professionToggle(v.ID) && v.Def.stance != nil
			spell := (fighterSelf(v.ID) || elementalSpell(v.ID)) && v.Def.Attack != nil
			firstLesson := spell && firstCombatSkill(t.class, v.ID, v.Level)
			if s.game.careers != nil && firstProfession(t.class) && firstPassive(&v) && v.Def.ID == v.ID && v.Def.DisplayLevel == v.Level && v.Def.Mode == "P" && len(v.Def.passive) > 0 {
				firstLesson = true
			}
			if !firstLesson && (!advanced || len(v.Def.passive) == 0 && !toggle && !spell) {
				continue
			}
		}
		if known == nil || t.level >= v.Required && known[v.ID]+1 == v.Level {
			list = append(list, v)
		}
	}
	return list
}
func (s *play) trainingMenu(n *npc) error {
	if !slices.Contains(s.game.teachers[n.data.ID], s.selected.ClassID) {
		return s.showPage(n, s.game.denial[n.data.ID])
	}
	list := s.available()
	msg := packet{0x8a}.ints(0, int32(len(list)))
	for _, v := range list {
		msg = msg.ints(v.ID, v.Level, v.Level, v.Cost, 0)
	}
	s.trainer = n.id
	return s.send(msg)
}
func equipmentMastery(id int32) bool {
	switch id {
	case 141, 142, 147, 153, 205, 216, 217, 227, 231, 232, 257, 293:
		return true
	}
	return false
}

func startingMysticLesson(class int32, v skillLearn) bool {
	switch class {
	case 10, 25, 38, 49:
		switch v.ID {
		case 1177, 1184, 1011, 1012, 1168, 1147, 1015, 1027, 1164, 1206, 1090, 1097, 1100, 1095, 1092:
			return v.Required < 20 && v.NPC && !v.Auto
		}
	}
	return false
}

func (s *play) learn(b []byte) error {
	n := s.serviceNPC()
	if n == nil || s.trainer != n.id || len(b) != 13 {
		return s.send(packet{37})
	}
	kind := int32(le.Uint32(b[9:]))
	if kind == 2 {
		return s.learnImperium(n, b)
	}
	var list []skillLearn
	switch {
	case kind == 1 && n.data.Type == "Fisherman" && s.anglingData() != nil:
		list = s.fishLessons()
	case kind == 0 && slices.Contains(s.game.teachers[n.data.ID], s.selected.ClassID):
		list = s.available()
	default:
		return s.send(packet{37})
	}
	for _, v := range list {
		if v.ID != int32(le.Uint32(b[1:])) || v.Level != int32(le.Uint32(b[5:])) {
			continue
		}
		if b[0] == 0x6b {
			msg := packet{0x8b}.ints(v.ID, v.Level, v.Cost, kind, int32(len(v.Books)))
			for _, book := range v.Books {
				msg = msg.ints(99, book.ID, book.Count, 0, 50)
			}
			return s.send(msg)
		}
		c := s.selected
		var gain storage.SpendSPRow
		mystic := kind == 0 && !s.worldBot && !s.localMapBot && (startingMysticLesson(c.ClassID, v) || mysticSpellUpgrade(c.ClassID, v))
		var refusal int32
		before := s.actor.progress.Load()
		err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
			if mystic || s.worldBot || v.ID == 42 || equipmentMastery(v.ID) || firstBoonRank(c.ClassID, v.ID, v.Level) || firstCombatSkill(c.ClassID, v.ID, v.Level) || firstPassive(&v) || profession.IsAdvanced(int(c.ClassID)) || promotedFighter(c.ClassID) || v.ID == 172 || v.ID == 1368 || s.game.gludio != nil && s.game.gludio.bySkill[[2]int32{v.ID, v.Level}] != nil {
				if s.game.experience == nil || v.Required < 1 || int(v.Required) >= len(s.game.experience.ToLevel) {
					return errRefused
				}
				class, e := q.LockFighterTraining(ctx, storage.LockFighterTrainingParams{OwnerName: s.user, ObjectID: c.ObjectID, MinXp: s.game.experience.ToLevel[v.Required]})
				if e != nil {
					return e
				}
				if class != c.ClassID {
					return errRefused
				}
			}
			// TrainSkill checks the previous rank on UPDATE only. Guard INSERT too.
			// Only Wind Strike I is innate among the starting mystics' multi-rank spells.
			requiresPrevious := mystic && (v.ID != 1177 || v.Level != 2) || equipmentMastery(v.ID) || firstPassive(&v) || advancedDwarf(c.ClassID) && dwarfCombatSkill(v.ID)
			switch v.ID {
			case 287:
				requiresPrevious = requiresPrevious || orcLionheartClass(c.ClassID)
			case 211, 212:
				// The Orc trees start at rank 1, but firstPassive stops at 40.
				requiresPrevious = requiresPrevious || c.ClassID == 46
			case 190, 260:
				requiresPrevious = requiresPrevious || c.ClassID == 46
			case 34, 45, 58, 70, 77, 91, 92, 94, 121, 139, 148, 172, 176, 262, 1105, 1229, 1251, 1045, 1268, 1016, 1040, 1068, 1126, 15, 28, 100, 112, 191, 223, 245, 248, 255, 285, 302, 312, 320, 1368, 1031, 1069, 1172, 1201, 1151, 1380, 1395, 1398, 1159, 1231, 1217, 1219, 1013, 1020, 1401, 1402:
				requiresPrevious = true
			}
			if requiresPrevious && v.Level > 1 {
				rows, e := q.LearnedSkills(ctx, storage.LearnedSkillsParams{OwnerName: s.user, ObjectID: c.ObjectID})
				if e != nil {
					return e
				}
				if !slices.ContainsFunc(rows, func(row storage.InterludeTraining) bool {
					return row.SkillID == v.ID && row.SkillLevel == v.Level-1
				}) {
					return errRefused
				}
			}
			spendSP := func() error {
				var err error
				gain, err = q.SpendSP(ctx, storage.SpendSPParams{OwnerName: s.user, ObjectID: c.ObjectID, Cost: v.Cost})
				return err
			}
			// RequestAcquireSkill checks SP before books. Use the locked balance;
			// the exchange rolls back the debit if any later check fails.
			if mystic {
				if e := spendSP(); e != nil {
					if errors.Is(e, sql.ErrNoRows) {
						refusal = 278
					}
					return e
				}
			}
			for _, book := range v.Books {
				item := s.findItem(book.ID)
				if mystic && (item == nil || item.Quantity < book.Count) {
					refusal = 276
					return errRefused
				}
				if e := s.spend(ctx, q, item, book.Count); e != nil {
					return e
				}
			}
			count, e := q.TrainSkill(ctx, storage.TrainSkillParams{OwnerName: s.user, ObjectID: c.ObjectID, Skill: v.ID, Rank: v.Level})
			if e != nil {
				return e
			}
			if count != 1 {
				return errRefused
			}
			if mystic {
				return nil
			}
			return spendSP()
		})
		if refusal != 0 && errors.Is(err, errRefused) {
			if err := s.send(packet{0x64}.ints(refusal, 0)); err != nil {
				return err
			}
			return s.trainingMenu(n)
		}
		if err != nil {
			return s.exchangeResult(err)
		}
		c.Sp, c.Xp = gain.Sp, gain.Xp
		s.actor.progress.CompareAndSwap(before, &storage.AwardInterludeRow{Xp: gain.Xp, Sp: gain.Sp})
		if err = s.resumeTraining(s.ctx); err != nil {
			return err
		}
		if v.ID == 1013 {
			s.publishPeer()
		}
		if err = s.send(packet{0x8e}, s.bag().list(0), s.info(), s.base().skillList()); err != nil {
			return err
		}
		if v.Level > 1 {
			if err = s.refreshSkillShortcuts(v.ID); err != nil {
				return err
			}
		}
		if kind == 1 {
			return s.fishTraining(n)
		}
		return s.trainingMenu(n)
	}
	return s.send(packet{37})
}
