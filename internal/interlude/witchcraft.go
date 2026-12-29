package interlude

import (
	"context"

	"l2solo/internal/storage"
)

// CT0 0.1.27 Q00229. Events are resolved by the server, not client item IDs.
// A Zeruel hit/kill must refer to the current quest spawn. The last attack
// supplies the weapon check, not the equipment at loot collection time.
type witchEvent struct {
	npc                                    int32
	choice                                 string
	kill, attack, activeZeruel, bindingHit bool
	roll                                   int
}

func (e witchEvent) resolve(stage, class, level int32, diamondPaid bool, b map[int32]int32) trialResult {
	r := trialResult{stage: stage, delta: map[int32]int32{}}
	if stage < 0 || (class != 4 && class != 11 && class != 32) || stage == 0 && level < 39 {
		return r
	}
	has := func(id int32) bool { return b[id] > 0 }
	act := func(id int32, choice string) bool { return e.npc == id && !e.attack && !e.kill && e.choice == choice }
	switch stage {
	case 0:
		if act(30630, "08") {
			r.step(1, "08", 3308)
			if !diamondPaid {
				r.page = "08a"
				r.delta[7562] = 104
				if class == 11 {
					r.delta[7562] = 122
				}
			}
		}
	case 1:
		if act(30098, "03") && has(3308) {
			r.step(2, "03", -3308, 3309)
		}
	case 2:
		if !has(3309) {
			return r
		}
		switch {
		case e.kill && !e.attack:
			switch {
			case e.npc == 27099 && has(3314) && !has(3319):
				r.step(2, "", -3314, 3319)
			case e.npc == 27100 && has(3316):
				switch {
				case !has(3320):
					r.delta[3320] = 1
				case !has(3321):
					r.delta[3321] = 1
				case !has(3322):
					r.step(2, "", -3316, 3322)
				}
			case has(3310):
				switch {
				case e.npc == 20557 && b[3311] < 20:
					r.delta[3311] = 1
				case e.npc == 20565 && b[3313] < 20:
					r.delta[3313] = 1
				case e.npc >= 20577 && e.npc <= 20582 && b[3312] < 20 && e.roll >= 0 && e.roll < 5+int(e.npc-20577)/2:
					r.delta[3312] = 1
				}
			}
		case act(30110, "03") && !has(3310) && !has(3317):
			r.delta[3310] = 1
		case act(30110, "") && has(3310) && b[3311]+b[3312]+b[3313] == 60:
			r.step(2, "05", -3310, 3317)
			for id := int32(3311); id <= 3313; id++ {
				r.delta[id] = -b[id]
			}
		case act(30476, "02") && !has(3318):
			r.delta[3318] = 1
		case act(30063, "02") && !has(3314) && !has(3319):
			r.delta[3314] = 1
		case act(30314, "02") && !has(3315) && !has(3316) && !has(3322):
			r.delta[3315] = 1
		case act(30435, "02") && has(3315):
			r.step(2, "", -3315, 3316)
		}
		for id := int32(3317); id <= 3322; id++ {
			if b[id]+r.delta[id] != 1 {
				return r
			}
		}
		r.stage = 3
	case 3:
		if act(30630, "14") && has(3309) {
			for id := int32(3317); id <= 3322; id++ {
				if !has(id) {
					return r
				}
			}
			r.step(4, "14", -3309, -3317, -3318, -3319, -3320, -3321, -3322, 3323)
			r.spawn = 27101
		}
	case 4:
		if e.npc == 27101 && e.activeZeruel && e.attack && !e.kill {
			r.stage = 5
		}
	case 5:
		if act(30630, "16") && has(3323) {
			r.step(6, "16", -3323, 3324, 3325, 3326)
		}
	case 6:
		switch {
		case act(30110, "08") && has(3326):
			r.step(6, "08", -3326, 3331, 3332)
		case act(30417, "03") && has(3325):
			r.step(6, "03", -3325, 3327)
		case act(30188, "") && has(3327):
			r.step(6, "01", -3327, 3328)
		case e.kill && !e.attack && (e.npc == 20601 || e.npc == 20602) && has(3328) && b[3329] < 20 && e.roll >= 0 && e.roll < 5:
			r.delta[3329] = 1
		case act(30188, "") && has(3328) && b[3329] == 20:
			r.step(6, "03", -3328, 3330)
			r.delta[3329] = -20
		case act(30417, "") && has(3330):
			r.step(6, "05", -3330, 3029)
		}
		if b[3029]+r.delta[3029] > 0 && b[3332]+r.delta[3332] > 0 {
			r.stage = 7
		}
	case 7, 8:
		if stage == 7 && act(30630, "") {
			r.step(8, "18")
		}
		if act(30633, "02") {
			r.step(9, "02", 3335)
			r.spawn = 27101
		}
	case 9:
		if e.npc == 27101 && e.activeZeruel && e.kill && !e.attack && e.bindingHit && has(3335) && has(3332) {
			r.step(10, "", -3335, -3332, 3333, 3334)
		}
	case 10:
		if act(30630, "22") && !has(3307) && has(3331) && has(3324) && has(3333) && has(3029) && has(3334) {
			r.step(-1, "22", -3331, -3324, -3333, -3029, -3334, 3307)
			r.xp, r.sp = 139796, 40000
		}
	}
	return r
}

