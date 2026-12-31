// Living Worlds CT0 Q00001_LettersOfLove and Q00002_WhatWomenWant.
// Pages and player choices are the script's original HTML. See NOTICE.
package interlude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"l2solo/internal/storage"
)

const letters = "Q00001_LettersOfLove"
const women = "Q00002_WhatWomenWant"

type stories map[string]string
type journal [632]int32

func (p *gamePack) loadStories(root string) error {
	dir := filepath.Join(root, "data", "scripts", "quests")
	if _, err := os.Stat(filepath.Join(dir, letters)); os.IsNotExist(err) {
		return nil
	}
	p.stories = stories{}
	for _, name := range []string{"noquest", "alreadycompleted"} {
		b, e := os.ReadFile(filepath.Join(root, "data", "html", name+".htm"))
		if e != nil {
			return e
		}
		p.stories[name] = string(b)
	}
	for _, v := range []struct {
		name             string
		npc, first, last int
	}{{letters, 30048, 1, 10}, {letters, 30006, 1, 3}, {letters, 30033, 1, 2}, {women, 30223, 0, 11}, {women, 30146, 1, 2}, {women, 30150, 1, 2}, {women, 30157, 1, 3}} {
		for i := v.first; i <= v.last; i++ {
			key := fmt.Sprintf("%d-%02d", v.npc, i)
			b, e := os.ReadFile(filepath.Join(dir, v.name, key+".htm"))
			if e != nil {
				return e
			}
			p.stories[key] = string(b)
		}
	}
	for _, id := range []int32{687, 688, 1079, 1080, 906, 1092, 1093, 1094, 689, 693, 113} {
		d, e := p.readItem(root, id)
		if e != nil {
			return e
		}
		p.defs[id] = d
	}
	if err := p.loadSeal(root, dir); err != nil {
		return err
	}
	if err := p.loadMinersFavor(root, dir); err != nil {
		return err
	}
	if err := p.loadTravelQuests(root, dir); err != nil {
		return err
	}
	return p.loadPaagrio(root, dir)
}

