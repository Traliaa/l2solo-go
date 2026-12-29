package interlude

import (
	"errors"
	"fmt"
	"os"

	"testing"
	"time"
)

func TestWitchRequirements(t *testing.T) {
	start := witchEvent{npc: 30630, choice: "08"}
	for _, c := range []struct{ class, level, diamonds int32 }{{0, 40, 0}, {4, 38, 0}, {4, 39, 104}, {11, 39, 122}, {32, 39, 104}} {
		r := start.resolve(0, c.class, c.level, false, nil)
		if r.delta[7562] != c.diamonds || (r.stage == 1) != (c.diamonds > 0) {
			t.Fatal(c, r)
		}
	}
	if start.resolve(0, 4, 39, true, nil).delta[7562] != 0 {
		t.Fatal("duplicate diamonds")
	}
	for i := 0; i < 6; i++ {
		e := witchEvent{npc: 20577 + int32(i), kill: true, roll: 5 + i/2}
		b := map[int32]int32{3309: 1, 3310: 1}
		if e.resolve(2, 4, 39, true, b).delta[3312] != 0 {
			t.Fatal(i)
		}
		e.roll--
		if e.resolve(2, 4, 39, true, b).delta[3312] != 1 {
			t.Fatal(i)
		}
	}
}

func TestWitchWorld(t *testing.T) {
	t.Setenv("CT0_ADVANCED_DIR", os.Getenv("TEST_ADVANCED_DIR"))
	if os.Getenv("TEST_DARK_AVENGER") != "1" {
		t.Skip("isolated class 6 schema only")
	}
	if os.Getenv("CT0_PALADIN_DIR") == "" {
		t.Fatal("requires 212 and 217")
	}
	ran := false
	dutyWorld(t, func(s *play, session func() *play) {
		ran = true
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		step := darkAvenger
		defer func() { s.leave() }()
		login := func() {
			s.leave()
			s = session()
			s.duty.draw = func(int) int { return 0 }
		}
		setLevel := func(n int) {
			_, err := s.game.db.ExecContext(s.ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", s.selected.ObjectID, s.game.experience.ToLevel[n])
			must(err)
			login()
		}
		menu := s.game.fighters[30109]
		change := func(want int) {
			t.Helper()
			visitQuestNPC(t, s, 30109)
			for _, cmd := range []string{"Script ElfHumanFighterChange2", "Script ElfHumanFighterChange2 30109-13.htm", "Script ElfHumanFighterChange2 6"} {
				must(s.process(s.ctx, packet{0x21}.text(cmd)))
			}
			if s.page == "" || s.page != menu.pages[fmt.Sprintf("30109-%02d.htm", want)] {
				t.Fatal("master response", want, s.selected.ClassID)
			}
		}
		setLevel(38)
		advancedTalk(t, s, 30630, "02")
		setLevel(40)
		change(55)
		if s.selected.ClassID != 4 || s.count(2633) != 1 || s.count(2734) != 1 {
			t.Fatal("missing mark")
		}
		setLevel(39)
		s = completeWitchcraft(t, s, session)
		setLevel(39)
		change(52)
		if s.selected.ClassID != 4 || s.count(3307) != 1 {
			t.Fatal("early")
		}
		setLevel(40)
		change(54)
		login()
		if s.selected.ClassID != 6 || s.count(2633)+s.count(2734)+s.count(3307) != 0 || s.count(8870) != 15 || s.journal[229] != -1 {
			t.Fatal("promotion")
		}
		if !errors.Is(s.promoteFighter(step), errRefused) {
			t.Fatal("repeat")
		}
	})
	if !ran {
		t.Fatal("Trust route not active")
	}
}

func completeWitchcraft(t *testing.T, s *play, session func() *play) *play {
	t.Helper()
	opening, diamonds := "05 06 07 ", int32(104)
	if s.selected.ClassID == 11 {
		opening, diamonds = "03 04 07 ", 122
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login := func() { s.leave(); s = session(); s.duty.draw = func(int) int { return 0 } }
	reject := func(e witchEvent) {
		t.Helper()
		_, err := s.applyWitch(e)
		if !errors.Is(err, errRefused) {
			t.Fatal("expected rejection", e, err)
		}
	}
	talk := func(id int32, path string) { t.Helper(); advancedTalk(t, s, id, path) }
	kill := func(id int32, n int) {
		t.Helper()
		for range n {
			advancedStrike(t, s, id, true)
		}
	}
	before := s.count(7562)
	talk(30630, opening+"08a")
	talk(30630, "09")
	must(s.process(s.ctx, packet{0x64}.ints(229)))
	login()
	if s.count(3308) != 0 || s.journal[229] != 0 {
		t.Fatal("witchcraft abort")
	}
	talk(30630, opening+"08")
	if s.count(7562) != before+diamonds {
		t.Fatal("diamonds")
	}
	talk(30098, "01 02 03")
	talk(30110, "01 02 03")
	kill(20557, 20)
	kill(20565, 20)
	kill(20577, 19)
	talk(30110, "04")
	login()
	kill(20582, 1)
	talk(30110, "05")
	talk(30476, "01 02")
	talk(30063, "01 02")
	talk(30631, "01")
	talk(30632, "01")
	kill(27099, 1)
	talk(30314, "01 02")
	talk(30435, "01 02")
	kill(27100, 2)
	talk(30630, "10")
	login()
	kill(27100, 1)
	talk(30630, "11 13 14")
	advancedStrike(t, s, 27101, false)
	talk(30630, "15 16")
	talk(30110, "07 08")
	talk(30417, "01 02 03")
	talk(30188, "01")
	kill(20601, 19)
	talk(30188, "02")
	kill(20602, 1)
	talk(30188, "03")
	talk(30417, "05")
	talk(30630, "18")
	talk(30633, "01 02")
	w := &s.game.spirits
	locked := w.evert
	if locked == nil || w.live[locked].Add(time.Second) != w.unlock {
		t.Fatal("Zeruel lifetime")
	}
	s.game.summonZeruel(true, w.unlock.Add(-time.Millisecond))
	if w.evert != locked {
		t.Fatal("duplicate Zeruel")
	}
	kill(27101, 1)
	if s.journal[229] != 9 {
		t.Fatal("wrong weapon")
	}
	talk(30633, "02")
	sword := s.findItem(3029)
	if sword == nil {
		t.Fatal("missing sword")
	}
	must(s.process(s.ctx, packet{0x14}.ints(sword.ObjectID, 0)))
	if s.dutyHand() != 3029 {
		t.Fatal("equip binding sword")
	}
	kill(27101, 1)
	login()
	xp, sp := s.selected.Xp, s.selected.Sp
	finish := witchEvent{npc: 30630, choice: "22"}
	rival := session()
	defer rival.leave()

	for _, player := range []*play{s, rival} {
		advancedTalk(t, player, 30630, "19 20 21")
	}
	results := make(chan error, 2)
	for _, player := range []*play{s, rival} {
		go func() {
			results <- player.process(player.ctx, packet{0x21}.text("Script Q00229_TestOfWitchcraft 30630-22.htm"))
		}()
	}
	must(<-results)
	must(<-results)
	if (s.page == s.game.advanced.pages["30630-22.htm"]) == (rival.page == s.game.advanced.pages["30630-22.htm"]) {
		t.Fatal("stale success page")
	}
	if (s.journal[229] == -1) == (rival.journal[229] == -1) {
		t.Fatal("concurrent finish")
	}
	for _, player := range []*play{s, rival} {
		if player.journal[229] == -1 && (player.selected.Xp != xp+139796 || player.selected.Sp != sp+40000) {
			t.Fatal("winner missing live reward")
		}
	}
	reject(finish)
	login()
	reject(finish)
	if s.selected.Xp != xp+139796 || s.selected.Sp != sp+40000 || s.count(3307) != 1 || s.count(3029) != 0 {
		t.Fatal("reward")
	}
	return s
}
