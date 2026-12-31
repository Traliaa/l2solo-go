// Living Worlds Q00999_T0Tutorial, Q00255_Tutorial and NewbieHelper. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type tutorialState struct {
	tutorialMemo             int32
	quest                    storage.InterludeTutorial
	reminder, masterReminder time.Time
	guideReady               bool
	question                 int32
}

type lesson struct {
	race, helper, master, letter int32
	teacher, village             point
}

var lessons = []lesson{
	{0, 30009, 30008, 1067, point{-71424, 258336, -3109}, point{-84058, 243239, -3730}},
	{0, 30019, 30017, 1068, point{-91036, 248044, -3568}, point{-84058, 243239, -3730}},
	{1, 30400, 30370, 1069, point{46112, 41200, -3504}, point{45491, 48359, -3086}},
	{2, 30131, 30129, 1070, point{28384, 11056, -4233}, point{12116, 16666, -4610}},
	{3, 30575, 30573, 1496, point{-56736, -113680, -672}, point{-45067, -113549, -235}},
	{4, 30530, 30528, 1498, point{108567, -173994, -406}, point{115642, -178046, -941}},
}

func (p *gamePack) loadTutorial(root string) error {
	dir := filepath.Join(root, "data", "scripts", "quests")
	if _, err := os.Stat(filepath.Join(dir, "Q00999_T0Tutorial")); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if p.defs == nil {
		return errors.New("tutorial requires item templates")
	}
	p.tutorial = map[string]string{
		"warriorsOnly": "<html><body>I`m sorry. I only help warriors. Please go to another Newbie Helper who may assist you.</body></html>",
		"mysticsOnly":  "<html><body>I`m sorry. I only help mystics. Please go to another Newbie Helper who may assist you.</body></html>",
	}
	for _, id := range []int32{1067, 1068, 1069, 1070, 1496, 1498, 5789, 5790, 6353, 8542, 8594} {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = d
	}
	names := []string{"30530-01", "30530-02", "30131-01", "30131-02", "30575-01", "30575-02", "30575-05", "tutorial_09", "tutorial_11", "tutorial_15"}
	for _, v := range lessons {
		for i := 1; i <= 4; i++ {
			names = append(names, fmt.Sprintf("%d-%02d", v.master, i))
		}
		names = append(names, fmt.Sprintf("%d-04", v.helper))
		if v.helper != 30019 {
			names = append(names, fmt.Sprintf("%d-03", v.helper))
		}
		if v.helper != 30009 && v.helper != 30530 {
			names = append(names, fmt.Sprintf("%d-03a", v.helper))
		}
	}
	for _, name := range names {
		folder := "Q00999_T0Tutorial"
		if strings.HasPrefix(name, "tutorial_") {
			folder = "Q00255_Tutorial"
		}
		raw, err := os.ReadFile(filepath.Join(dir, folder, name+".htm"))
		if err != nil {
			return err
		}
		if len(raw) == 0 || len(raw) > 8000 || !utf8.Valid(raw) {
			return fmt.Errorf("invalid tutorial page %s", name)
		}
		p.tutorial[name] = string(raw)
	}
	return nil
}

func (s *play) noviceShots() gift {
	switch s.selected.ClassID {
	case 10, 25, 38, 49:
		return gift{5790, 100}
	}
	return gift{5789, 200}
}

func (s *play) voice(code string) packet {
	c := s.selected
	return packet{0x98}.ints(2).text("tutorial_voice_"+code).ints(0, 0, c.PosX, c.PosY, c.PosZ, 0)
}
func (s *play) shotVoice(v gift) packet {
	if v.id == 5790 {
		return s.voice("027")
	}
	return s.voice("026")
}
func questSound() packet { return packet{0x98}.ints(0).text("ItemSound.quest_tutorial").zero(24) }
func radar(pos point) []packet {
	return []packet{packet{0xeb}.ints(2, 2, pos.x, pos.y, pos.z), packet{0xeb}.ints(0, 1, pos.x, pos.y, pos.z)}
}

// Q00999 is a Script, not a journal quest. EnterWorld loses the client's
// radar and the session timer, but must never replay the master's grant.
func (s *play) restoreGuide(now time.Time) []packet {
	if s.game.tutorial == nil || s.quest.Stage != 4 || s.quest.GuideReward {
		return nil
	}
	t := s.base()
	if t.level >= 18 {
		return nil
	}
	for _, v := range lessons {
		if v.race == t.race {
			s.masterReminder = now.Add(time.Minute)
			return radar(v.village)
		}
	}
	return nil
}

// Q00255 UC after the Q00999 gemstone exchange. The question is
// independent of the village radar and is acknowledged only by QM12.
func (s *play) restoreTutorialMark() []packet {
	if s.game.tutorial == nil || s.quest.Stage < 3 || s.tutorialMemo != 3 || s.base().level >= 6 {
		return nil
	}
	s.question = 12
	return []packet{packet{0xa1}.ints(12), questSound(), packet{0xa2}.ints(0)}
}

func tutorialHelper(id int32) int32 {
	switch id {
	case 30011, 30012, 30056:
		return 30009
	case 30018, 30020, 30021:
		return 30019
	case 30401, 30402, 30403:
		return 30400
	case 30404:
		return 30131
	case 30574:
		return 30575
	}
	return id
}