func (s *play) resumeStories(ctx context.Context) error {
	if s.game.stories == nil && s.game.dwarves == nil && len(s.game.darkRepeat) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if s.game.dwarves != nil && s.game.dwarves.destiny {
		slots, e := s.game.q.ClassSlots(ctx, s.selected.ObjectID)
		if e != nil {
			return e
		}
		for _, slot := range slots {
			if slot.Slot == 0 {
				s.baseClass = slot.ClassID
			}
			if slot.Active {
				s.activeSlot = slot.Slot
			}
		}
	}
	rows, e := s.game.q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID})
	if e != nil {
		return e
	}
	for _, r := range rows {
		if s.game.darkPages[r.QuestID] != nil {
			if r.Stage < -1 || r.Stage > darkVillage[r.QuestID].last {
				return fmt.Errorf("invalid dark quest %d stage %d", r.QuestID, r.Stage)
			}
			s.journal[r.QuestID] = r.Stage
			s.actor.darkRun(r.QuestID, r.Stage)
			continue
		}
		if q := s.game.darkRepeat[r.QuestID]; q != nil {
			if !q.valid(r.Stage) {
				return fmt.Errorf("invalid dark quest %d stage %d", q.id, r.Stage)
			}
			s.journal[q.id] = r.Stage
		}
		if s.game.hunts[r.QuestID] != nil {
			if r.Stage < 0 || r.Stage > 2 {
				return fmt.Errorf("invalid hunt quest %d stage %d", r.QuestID, r.Stage)
			}
			s.journal[r.QuestID] = r.Stage
		}
		if r.QuestID == 426 && s.game.report.QuestForFishingShot {
			if r.Stage < 0 || r.Stage > 1 {
				return fmt.Errorf("invalid fishing shot stage %d", r.Stage)
			}
			s.journal[426] = r.Stage
		}
		if r.QuestID == 422 && s.game.repent != nil {
			if r.Stage < 0 || r.Stage == 1 || r.Stage > 16 {
				return fmt.Errorf("invalid repent stage %d", r.Stage)
			}
			s.journal[422] = r.Stage
		}
		if r.QuestID == 421 && s.game.report.BigAdventure {
			if r.Stage != 0 && adventureCondition(r.Stage) == 0 {
				return fmt.Errorf("invalid adventure stage %d", r.Stage)
			}
			s.journal[421] = r.Stage
		}
		if s.game.dwarves != nil {
			for _, q := range dwarfQuests {
				if r.QuestID == q.id {
					if s.game.dwarves.pages[q.id] == nil {
						continue
					}
					if (q.id == 609 || q.id == 615) && r.Stage == 102 {
						s.wisdomAlert = q.id
					}
					if q.id == 100 {
						s.sagaAlly = r.Stage == 1701
					}
					if q.id == 231 {
						s.maestroAccepted = r.Stage == 101
					}
					stage := dwarfCond(q.id, r.Stage)
					if stage < -1 || stage > map[int32]int32{501: 4, 503: 13, 11: 2, 12: 2, 13: 1, 14: 1, 15: 2, 16: 6, 17: 5, 18: 2, 19: 1, 20: 2, 21: 7, 22: 16, 23: 10, 24: 11, 25: 18, 27: 2, 28: 2, 29: 2, 30: 2, 31: 7, 32: 8, 33: 5, 34: 6, 35: 4, 36: 3, 37: 7, 38: 7, 39: 5, 42: 5, 43: 5, 44: 5, 45: 6, 46: 6, 47: 6, 48: 6, 49: 6, 50: 2, 51: 2, 52: 2, 53: 2, 101: 5, 102: 6, 103: 8, 104: 3, 105: 4, 106: 4, 108: 12, 107: 7, 109: 3, 110: 1, 111: 12, 115: 12, 116: 2, 117: 10, 118: 8, 112: 1, 113: 1, 114: 27, 119: 2, 120: 25, 121: 1, 619: 1, 620: 2, 348: 24, 234: 10, 235: 8, 241: 21, 242: 11, 246: 6, 247: 2, 373: 1, 216: 6, 221: 9, 225: 19, 231: 2, 99: 20, 100: 20, 605: 2, 611: 2, 609: 3, 615: 3, 624: 2, 631: 2}[q.id] {
						return fmt.Errorf("invalid dwarf stage %d/%d", q.id, stage)
					}
					s.journal[q.id] = stage
					if q.id == 631 {
						s.publishMeatQuest()
					}
					s.rememberDestiny(q.id, r.Stage)
					if q.id == 619 || q.id == 117 || q.id == 118 || q.id == 103 || q.id == 111 || q.id == 38 || q.id == 39 || q.id == 32 || q.id >= 34 && q.id <= 36 || q.id >= 50 && q.id <= 53 {
						if q.id == 118 {
							stage = r.Stage
						} // Keep the armor choice private to the saved stage.
						s.actor.rememberCollection(q.id, stage)
					}
				}
			}
		}
		if r.QuestID == 420 && s.game.wing != nil {
			if r.Stage < 0 || r.Stage > wingBrokenAtCronos {
				return fmt.Errorf("invalid little wing stage %d", r.Stage)
			}
			s.journal[420] = r.Stage
		}
		if r.QuestID == 419 && s.game.wolf != nil {
			if !validWolfStage(r.Stage) {
				return fmt.Errorf("invalid wolf stage %d", r.Stage)
			}
			s.journal[419] = r.Stage
		}
		if s.game.hasFighterPath(r.QuestID) {
			if r.Stage < 0 || r.Stage > pathLimit(r.QuestID) {
				return fmt.Errorf("invalid quest %d stage %d", r.QuestID, r.Stage)
			}
			s.journal[r.QuestID] = r.Stage
			if r.QuestID == 416 || r.QuestID == 417 {
				s.pathCounters[r.QuestID-416] = r.PathCounter
			}
		}
		if r.QuestID == 405 && s.game.clericPages != nil {
			if r.Stage < 0 || r.Stage > 6 {
				return fmt.Errorf("invalid quest 405 stage %d", r.Stage)
			}
			s.journal[405] = r.Stage
		}
		if r.QuestID == 404 && s.game.wizardPages != nil {
			if r.Stage < 0 || r.Stage > 13 {
				return fmt.Errorf("invalid quest 404 stage %d", r.Stage)
			}
			s.journal[404] = r.Stage
		}
		if r.QuestID == 3 && s.game.stories["30141-00.htm"] != "" {
			if r.Stage < -1 || r.Stage > 2 {
				return fmt.Errorf("invalid quest 3 stage %d", r.Stage)
			}
			s.journal[3] = r.Stage
			if r.Stage == 1 {
				s.actor.seal.Store(&sealRun{})
			}
		}
		if r.QuestID >= 6 && r.QuestID <= 10 {
			q := travelQuests[r.QuestID-6]
			if s.game.stories[q.entry()] != "" {
				if r.Stage < -1 || r.Stage > q.lastStage() {
					return fmt.Errorf("invalid quest %d stage %d", r.QuestID, r.Stage)
				}
				s.journal[r.QuestID] = r.Stage
			}
		}
		if r.QuestID == 5 && s.game.stories["30554-01"] != "" {
			if r.Stage < -1 || r.Stage > 2 {
				return fmt.Errorf("invalid quest 5 stage %d", r.Stage)
			}
			s.journal[5] = r.Stage
		}
		if r.QuestID == 1 || r.QuestID == 2 || r.QuestID == 4 && s.game.stories["30578-00"] != "" {
			s.journal[r.QuestID] = r.Stage
		}
	}
	return nil
}
func (j journal) list() packet {
	msg := packet{0x80, 0, 0}
	for id, cond := range j {
		if cond > 0 {
			if id == 421 {
				cond = adventureCondition(cond)
			}
			if id == 420 {
				cond = wingCondition(cond)
			}
			if id == 419 {
				cond = 1
			}
			msg[1]++
			msg = msg.ints(int32(id), cond)
		}
	}
	return msg
}

