package interlude

import (
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestDarkSharedNoviceCounter(t *testing.T) {
	q := darkRepeatRoutes()[3]
	for _, rows := range [][]storage.InterludeQuest{
		nil,
		{{QuestID: 265, Stage: 0, PathCounter: 1}},
		{{QuestID: 103, Stage: -1}},
		{{QuestID: 106, Stage: -1}, {QuestID: 265, Stage: 1, PathCounter: 1}},
		{{QuestID: 103, Stage: -1}, {QuestID: 106, Stage: -1}},
	} {
		repeat := darkRepeatStep{class: 38, first: 1, stage: 1}
		once := dwarfStep{class: 38, q: 103, delta: map[int32]int32{}}
		for _, r := range rows {
			if darkShotsReceived(r) {
				repeat.shotsTaken = true
				once.noviceAwards++
			}
		}
		if err := repeat.resolve(q, "talk", nil); err != nil {
			t.Fatal(err)
		}
		once.villageReward()
		if (repeat.gains[5790] > 0) != (len(rows) == 0) || (once.delta[5790] > 0) != (len(rows) < 2) {
			t.Fatal(rows, repeat.gains, once.delta)
		}
	}
	if darkShotsReceived(storage.InterludeQuest{QuestID: 416, PathCounter: 1}) || darkShotsReceived(storage.InterludeQuest{QuestID: 265, Stage: 1}) {
		t.Fatal("unrelated counter or unclaimed reward")
	}
}

func TestDarkSharedMenu(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	s.game.darkPages = darkPages{8: {}, 103: {}}
	s.journal[8], s.journal[103] = 2, 2
	n := &npc{id: 700, data: &npcData{ID: 30144}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.pageSource, s.page = n.id, n, `<a action="bypass Script">`
	// In the combined package both generic loaders also know these quests.
	s.game.stories = stories{travelQuests[2].entry(): "available"}
	s.game.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{103: {30144: true}}}
	if err := s.bypass(packet{}.text("Script")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{8, 103} {
		cmd := "Script " + darkVillage[id].name + " talk"
		if !hasBypass(s.page, cmd) || strings.Count(s.page, cmd) != 1 {
			t.Fatal(id, s.page)
		}
	}
	if handled, _ := s.darkDialog("Script " + darkVillage[103].name + " 30307-05.htm"); handled {
		t.Fatal("unadvertised command")
	}
}

func TestDarkSharedKillDispatch(t *testing.T) {
	a, b := peerPair(t)
	a.selected.OwnerName = a.user
	a.publishPeer()
	b.publishPeer()
	now := time.Now()
	if !a.game.partyRequest(a.actor, packet{0x29}.text("Two").ints(4), now) || !a.game.partyRequest(b.actor, packet{0x2a}.ints(1), now) {
		t.Fatal("party")
	}
	a.game.darkPages = darkPages{103: {}}
	for _, v := range []struct{ mob, quest, required, stage int32 }{{20015, 319, 972, 6}, {20020, 319, 972, 6}, {20517, 320, 970, 3}, {20518, 320, 970, 3}} {
		a.game.darkRepeat = map[int32]*darkRepeatQuest{}
		for _, q := range darkRepeatRoutes() {
			if q.id == v.quest {
				a.game.darkRepeat[q.id] = q
			}
		}
		a.journal[v.quest] = 1
		a.actor.darkRun(103, v.stage)
		var trophy held
		trophy.ItemID, trophy.Quantity, trophy.EquippedSlot = v.required, 1, -1
		a.bags = map[int32]bag{a.actor.id: {trophy}}
		// Force a failed personal roll and an out-of-range group candidate.
		// Neither branch should touch storage or suppress the other.
		var own, group int
		a.pathDraw = func(n int) int {
			if n == 100 {
				own++
			} else {
				group++
			}
			return n - 1
		}
		n := &npc{data: &npcData{ID: v.mob}, point: point{x: 5000}}
		if err := a.darkQuestKill(n); err != nil || own != 1 || group != 1 {
			t.Fatal(v, err, own, group)
		}
		a.actor.darkRun(103, 0)
		if err := a.darkQuestKill(n); err != nil || own != 2 || group != 1 {
			t.Fatal("cancelled", v, err, own, group)
		}
	}
}

func TestDarkKristinChoice(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	q := darkRepeatRoutes()[3]
	s.game.darkRepeat = map[int32]*darkRepeatQuest{265: q}
	s.game.darkPages = darkPages{168: {}}
	n := &npc{id: 703, data: &npcData{ID: 30357}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.pageSource = n.id, n
	for _, stage := range []int32{0, 1} {
		s.journal[168], s.journal[265] = 3, stage
		before := s.journal
		s.page = `<a action="bypass Script">`
		if err := s.bypass(packet{}.text("Script")); err != nil {
			t.Fatal(err)
		}
		if s.journal != before || !hasBypass(s.page, "Script "+darkVillage[168].name+" talk") || !hasBypass(s.page, "Script "+q.name+" talk") {
			t.Fatal(s.page)
		}
		if handled, _ := s.darkDialog(q.link(6)); handled {
			t.Fatal("exit bypass was not offered")
		}
	}
	s.journal[168] = 0
	if choices := s.darkOptions(n); len(choices) != 1 || choices[0].id != 265 {
		t.Fatal(choices)
	}
}

func TestThifiellChoiceBeforeTrialExchange(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	s.game.report.PaladinTrials = true
	s.game.darkPages = darkPages{106: {}}
	s.duty = &dutyRoute{owner: s.user, character: s.actor.id}
	const root = `<html><body><a action="bypass Script">Quest.</a></body></html>`
	n := &npc{id: 704, data: &npcData{ID: 30358, pages: map[int]string{0: root}}, point: position(s.selected)}
	s.visible, s.target = map[int32]*npc{n.id: n}, n.id
	cmd := "Script " + darkVillage[106].name + " talk"
	for _, stage := range []int32{4, 8, 5} {
		s.journal[217] = stage
		before := s.journal
		if err := s.talk(n, 0); err != nil {
			t.Fatal(err)
		}
		if stage == 5 {
			if s.page != root {
				t.Fatal(s.page)
			}
			continue
		}
		if s.journal != before || s.duty.source != n || s.pageSource != n || !hasBypass(s.page, "Script") || !hasBypass(s.page, cmd) {
			t.Fatal(stage, s.page)
		}
		if handled, _ := s.darkDialog("Script"); handled {
			t.Fatal("trial entry intercepted")
		}
		if handled, _ := s.darkDialog("Script " + darkVillage[106].name + " 30358-05.htm"); handled {
			t.Fatal("unadvertised acceptance")
		}
		menu := s.page
		s.pageSource = nil
		if handled, _ := s.darkDialog(cmd); handled {
			t.Fatal("missing source")
		}
		s.pageSource, s.page = n, root
		if handled, _ := s.darkDialog(cmd); handled {
			t.Fatal("stale choice")
		}
		s.game.stories = stories{"alreadycompleted": "done"}
		s.page, s.journal[106] = menu, -1
		if err := s.bypass(packet{}.text(cmd)); err != nil || s.page != "done" || s.journal[217] != stage {
			t.Fatal("wrong quest", err, s.page)
		}
		s.journal[106] = 0
	}
}
