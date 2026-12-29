package interlude

import (
	"context"
	"errors"
	"time"

	q "l2solo/internal/interlude/quest212"
	"l2solo/internal/storage"
)

// All items registered for cleanup by Q00212. The shared diamonds and the
// permanent proof are deliberately outside this set.
func dutyTemporary(id int32) bool {
	return id >= q.LetterOfDustin && id <= q.LetterOfWindawood || id == q.OldSword
}

func dutyStage(v q.Opening) int32 {
	if v.Completed {
		return -1
	}
	return int32(v.Stage)
}

// The quest row survives abandonment at stage zero. Its existence records
// the level-35 diamond grant, even when the diamonds have since been spent.
func dutySnapshot(stage int32, started bool, items map[int32]storage.InterludeItem) (q.Opening, error) {
	if stage < -1 || stage > 18 {
		return q.Opening{}, errRefused
	}
	v := q.Opening{SecondClassChange35: started, Completed: stage == -1}
	if stage > 0 {
		v.Stage = q.Stage(stage)
	}
	want := map[int32]int32{}
	switch v.Stage {
	case q.HuntHerod, q.ReturnToAron:
		want[q.OldSword] = 1
		if v.Stage == q.ReturnToAron {
			want[q.Tear] = 1
		}
	case q.CollectReport:
		v.Fragments = int(items[q.ReportPiece].Quantity)
		if v.Fragments >= 10 {
			return v, errRefused
		}
		want[q.ReportPiece] = int32(v.Fragments)
	case q.ShowReport, q.SeekTalianus, q.SpeakToTalianus:
		want[q.FullReport] = 1
		if v.Stage != q.ShowReport {
			want[q.MirrorOfOrpic] = 1
		}
	case q.ReturnToKiel:
		want[q.TearOfConfession] = 1
	case q.CollectArticles, q.ReturnToSilvershadow:
		v.Articles = int(items[q.MilitasArticle].Quantity)
		if (v.Stage == q.CollectArticles && v.Articles >= 20) || (v.Stage == q.ReturnToSilvershadow && v.Articles != 20) {
			return v, errRefused
		}
		want[q.MilitasArticle] = int32(v.Articles)
	case q.MeetDustin:
		want[q.TearOfLoyalty] = 1
	case q.CollectRemains, q.BringRemains:
		v.Remains = q.Remains{Skull: items[q.AthebaldtSkull].Quantity == 1, Ribs: items[q.AthebaldtRibs].Quantity == 1, Shin: items[q.AthebaldtShin].Quantity == 1}
		r := v.Remains
		if r.Ribs && !r.Skull || r.Shin && !r.Ribs || (v.Stage == q.BringRemains) != r.Shin {
			return v, errRefused
		}
		if r.Skull {
			want[q.AthebaldtSkull] = 1
		}
		if r.Ribs {
			want[q.AthebaldtRibs] = 1
		}
		if r.Shin {
			want[q.AthebaldtShin] = 1
		}
	case q.DeliverUrn:
		want[q.SaintsAshesUrn] = 1
	case q.ReturnToDustin:
		want[q.LetterOfWindawood] = 1
	case q.ReturnToHannavalt:
		want[q.LetterOfDustin] = 1
	}
	for id, n := range want {
		if items[id].Quantity != n {
			return v, errRefused
		}
	}
	for id, x := range items {
		if dutyTemporary(id) && want[id] != x.Quantity || x.EquippedSlot != -1 && (id != q.OldSword || x.EquippedSlot != 7) {
			return v, errRefused
		}
	}
	return v, nil
}

type dutyEvent struct {
	npc           int32
	current, next string
	kill, abort   bool
	roll          int32
}

func (e dutyEvent) apply(v q.Opening, class, level, hand int32) (q.Opening, q.Outcome) {
	switch {
	case e.abort:
		if v.Stage == q.Created {
			return v, q.Outcome{}
		}
		return q.Opening{SecondClassChange35: v.SecondClassChange35}, q.Outcome{}
	case e.kill:
		return v.Kill(e.npc, hand, e.roll)
	case e.npc == q.Hannavalt && e.current == "30109-03.htm" && e.next == "30109-04.htm":
		return v.Accept(e.npc, class, level)
	case e.next != "":
		return v.DustinChoice(e.npc, e.current, e.next)
	case e.npc == q.Hannavalt && v.Stage != q.ReturnToHannavalt && !v.Completed:
		return v, q.Outcome{Page: v.Offer(class, level)}
	default:
		return v.Talk(e.npc, level)
	}
}

func dutyChanges(o q.Outcome) map[int32]int32 {
	return map[int32]int32{
		q.OldSword:          int32(o.Swords),
		q.Tear:              int32(o.Tears),
		q.ReportPiece:       int32(o.Fragments),
		q.FullReport:        int32(o.Reports),
		q.MirrorOfOrpic:     int32(o.Mirrors),
		q.TearOfConfession:  int32(o.Confessions),
		q.MilitasArticle:    int32(o.Articles),
		q.TearOfLoyalty:     int32(o.LoyaltyTears),
		q.AthebaldtSkull:    int32(o.Skulls),
		q.AthebaldtRibs:     int32(o.Ribs),
		q.AthebaldtShin:     int32(o.Shins),
		q.SaintsAshesUrn:    int32(o.Urns),
		q.LetterOfWindawood: int32(o.WindawoodLetters),
		q.LetterOfDustin:    int32(o.DustinLetters),
		q.Diamond:           int32(o.Diamonds),
		q.MarkOfDuty:        int32(o.MarkCount),
	}
}