type storyStep struct {
	page                     string
	next, take, give, amount int32
}

func storyPage(page string) storyStep { return storyStep{page: page} }
func storyTalk(id, npc, stage, level, race int32, event string) storyStep {
	if stage == -1 {
		return storyPage("alreadycompleted")
	}
	if id == 1 {
		switch npc {
		case 30048:
			switch stage {
			case 0:
				if level < 2 {
					return storyPage("30048-01")
				}
				switch event {
				case "":
					return storyPage("30048-02")
				case "30048-03", "30048-04", "30048-05":
					return storyPage(event)
				case "30048-06":
					return storyStep{event, 1, 0, 687, 1}
				}
			case 1:
				return storyPage("30048-07")
			case 2:
				return storyStep{"30048-08", 3, 688, 1079, 1}
			case 3:
				return storyPage("30048-09")
			case 4:
				return storyStep{"30048-10", -1, 1080, 906, 1}
			}
		case 30006:
			if stage == 1 {
				return storyStep{"30006-01", 2, 687, 688, 1}
			}
			if stage == 2 {
				return storyPage("30006-02")
			}
			if stage > 2 {
				return storyPage("30006-03")
			}
		case 30033:
			if stage == 3 {
				return storyStep{"30033-01", 4, 1079, 1080, 1}
			}
			if stage == 4 {
				return storyPage("30033-02")
			}
		}
	}
	if id == 2 {
		switch npc {
		case 30223:
			switch stage {
			case 0:
				if race != 0 && race != 1 {
					return storyPage("30223-00")
				}
				if level < 2 {
					return storyPage("30223-01")
				}
				switch event {
				case "":
					return storyPage("30223-02")
				case "30223-03":
					return storyPage(event)
				case "30223-04":
					return storyStep{event, 1, 0, 1092, 1}
				}
			case 1:
				return storyPage("30223-05")
			case 2:
				return storyPage("30223-06")
			case 3:
				switch event {
				case "":
					return storyPage("30223-07")
				case "30223-08":
					return storyStep{event, 4, 1094, 689, 1}
				case "30223-09":
					return storyStep{event, -1, 1094, 57, 450}
				}
			case 4:
				return storyPage("30223-11")
			case 5:
				return storyStep{"30223-10", -1, 693, 113, 1}
			}
		case 30146:
			if stage == 1 {
				return storyStep{"30146-01", 2, 1092, 1093, 1}
			}
			if stage > 1 {
				return storyPage("30146-02")
			}
		case 30150:
			if stage == 2 {
				return storyStep{"30150-01", 3, 1093, 1094, 1}
			}
			if stage > 2 {
				return storyPage("30150-02")
			}
		case 30157:
			if stage > 0 && stage < 4 {
				return storyPage("30157-01")
			}
			if stage == 4 {
				return storyStep{"30157-02", 5, 689, 693, 1}
			}
			if stage == 5 {
				return storyPage("30157-03")
			}
		}
	}
	return storyPage("noquest")
}

