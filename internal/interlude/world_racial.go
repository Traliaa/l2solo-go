package interlude

import (
	"fmt"
	"strconv"
	"strings"
)

// The population view admits only these first transfers. Keep the original
// spawn for grouping even when the new class has no creation coordinates.
type firstPath struct {
	quest, class, master   int32
	script, choice, answer string
}

var firstPaths = map[int32]firstPath{
	18: {406, 19, 30066, "Script ElfHumanFighterChange1", "12.htm", "19"},
	31: {410, 32, 30290, darkScript, "02.html", "0"},
	44: {414, 45, 30500, orcScript, "02.htm", "45"},
	53: {418, 56, 30499, blacksmithScript, "02.htm", "56"},
}

var alternatives = map[int32]firstPath{
	18: {407, 22, 30066, "Script ElfHumanFighterChange1", "15.htm", "22"},
	31: {411, 35, 30290, darkScript, "05.html", "1"},
}

// Keep the choice stable across logins, and follow any accepted quest.
func (s *play) alternate(class int32) bool {
	primary, alt := firstPaths[class], alternatives[class]
	if class == 10 {
		primary.quest, alt.quest = 404, 405
	} else if alt.quest == 0 {
		return false
	}
	for _, p := range []firstPath{primary, alt} {
		items := elvenItems[p.quest]
		if s.journal[p.quest] > 0 || len(items) > 0 && s.count(items[len(items)-1]) > 0 {
			return p.quest == alt.quest
		}
	}
	if class == 10 {
		if s.count(markOfFate) > 0 {
			return true
		}
		if s.count(1292) > 0 {
			return false
		}
	}
	slot, err := strconv.Atoi(strings.TrimPrefix(s.user, "w1_starter_"))
	if err != nil || slot < 4 {
		return false
	}
	wave := (slot - 4) / 5
	if slot > 18 {
		wave = 3 + (slot-19)/6
	}
	return wave%2 == 1
}
func starterFor(class int32) int32 {
	if class == 55 {
		return 53
	}
	if parent := secondParent(class); parent != 0 {
		class = parent
	}
	for base, p := range alternatives {
		if class == p.class {
			return base
		}
	}
	switch class {
	case 4:
		return 0
	case 11, 15:
		return 10
	}
	for base, p := range firstPaths {
		if class == p.class {
			return base
		}
	}
	return class
}

func (s *play) racialStep(class, level int32, alt bool) courseStep {
	p, ok := firstPaths[class]
	if alt {
		p, ok = alternatives[class]
	}
	if !ok || level < 19 {
		return courseStep{}
	}
	r := s.game.report
	switch class {
	case 18:
		ok = r.ElvenPaths
	case 31:
		ok = r.DarkFighters
	case 44:
		ok = r.OrcPaths
	case 53:
		ok = r.Artisan
	}
	if !ok || s.game.classes[p.class].class != p.class {
		return courseStep{}
	}
	items := elvenItems[p.quest]
	if s.count(items[len(items)-1]) > 0 {
		if level < 20 {
			return courseStep{}
		}
		return dialog(p.master, p.script, fmt.Sprintf("%s %d-%s", p.script, p.master, p.choice), p.script+" "+p.answer)
	}
	stage := s.journal[p.quest]
	step := racialObjective(p.quest, stage, s.count)
	if s.qaPilot && p.quest == 418 && step.npc == 32052 {
		step.choice = artisanScript + "talk"
	}
	return step
}
func huntForCourse(ids ...int32) courseStep { return courseStep{mobs: ids} }
func pathDialog(id int32, script, pages string) courseStep {
	d := dialog(id, "Script")
	for _, page := range strings.Fields(pages) {
		d.commands = append(d.commands, script+fmt.Sprintf("%d-%s.htm", id, page))
	}
	return d
}
func racialObjective(q, stage int32, count func(int32) int32) courseStep {
	switch q {
	case 406:
		switch stage {
		case 0:
			return pathDialog(30327, elfKnightScript, "05 06")
		case 1:
			return huntForCourse(20035, 20042, 20045, 20051, 20054, 20060)
		case 2, 6:
			return dialog(30327, "Script")
		case 3:
			return pathDialog(30317, elfKnightScript, "02")
		case 4:
			return huntForCourse(20782)
		case 5:
			return dialog(30317, "Script")
		}
	case 407:
		switch stage {
		case 0:
			return pathDialog(30328, elfScoutScript, "05")
		case 1:
			return pathDialog(30337, elfScoutScript, "02 03")
		case 2:
			return huntForCourse(20053)
		case 3, 7:
			return dialog(30337, "Script")
		case 4, 6:
			return dialog(30426, "Script")
		case 5:
			return huntForCourse(27031)
		case 8:
			return dialog(30328, "Script")
		}
	case 411:
		switch stage {
		case 0:
			return pathDialog(30416, assassinScript, "05")
		case 1:
			return pathDialog(30419, assassinScript, "02 04 05")
		case 2:
			return pathDialog(30382, assassinScript, "02 03")
		case 3:
			return huntForCourse(20369)
		case 4:
			return dialog(30382, "Script")
		case 5:
			return huntForCourse(27036)
		case 6:
			return dialog(30419, "Script")
		case 7:
			return dialog(30416, "Script")
		}
	case 410:
		switch stage {
		case 0:
			return pathDialog(30329, palusScript, "05 06")
		case 1:
			return huntForCourse(20049)
		case 2:
			return pathDialog(30329, palusScript, "10")
		case 3:
			return pathDialog(30422, palusScript, "02")
		case 4:
			if count(1241) == 0 {
				return huntForCourse(20038)
			}
			return huntForCourse(20043)
		case 5:
			return pathDialog(30422, palusScript, "06")
		case 6:
			return dialog(30329, "Script")
		}
	case 414:
		switch stage {
		case 0:
			return pathDialog(30570, raiderScript, "05")
		case 1:
			return huntForCourse(27045, 20320)
		case 2:
			return pathDialog(30570, raiderScript, "07a")
		case 3:
			return huntForCourse(27054)
		case 4:
			return dialog(30501, "Script")
		case 5:
			return pathDialog(31978, raiderScript, "02 03")
		case 6:
			return huntForCourse(27320)
		case 7:
			return dialog(31978, "Script")
		}
	case 418:
		switch stage {
		case 1:
			if count(1636) < 10 {
				return huntForCourse(20389)
			}
			return huntForCourse(20390)
		case 5:
			return huntForCourse(20017)
		}
		for _, c := range artisanChains {
			if c.stage == stage {
				_, pages, _ := strings.Cut(c.pages, " ")
				return pathDialog(c.id, artisanScript, pages)
			}
		}
	}
	return courseStep{}
}