func (s *play) dutyWrite(ctx context.Context, db *storage.Queries, items map[int32]storage.InterludeItem, changes map[int32]int32) error {
	for id, count := range changes {
		if count == 0 {
			continue
		}
		x := items[id]
		if count > 0 {
			if x.Quantity == 0 {
				_, err := db.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, TemplateID: id, Amount: count})
				if err != nil {
					return err
				}
			} else {
				if !s.game.defs[id].stackable || id == q.MarkOfDuty {
					return errRefused
				}
				_, err := db.AddInterludeStack(ctx, storage.AddInterludeStackParams{CharacterID: x.CharacterID, OwnerName: s.user, ObjectID: x.ObjectID, ItemID: id, Amount: count})
				if err != nil {
					return err
				}
			}
			continue
		}
		if x.EquippedSlot == 7 && x.ItemID == q.OldSword {
			n, err := db.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: x.CharacterID, EquippedSlot: 7})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
			x.EquippedSlot = -1
		}
		if err := s.spend(ctx, db, &held{InterludeItem: x}, -count); err != nil {
			return err
		}
	}
	return nil
}

func (s *play) resumeDuty(ctx context.Context) error {
	s.duty = nil
	s.journal[212] = 0
	s.journal[217], s.journal[226] = 0, 0
	if s.game.duty == nil || !s.game.report.DutyQuest {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := s.game.q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID})
	if err != nil {
		return err
	}
	var stage int32
	var started bool
	for _, row := range rows {
		if s.game.report.PaladinTrials && (row.QuestID == 217 || row.QuestID == 226) {
			s.journal[row.QuestID] = trialCond(row.Stage)
		}
		if s.game.advanced != nil && (row.QuestID == 214 || row.QuestID == 229) {
			if row.Stage < -1 || row.Stage > 31 || row.QuestID == 229 && row.Stage > 10 {
				return errors.New("invalid advanced trial stage")
			}
			s.journal[row.QuestID] = row.Stage
		}
		if row.QuestID == 214 {
			started = true
		}
		if row.QuestID == 212 {
			stage, started = row.Stage, true
		}
	}
	items := map[int32]storage.InterludeItem{}
	for _, x := range s.bag() {
		if dutyTemporary(x.ItemID) {
			if _, exists := items[x.ItemID]; exists {
				return errors.New("duplicate quest 212 item")
			}
			items[x.ItemID] = x.InterludeItem
		}
	}
	v, err := dutySnapshot(stage, started, items)
	if err != nil {
		return errors.New("inconsistent quest 212 inventory")
	}
	s.journal[212] = stage
	s.duty = newDutyRoute(s, v)
	return nil
}

// Lock the character first. Reconstruct the step from the locked inventory
// before applying the server event. A stale session cannot pay out twice.
func (s *play) commitDuty(e dutyEvent, expected q.Opening, output q.Outcome) error {
	r := s.duty
	id := s.selected.ObjectID
	var progress storage.AwardInterludeRow
	err := s.exchange(func(ctx context.Context, db *storage.Queries) error {
		c, err := db.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		if c.ClassID != s.selected.ClassID || c.ClassID != 4 && c.ClassID != 19 && c.ClassID != 32 {
			return errRefused
		}
		rows, err := db.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		var prev int32
		var started bool
		for _, row := range rows {
			if row.QuestID == 214 {
				started = true
			}
			if row.QuestID == 212 {
				prev, started = row.Stage, true
			}
		}
		locked, err := db.LockDutyItems(ctx, id)
		if err != nil {
			return err
		}
		items := map[int32]storage.InterludeItem{}
		for _, x := range locked {
			if _, ok := items[x.ItemID]; ok {
				return errRefused
			}
			items[x.ItemID] = x
		}
		saved, err := dutySnapshot(prev, started, items)
		if err != nil || saved != r.state {
			return errRefused
		}
		var hand int32
		if items[q.OldSword].EquippedSlot == 7 {
			hand = q.OldSword
		}
		next, o := e.apply(saved, c.ClassID, s.game.classes[c.ClassID].atXP(c.Xp).level, hand)
		if next != expected || o != output || next == saved {
			return errRefused
		}
		var changed int64
		if prev == 0 {
			changed, err = db.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: 212})
		} else {
			changed, err = db.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: 212, PreviousStage: prev, NextStage: dutyStage(next)})
		}
		if err != nil {
			return err
		}
		if changed != 1 {
			return errRefused
		}
		changes := dutyChanges(o)
		if e.abort {
			for item, x := range items {
				if dutyTemporary(item) {
					changes[item] = -x.Quantity
				}
			}
		}
		if err = s.dutyWrite(ctx, db, items, changes); err != nil {
			return err
		}
		if o.MarkCount == 1 {
			progress, err = db.GrantExperience(s.questContext(ctx), storage.AwardInterludeParams{OwnerName: s.user, ObjectID: id, GainXp: o.BaseXP, GainSp: o.BaseSP})
		}
		return err
	})
	if err != nil {
		return err
	}
	r.state = expected
	s.journal[212] = dutyStage(expected)
	if expected.Completed {
		s.actor.publishAward(progress)
		s.selected.Xp, s.selected.Sp = progress.Xp, progress.Sp
	}
	return nil
}
