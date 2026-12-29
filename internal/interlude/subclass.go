// CT0 VillageMaster and Player.ini. Only offer classes supported by this world.
package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func subclassTeacher(n *npc) int32 {
	if n != nil {
		switch n.data.Type {
		case "VillageMasterFighter":
			return 5
		case "VillageMasterPriest":
			return 16
		case "VillageMasterMage", "VillageMasterWizard":
			return 12
		case "VillageMasterDwarf":
			return 55
		}
	}
	return 0
}

var subTargets = []int32{5, 6, 12, 13, 16, 17, 55}

func teachesSub(n *npc, c int32) bool {
	switch c {
	case 6:
		c = 5
	case 13:
		c = 12
	case 17:
		c = 16
	}
	return c != 0 && subclassTeacher(n) == c
}
func classFamily(c int32) int32 {
	if c >= 88 && c <= 116 {
		return int32(pr.Parent(int(c)))
	}
	switch c {
	case 117:
		return 55
	case 118:
		return 57
	}
	return c
}
func knightConflict(c, target int32) bool {
	switch classFamily(c) {
	case 5, 6, 20, 33:
		return target == 5 || target == 6
	}
	return false
}
func canAddClass(c int32, xp, minXP int64, rows []storage.InterludeClass, target int32) bool {
	if knightConflict(c, target) || xp < minXP || len(rows) >= 4 || classFamily(c) == target || !slices.Contains(subTargets, target) {
		return false
	}
	switch classFamily(c) {
	case 5, 6, 12, 13, 14, 16, 17, 20, 21, 23, 24, 33, 34, 36, 37, 46, 55, 57:
	default:
		return false
	}
	for _, r := range rows {
		if !r.Active && (r.Xp < minXP || classFamily(r.ClassID) == target || knightConflict(r.ClassID, target)) {
			return false
		}
	}
	return true
}
func (s *play) classMenu(h string, n *npc) string {
	if s.journal[247] != -1 && (s.journal[234] != -1 || s.journal[235] != -1) {
		return h
	}
	if subclassTeacher(n) == 0 {
		return h
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	slots, e := s.game.q.ClassSlots(ctx, s.actor.id)
	if e != nil {
		return h
	}
	var links string
	label := map[int32]string{5: "Paladin", 6: "Dark Avenger", 12: "Sorcerer", 13: "Necromancer", 16: "Bishop", 17: "Prophet", 55: "Bounty Hunter", 57: "Warsmith", 117: "Fortune Seeker", 118: "Maestro"}
	for _, teacher := range subTargets {
		if _, ok := s.game.classes[teacher]; !ok || !teachesSub(n, teacher) {
			continue
		}
		if canAddClass(s.selected.ClassID, s.selected.Xp, s.game.experience.ToLevel[75], slots, teacher) {
			links += fmt.Sprintf(`<br><a action="bypass ClassSlot add %d">Add subclass - %s (Lv. 40)</a>`, teacher, label[teacher])
		}
	}
	for _, slot := range slots {
		if !slot.Active {
			links += fmt.Sprintf(`<br><a action="bypass ClassSlot switch %d">Switch to %s</a>`, slot.Slot, subLabel(label, slot.ClassID))
		}
	}
	if links == "" {
		return h
	}
	if h == "" {
		h = "<html><body></body></html>"
	}
	return strings.Replace(h, "</body>", links+"<br>Class changes return to character selection.</body>", 1)
}
func subLabel(labels map[int32]string, id int32) string {
	if name := labels[id]; name != "" {
		return name
	}
	return fmt.Sprintf("class %d", id)
}
func (s *play) chooseClass(cmd string) error {
	refuse := func() error { return s.send(packet{37}) }
	n := s.serviceNPC()
	if !s.ownsCharacter() || s.game.dwarves == nil || !s.game.dwarves.destiny || subclassTeacher(n) == 0 || n != s.pageSource || !hasBypass(s.page, cmd) || s.pet.id != 0 || s.mount != 0 || s.stall != nil || s.managing || s.actor.match.Load() != nil || s.fishingSession != nil || s.sitting || len(s.move.path) != 0 {
		return refuse()
	}
	var mode string
	var target int32
	if _, e := fmt.Sscanf(cmd, "ClassSlot %s %d", &mode, &target); e != nil || mode != "add" && mode != "switch" {
		return refuse()
	}
	id := s.actor.id
	e := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		c, e := q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		if c.ClassID != s.selected.ClassID {
			return errRefused
		}
		quests, e := q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		done := map[int32]bool{}
		for _, r := range quests {
			done[r.QuestID] = r.Stage == -1
		}
		if !done[247] && (!done[234] || !done[235]) {
			return errRefused
		}
		rows, e := q.ClassSlots(ctx, id)
		if e != nil {
			return e
		}
		if len(rows) > 0 && (int(s.activeSlot) >= len(rows) || !rows[s.activeSlot].Active || rows[s.activeSlot].Slot != s.activeSlot) {
			return errRefused
		}
		dest := target
		if mode == "add" {
			if !teachesSub(n, target) || !canAddClass(c.ClassID, c.Xp, s.game.experience.ToLevel[75], rows, target) {
				return errRefused
			}
			if _, ok := s.game.classes[target]; !ok {
				return errRefused
			}
			dest = max(1, int32(len(rows)))
			ranks := map[int32]int32{}
			for _, v := range s.game.classes[target].training {
				if v.Required <= 40 && v.Def.ID != 0 && v.Level > ranks[v.ID] {
					ranks[v.ID] = v.Level
				}
			}
			ids := make([]int32, 0, len(ranks))
			for id := range ranks {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			skills := make([]map[string]int32, 0, len(ids))
			for _, id := range ids {
				skills = append(skills, map[string]int32{"id": id, "rank": ranks[id]})
			}
			raw, err := json.Marshal(skills)
			if err != nil {
				return err
			}
			if e = q.NewSubclass(ctx, storage.NewSubclassParams{CharacterID: id, Slot: dest, Training: raw, ClassID: target, Xp: s.game.experience.ToLevel[40]}); e != nil {
				return e
			}
		} else if dest < 0 || int(dest) >= len(rows) || dest == s.activeSlot {
			return errRefused
		}
		count, e := q.SaveActiveClass(ctx, storage.SaveActiveClassParams{ObjectID: id, Slot: s.activeSlot})
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		if e = q.ClearClassTraining(ctx, id); e != nil {
			return e
		}
		if e = q.RestoreClassTraining(ctx, storage.RestoreClassTrainingParams{CharacterID: id, Slot: dest}); e != nil {
			return e
		}
		count, e = q.ActivateClass(ctx, storage.ActivateClassParams{CharacterID: id, Slot: dest})
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		return s.saveNobleTimers(ctx, q)
	})
	if e != nil {
		return s.exchangeResult(e)
	}
	return s.returnToSelection(s.ctx)
}