// A shared Script button must not silently collect a gift or hand over
// a delivery when the player is choosing between two quests.
func (s *play) collectionChoice(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil || !s.ownsCharacter() {
		return false, nil
	}
	var collection, path string
	switch {
	case n.data.ID == 30585 && s.journal[4] > 0 && s.game.report.ShamanScavenger && s.selected.ClassID == 49 && (s.journal[416] > 0 || s.base().level >= 19):
		collection, path = paagrio, shamanName
	case n.data.ID == 30587 && s.journal[4] > 0 && s.game.report.OrcPaths && s.selected.ClassID == 44 && (s.journal[415] > 0 || s.base().level >= 19):
		collection, path = paagrio, monkName
	case n.data.ID == 30517 && s.journal[5] > 0 && s.game.report.ShamanScavenger && s.selected.ClassID == 53 && s.journal[417] > 0 && (s.count(1648) > 0 || s.count(1651) > 0):
		collection, path = minersFavor, scavengerName
	default:
		return false, nil
	}
	if cmd != "Script" && scriptSelection(cmd, s.target) != collection {
		return false, nil
	}
	if n.id != s.target || n != s.pageSource || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	if cmd == "Script" {
		menu := fmt.Sprintf(`<html><body><a action="bypass npc_%d_Script %s">%s</a><br><a action="bypass npc_%d_Script %s">%s</a></body></html>`, n.id, collection, collection, n.id, path, path)
		return true, s.showPage(n, menu)
	}
	t := s.base()
	if collection == minersFavor {
		if s.game.stories["30554-01"] == "" {
			return true, s.send(packet{37})
		}
		return true, s.applyStoryStep(n, 5, s.minersTalk(n.data.ID, t.level, ""))
	}
	if s.game.stories["30578-00"] == "" {
		return true, s.send(packet{37})
	}
	return true, s.applyStoryStep(n, 4, s.paagrioTalk(n.data.ID, t.level, t.race, ""))
}

func (s *play) activeCollection() bool {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || !s.ownsCharacter() {
		return false
	}
	switch n.data.ID {
	case 30517:
		return s.journal[5] > 0 && (s.count(boomPowder) == 0 || s.journal[221] <= 0 && s.journal[417] <= 0)
	case 30585:
		return s.journal[4] > 0 && (s.count(1542) == 0 || s.journal[416] <= 0 && s.base().level < 19)
	case 30587:
		return s.journal[4] > 0 && (s.count(1546) == 0 || s.journal[415] <= 0 && s.base().level < 19)
	}
	return false
}

