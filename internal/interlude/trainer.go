// SkillLearnData, Folk.showSkillList and RequestAcquireSkill (CLASS).
package interlude

import (
	"context"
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

// A nil rank map lists supported lessons for the GM catalog without
// restricting the learner to the next rank or a minimum character level.
func (s *play) lessons(t template, known map[int32]int32) []skillLearn {
	var list []skillLearn
	advanced := s.game.careers != nil && profession.IsAdvanced(int(t.class))
	training := t.training
	if s.worldBot && t.class == 15 {
		training = slices.Concat(training, s.game.partyRevival)
	}
	for _, v := range training {
		if advanced && (v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || v.Auto || !v.NPC || v.Cost <= 0) {
			continue
		}
		if promotedFighter(t.class) && t.class != 4 && t.class != 5 && v.Def.ID == 0 {
			continue
		}
		// Only offer ranks whose effects are executable. Never charge for a placeholder.
		switch v.ID {
		case 13, 25, 283, 299, 301, 448, 1111, 1128, 1129, 1154, 1225, 1226, 1227, 1228, 1276, 1277, 1278, 1331, 1332, 1333, 1334, 1406, 1407, 1408:
			if s.game.gludio == nil || v.Def.ID != v.ID || s.game.gludio.bySkill[[2]int32{v.ID, v.Level}] == nil {
				continue
			}
		case 147, 153, 217, 232, 318, 322:
			if !promotedFighter(t.class) && !advanced || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || !v.NPC || v.Auto || v.Cost <= 0 {
				continue
			}
		case 1010, 1040, 1068, 1164, 1304:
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
			if v.ID == 172 && v.Level > capRank || v.ID == 1368 && (v.Required > 20 || len(v.Books) != 1) {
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
		case 1016:
			if _, ok := supportRank(v.Def); !ok || !s.worldBot || t.class != 15 || v.Def.ID != 1016 || v.Cost <= 0 || !v.NPC || v.Auto {
				continue
			}
		case 1012, 42, 254, 1092, 1095, 1097, 1100, 1168, 1184, 1206, 16, 56, 58, 70, 77, 91, 1007, 1011, 1015, 1027, 1090, 1147:
			if v.Def.Attack == nil || v.Cost <= 0 || v.Auto || !v.NPC {
				continue
			}
		case 262, 1218, 1275:
			if !advanced || v.Def.Attack == nil {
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
			firstLesson := spell && firstFighterSkill(t.class, v.ID)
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
func (s *play) learn(b []byte) error {
	n := s.serviceNPC()
	if n == nil || s.trainer != n.id || len(b) != 13 {
		return s.send(packet{37})
	}
	kind := int32(le.Uint32(b[9:]))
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
		before := s.actor.progress.Load()
		err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
			if s.worldBot && (s.game.experience == nil || v.Required < 1 || int(v.Required) >= len(s.game.experience.ToLevel)) {
				return errRefused
			}
			if s.worldBot || profession.IsAdvanced(int(c.ClassID)) || promotedFighter(c.ClassID) || v.ID == 172 || s.game.gludio != nil && s.game.gludio.bySkill[[2]int32{v.ID, v.Level}] != nil {
				class, e := q.LockFighterTraining(ctx, storage.LockFighterTrainingParams{OwnerName: s.user, ObjectID: c.ObjectID, MinXp: s.game.experience.ToLevel[v.Required]})
				if e != nil {
					return e
				}
				if class != c.ClassID {
					return errRefused
				}
			}
			for _, book := range v.Books {
				if e := s.spend(ctx, q, s.findItem(book.ID), book.Count); e != nil {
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
			gain, e = q.SpendSP(ctx, storage.SpendSPParams{OwnerName: s.user, ObjectID: c.ObjectID, Cost: v.Cost})
			return e
		})
		if err != nil {
			return s.exchangeResult(err)
		}
		c.Sp, c.Xp = gain.Sp, gain.Xp
		s.actor.progress.CompareAndSwap(before, &storage.AwardInterludeRow{Xp: gain.Xp, Sp: gain.Sp})
		if err = s.resumeTraining(s.ctx); err != nil {
			return err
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