// Keep the journal row at zero. It records that the one-time diamond
// award has already been claimed, including across restart and relog.
type abandonAdvanced int32

func (q abandonAdvanced) resolve(stage, _, _ int32, _ bool, bag map[int32]int32) trialResult {
	r := trialResult{stage: 0, delta: map[int32]int32{}}
	if stage <= 0 {
		r.stage = stage
		return r
	}
	for id, count := range bag {
		if q == 229 && (id == 3029 || id >= 3308 && id <= 3335) || q == 214 && id >= 2675 && id <= 2720 && id != 2712 {
			r.delta[id] = -count
		}
	}
	return r
}

type advancedEvent interface {
	resolve(stage, class, level int32, paid bool, b map[int32]int32) trialResult
}

func (s *play) applyWitch(e witchEvent) (trialResult, error) { return s.applyAdvanced(229, e) }

func (s *play) applyAdvanced(quest int32, e advancedEvent) (trialResult, error) {
	var result trialResult
	var gain storage.AwardInterludeRow
	id := s.selected.ObjectID
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		c, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		if c.ClassID != s.selected.ClassID {
			return errRefused
		}
		rows, err := q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		var prev int32
		paid := false
		for _, row := range rows {
			if row.QuestID == quest {
				prev = row.Stage
			}
			if quest == 229 && row.QuestID >= 222 && row.QuestID <= 233 || quest == 214 && row.QuestID >= 211 && row.QuestID <= 216 {
				paid = true
			}
		}
		if prev < 0 || prev != s.journal[quest] {
			return errRefused
		}
		inv, err := q.ListInterludeItems(ctx, s.user)
		if err != nil {
			return err
		}
		bag := map[int32]int32{}
		items := map[int32]storage.InterludeItem{}
		for _, x := range inv {
			relevant := x.ItemID == 7562 || quest == 214 && x.ItemID >= 2674 && x.ItemID <= 2720 && x.ItemID != 2712 || quest == 229 && (x.ItemID == 3029 || x.ItemID >= 3307 && x.ItemID <= 3335)
			if x.CharacterID != id || !relevant {
				continue
			}
			if bag[x.ItemID] != 0 {
				return errRefused
			}
			bag[x.ItemID] = x.Quantity
			items[x.ItemID] = x
		}
		result = e.resolve(prev, c.ClassID, s.game.classes[c.ClassID].atXP(c.Xp).level, paid, bag)
		if result.stage == prev && len(result.delta) == 0 {
			return errRefused
		}
		var n int64
		if prev == 0 {
			n, err = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: quest})
		} else {
			n, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: quest, PreviousStage: prev, NextStage: result.stage})
		}
		if err != nil {
			return err
		}
		if n != 1 {
			return errRefused
		}
		if sword := items[3029]; result.delta[3029] < 0 && sword.EquippedSlot == 7 {
			n, err = q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: 7})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
			sword.EquippedSlot = -1
			items[3029] = sword
		}
		if err = s.dutyWrite(ctx, q, items, result.delta); err != nil {
			return err
		}
		if result.stage < 0 {
			gain, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{OwnerName: s.user, ObjectID: id, GainXp: result.xp, GainSp: result.sp})
		}
		return err
	})
	if err != nil {
		return trialResult{}, err
	}
	s.journal[quest] = result.stage
	if result.stage < 0 {
		s.actor.publishAward(gain)
		s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
	}
	return result, nil
}