func (s *play) storyAction(cmd string) error {
	n := s.serviceNPC()
	if n == nil || n.data == nil {
		return s.send(packet{37})
	}
	// Only after the specific Script handlers have declined the request.
	empty := func() error {
		if cmd == "Script" && (n.data.Type == "Guard" || n.data.Type == "Warehouse") && n.id == s.target && n == s.pageSource && s.ownsCharacter() && hasBypass(s.page, cmd) {
			if n.data.ID == 30355 {
				return s.showPage(n, roselynNoQuest)
			}
			return s.showPage(n, darkGuardNoQuest)
		}
		return s.send(packet{37})
	}
	if s.game.stories == nil {
		return empty()
	}
	switch n.data.ID {
	case 31361, 30129, 30131, 30404:
		// ScriptLink excludes scripts with negative IDs (including Q00999).
		// After normal quest routing, show the standard empty quest window.
		if cmd == "Script" && n.id == s.target && n == s.pageSource && s.ownsCharacter() && hasBypass(s.page, cmd) {
			return s.showPage(n, s.game.stories["noquest"])
		}
		return s.send(packet{37})
	}
	if !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	var id int32
	var name string
	switch n.data.ID {
	case nakusin, 30566, 30585, 30562, 30560, 30559, 30587:
		if s.game.stories["30578-00"] == "" {
			return empty()
		}
		id, name = 4, paagrio
	case talloth:
		if s.game.stories["30141-00.htm"] == "" {
			return empty()
		}
		id = 3
	case bolter, brunon, 30517, 30518, 30520:
		if s.game.stories["30554-01"] == "" {
			return empty()
		}
		id, name = 5, minersFavor
	case 30048, 30006, 30033:
		id, name = 1, letters
	case 30223, 30146, 30150, 30157:
		id, name = 2, women
	default:
		return empty()
	}
	if id >= 3 {
		if !s.ownsCharacter() || n != s.pageSource || !hasBypass(s.page, cmd) {
			return s.send(packet{37})
		}
	} else if !strings.Contains(s.page, `"bypass `+cmd+`"`) {
		return s.send(packet{37})
	}
	event := ""
	if id != 3 && cmd != "Script" {
		var ok bool
		event, ok = strings.CutPrefix(cmd, "Script "+name+" ")
		if !ok || !strings.HasSuffix(event, ".htm") {
			return s.send(packet{37})
		}
		event = strings.TrimSuffix(event, ".htm")
	}
	t := s.base()
	var step storyStep
	switch id {
	case 3:
		step = sealTalk(s.journal[3], t.level, t.race, cmd)
	case 4:
		step = s.paagrioTalk(n.data.ID, t.level, t.race, event)
	case 5:
		step = s.minersTalk(n.data.ID, t.level, event)
	default:
		step = storyTalk(id, n.data.ID, s.journal[id], t.level, t.race, event)
	}
	return s.applyStoryStep(n, id, step)
}

func (s *play) applyStoryStep(n *npc, id int32, step storyStep) error {
	if step.next != 0 {
		starting := s.journal[id] == 0
		if err := s.advanceStory(id, step); err != nil {
			return s.exchangeResult(err)
		}
		sound := "middle"
		switch step.next {
		case 1:
			sound = "accept"
			if (id == 4 || id == 5) && !starting {
				sound = "itemget"
			}
		case -1:
			sound = "finish"
		}
		if err := s.send(s.journal.list(), s.bag().list(0), s.info(), packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24)); err != nil {
			return err
		}
	}
	return s.showPage(n, s.game.stories[step.page])
}