func (s *play) firstLesson(id int32) (string, error) {
	t := s.base()
	shots := s.noviceShots()
	if id >= 30598 && id <= 30602 && t.level < 18 && !s.quest.GuideReward && (s.quest.Stage == 4 || s.guideReady) {
		if t.class == 49 {
			shots = gift{5789, 200}
		}
		if err := s.transition(s.quest.Stage, 0, shots, gift{8542, 12}, gift{8594, 2}); err != nil {
			return "", err
		}
		s.masterReminder = time.Time{}
		if s.question == 7 {
			s.question = 0
		}
		return "", s.send(s.shotVoice(shots))
	}
	for _, v := range lessons {
		if id == v.master && t.race == v.race && t.level < 10 {
			page := 1
			switch s.quest.Stage {
			case 3:
				page = 2
			case 4:
				page = 4
			}
			return fmt.Sprintf("%d-%02d", id, page), nil
		}
		if tutorialHelper(id) != v.helper {
			continue
		}
		if t.level >= 10 || s.quest.Stage == 4 {
			return "30575-05", nil
		}
		if t.race != v.race {
			return "", nil
		}
		switch s.quest.Stage {
		case 0:
			if err := s.transition(1, 0); err != nil {
				return "", err
			}
			s.reminder = time.Now().Add(30 * time.Second)
			if shots.id == 5789 {
				return "30530-01", nil
			}
			if v.race == 3 {
				return "30575-01", nil
			}
			return "30131-01", nil
		case 1, 2:
			if s.itemObject(6353) == 0 {
				if shots.id == 5789 {
					return "30530-02", nil
				}
				if v.race == 3 {
					return "30575-02", nil
				}
				return "30131-02", nil
			}
			if err := s.transition(3, 6353, gift{v.letter, 1}, shots); err != nil {
				return "", err
			}
			s.reminder = time.Now().Add(30 * time.Second)
			suffix := "03"
			if shots.id == 5790 {
				suffix = "03a"
			}
			page := fmt.Sprintf("%d-%s", v.helper, suffix)
			if v.helper == 30009 && shots.id == 5790 {
				page = "warriorsOnly"
			}
			if v.helper == 30019 && shots.id == 5789 {
				page = "mysticsOnly"
			}
			return page, s.send(s.shotVoice(shots))
		case 3:
			return fmt.Sprintf("%d-04", v.helper), nil
		}
	}
	return "", nil
}

func (s *play) masterEvent(cmd string) error {
	n := s.visible[s.target]
	if n == nil || s.quest.Stage != 3 || distance3(position(s.selected), n.location()) > 250 || !strings.Contains(s.page, `"bypass -h `+cmd+`"`) {
		return s.send(packet{37})
	}
	for _, v := range lessons {
		if n.data.ID != v.master || cmd != fmt.Sprintf("Script Q00999_T0Tutorial %d_02", v.master) || s.itemObject(v.letter) == 0 || s.base().race != v.race {
			continue
		}
		var gifts []gift
		if v.race != 0 || v.master == 30008 && s.selected.ClassID == 0 || v.master == 30017 && s.selected.ClassID == 10 {
			gifts = append(gifts, s.noviceShots())
		}
		if err := s.transition(4, v.letter, gifts...); err != nil {
			return err
		}
		s.reminder = time.Time{}
		s.masterReminder = time.Now().Add(time.Minute)
		out := radar(v.village)
		if len(gifts) > 0 {
			out = append(out, s.shotVoice(gifts[0]))
		}
		if err := s.send(out...); err != nil {
			return err
		}
		return s.showPage(n, s.game.tutorial[fmt.Sprintf("%d-03", v.master)])
	}
	return s.send(packet{37})
}

func (s *play) tutorialKill(n *npc, dropped bool) error {
	if n.data.ID != 18342 && n.data.ID != 20001 {
		return nil
	}
	switch s.quest.Stage {
	case 1:
		s.quest.Stage = 2 // Committed with XP by award.
		s.question = 3
		return s.send(s.voice("011"), packet{0xa1}.ints(3))
	case 2:
		if dropped {
			return s.send(questSound())
		}
	}
	return nil
}

func (s *play) tutorialTick(now time.Time) error {
	if !s.reminder.IsZero() && !now.Before(s.reminder) {
		s.reminder = time.Time{}
		switch s.quest.Stage {
		case 1:
			if s.noviceShots().id == 5790 {
				return s.send(s.voice("009b"))
			}
			return s.send(s.voice("009a"))
		case 3:
			s.guideReady = true
			return s.send(s.voice("010a"))
		}
	}
	if !s.masterReminder.IsZero() && !now.Before(s.masterReminder) {
		s.masterReminder = time.Time{}
		s.question = 7
		return s.send(packet{0xa1}.ints(7), questSound(), s.voice("025"))
	}
	return nil
}

func (s *play) tutorialHint(b []byte) error {
	if len(b) != 5 || s.question == 0 || int32(le.Uint32(b[1:])) != s.question {
		return s.send(packet{37})
	}
	var out []packet
	name := "tutorial_09"
	switch s.question {
	case 3:
		out = append(out, packet{0xa2}.ints(1048576))
	case 5:
		name = "tutorial_11"
		for _, v := range lessons {
			if v.race == s.base().race && (v.race != 0 || (v.helper == 30009) == (s.selected.ClassID == 0)) {
				out = radar(v.teacher)
				break
			}
		}
	case 7:
		if s.game.q != nil {
			if err := s.setTutorialReminder(s.ctx, s.game.q, 4); err != nil {
				return err
			}
		}
		s.tutorialMemo = 3
		name = "tutorial_15"
	case 12:
		if s.tutorialMemo != 3 || s.quest.Stage < 3 {
			return s.send(packet{37})
		}
		n, err := s.game.q.AdvanceCharacterQuest(s.ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, QuestID: 255, PreviousStage: 3, NextStage: 4})
		if err != nil {
			return err
		}
		if n != 1 {
			return s.send(packet{37})
		}
		s.tutorialMemo = 4
		name = "tutorial_15"
	}
	s.question = 0
	return s.send(append(out, packet{0xa0}.text(s.game.tutorial[name]))...)
}