func (s *play) advanceStory(id int32, v storyStep) error {
	prev := s.journal[id]
	c := s.selected
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		var count int64
		var e error
		if prev == 0 && v.next == 1 {
			count, e = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: c.ObjectID, QuestID: id})
		} else {
			count, e = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: c.ObjectID, QuestID: id, PreviousStage: prev, NextStage: v.next})
		}
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		if id == 3 {
			if err := s.checkSeal(ctx, q, v.next); err != nil {
				return err
			}
		}
		if id == 4 || id == 5 {
			if err := s.checkCollectionBag(ctx, q, id, v.next); err != nil {
				return err
			}
			if id == 5 && prev == 0 {
				if err := s.give(ctx, q, bolterSocks, 1); err != nil {
					return err
				}
			}
		}
		if (id >= 6 && id <= 8 || id == 10) && v.next == 0 {
			// Cancellation must work even when the registered letter is missing.
			letter := travelQuests[id-6].letter
			rows, err := q.ListInterludeItems(ctx, s.user)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.CharacterID == c.ObjectID && row.ItemID == letter {
					if err := s.spend(ctx, q, &held{InterludeItem: row}, row.Quantity); err != nil {
						return err
					}
				}
			}
		}
		if (id == 7 || id == 8 || id == 10) && v.next == 3 {
			// Java takeItems succeeds with an empty inventory. Read after the
			// conditional stage update so stale session inventory cannot decide.
			if prev != 2 || v.take != travelQuests[id-6].letter {
				return errRefused
			}
			rows, err := q.ListInterludeItems(ctx, s.user)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.CharacterID == c.ObjectID && row.ItemID == v.take {
					return s.spend(ctx, q, &held{InterludeItem: row}, 1)
				}
			}
			return nil
		}
		if v.take != 0 {
			if e = s.spend(ctx, q, s.findItem(v.take), 1); e != nil {
				return e
			}
		}
		if id >= 6 && id <= 10 && v.next == -1 {
			first := int32(travelerMark)
			if id == 10 {
				first = giranScroll
			}
			if err := s.give(ctx, q, first, 1); err != nil {
				return err
			}
		}
		if v.give != 0 {
			return s.give(ctx, q, v.give, v.amount)
		}
		return nil
	})
	if err == nil {
		s.journal[id] = v.next
		if id == 3 {
			if v.next == 1 {
				s.actor.seal.Store(&sealRun{})
			} else {
				s.actor.seal.Store(nil)
			}
		}
	}
	return err
}
func (s *play) abortStory(b []byte) error {
	if len(b) != 5 {
		return errPacket
	}
	id := int32(le.Uint32(b[1:]))
	if (s.game.darkPages[id] != nil || s.game.dwarves != nil && (darkVillage[id].start == 0 || s.game.dwarves.pages[id] != nil)) && s.ownsCharacter() && dwarfClass(id, s.selected.ClassID) && s.journal[id] > 0 {
		s.page = ""
		err := s.runDwarf(&dwarfStep{q: id, action: "abort"})
		if id == 22 && s.forestActive && s.journal[id] == 0 {
			s.leaveForest()
		}
		if err == errRefused {
			return s.send(packet{37})
		}
		return err
	}
	if s.career != nil && s.game.careers.scripts[int(id)] != "" {
		return s.abandonCareer(int(id))
	}
	if (id == 214 || id == 229) && s.game.advanced != nil && s.duty.owns(s) && s.health > 0 && s.journal[id] > 0 {
		s.page = ""
		_, err := s.applyAdvanced(id, abandonAdvanced(id))
		return s.advancedUpdate(err)
	}
	if (id == 217 || id == 226) && s.game.report.PaladinTrials && s.duty.owns(s) && s.health > 0 && s.journal[id] > 0 {
		s.page = ""
		s.duty.source = nil
		_, err := s.runTrial(trialEvent{quest: id, abort: true})
		if err == errRefused {
			return s.send(packet{37})
		}
		return err
	}
	if id == 212 && s.duty != nil {
		return s.abandonDuty()
	}
	if q := s.game.darkRepeat[id]; q != nil && s.journal[id] > 0 {
		_, err := s.darkRepeatChange(q, "abort", 0, 0)
		if err != nil {
			return s.exchangeResult(err)
		}
		return nil
	}
	if q := s.game.hunts[id]; q != nil && s.journal[id] > 0 {
		return s.changeHunt(q, huntCancel)
	}
	if id == 426 && s.game.report.QuestForFishingShot && s.journal[426] == 1 {
		return s.updateFluid(0, 0)
	}
	if id == 422 && s.game.repent != nil {
		return s.runRepent(nil, pathAbort)
	}
	if id == 421 && s.game.report.BigAdventure {
		return s.runAdventure(nil, pathAbort)
	}
	if id == 420 && s.game.wing != nil {
		return s.runWing(nil, wingEvent{action: pathAbort})
	}
	if id == 419 && s.game.wolf != nil {
		return s.wolfEvent(nil, wolfEvent{action: pathAbort})
	}
	if s.game.hasFighterPath(id) {
		return s.fighterEvent(id, pathEvent{cmd: pathAbort}, nil)
	}
	if id == 405 && s.game.clericPages != nil {
		return s.clericEvent(0, clericAbort, nil)
	}
	if id == 404 && s.game.wizardPages != nil {
		return s.abandonWizard()
	}
	if id == 402 && s.knight != nil && s.journal[402] > 0 {
		return s.abandonKnight()
	}
	if id < 1 || id > 10 || s.journal[id] <= 0 || id >= 3 && !s.ownsCharacter() {
		return s.send(packet{37})
	}
	items := [][]int32{nil, {0, 687, 688, 1079, 1080}, {0, 1092, 1093, 1094, 689, 693}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0}, {0, 0, 0, 0, 0}}
	stage := s.journal[id]
	if int(stage) >= len(items[id]) {
		return s.send(packet{37})
	}
	if err := s.advanceStory(id, storyStep{take: items[id][stage]}); err != nil {
		return s.exchangeResult(err)
	}
	s.page = ""
	return s.send(s.journal.list(), s.bag().list(0), s.info())
}
