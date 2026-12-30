// Adapted from CT0 0.1.27 ScriptLink and the Dark Elven Village scripts. See NOTICE.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type darkDefinition struct {
	start, last int32
	name        string
	items, mobs []int32
	// Required pages, with > separating the outgoing bypasses of each page.
	graph string
}

var darkVillage = map[int32]darkDefinition{
	3: {30141, 2, "Q00003_WillTheSealBeBroken",
		[]int32{956, 1081, 1082, 1083}, []int32{20031, 20041, 20046, 20048, 20052, 20057},
		"30141-00.htm 30141-01.html 30141-02.htm>30141-03.htm 30141-03.htm 30141-04.html>30141-05.html 30141-05.html 30141-06.html"},
	8: {30134, 3, "Q00008_AnAdventureBegins",
		[]int32{7573, 7570, 7559}, []int32{},
		"30134-01.htm 30134-02.htm>30134-03.htm 30134-03.htm 30134-04.htm 30134-05.htm>30134-06.htm 30134-06.htm 30144-01.htm>30144-02.htm 30144-02.htm 30355-01.htm>30355-02.htm 30355-02.htm 30355-03.htm"},
	103: {30307, 8, "Q00103_SpiritOfCraftsman",
		[]int32{968, 969, 970, 971, 972, 973, 974, 975, 1107, 1835, 2509, 5789, 5790, 1060, 4412, 4413, 4414, 4415, 4416}, []int32{20015, 20020, 20455, 20517, 20518},
		"30132-01.htm 30132-02.htm 30132-03.htm 30132-04.htm 30132-05.htm 30132-06.htm 30144-01.htm 30144-02.htm 30144-03.htm 30144-04.htm 30307-00.htm 30307-02.htm 30307-03.htm>30307-04.htm 30307-04.htm>30307-05.htm 30307-05.htm 30307-06.htm 30307-07.htm"},
	106: {30358, 4, "Q00106_ForgottenTruth",
		[]int32{984, 985, 986, 987, 988, 989, 1835, 2509, 5789, 5790, 1060, 4412, 4413, 4414, 4415, 4416}, []int32{27070},
		"30133-01.htm 30133-02.htm 30133-03.htm 30133-04.htm 30358-00.htm 30358-02.htm 30358-03.htm>30358-04.htm 30358-04.htm>30358-05.htm 30358-05.htm 30358-06.htm 30358-07.htm"},
	165: {30348, 2, "Q00165_ShilensHunt",
		[]int32{1160, 1060}, []int32{20456, 20529, 20532, 20536},
		"30348-00.htm 30348-01.htm 30348-02.htm>30348-03.htm 30348-03.htm 30348-04.htm 30348-05.htm"},
	166: {30130, 2, "Q00166_MassOfDarkness",
		[]int32{1088, 1089, 1090, 1091, 57}, []int32{},
		"30130-00.htm 30130-02.htm 30130-03.htm>30130-04.htm 30130-04.htm 30130-05.htm 30130-06.htm 30135-01.htm 30135-02.htm 30139-01.htm 30139-02.htm 30143-01.htm 30143-02.htm"},
	167: {30350, 2, "Q00167_DwarvenKinship",
		[]int32{1076, 1106, 57}, []int32{},
		"30210-01.htm>30210-02.htm 30210-02.htm 30255-01.htm>30255-02.htm 30255-02.htm>30255-03.htm>30255-04.htm 30255-03.htm 30255-04.htm 30255-05.htm 30350-02.htm 30350-03.htm>30350-04.htm 30350-04.htm 30350-05.htm"},
	168: {30349, 4, "Q00168_DeliverSupplies",
		[]int32{1153, 1154, 1155, 1156, 1157, 57}, []int32{},
		"30349-00.htm 30349-01.htm 30349-02.htm>30349-03.htm 30349-03.htm 30349-04.htm 30349-05.htm 30349-06.htm 30349-07.htm 30355-01.htm 30355-02.htm 30357-01.htm 30357-02.htm 30360-01.htm 30360-02.htm"},
	169: {30145, 2, "Q00169_OffspringOfNightmares",
		[]int32{1030, 1031, 31, 57}, []int32{20105, 20025},
		"30145-00.htm 30145-02.htm 30145-03.htm>30145-04.htm 30145-04.htm 30145-05.htm 30145-06.htm 30145-07.htm>30145-08.htm 30145-08.htm"},
	170: {30305, 2, "Q00170_DangerousSeduction",
		[]int32{1046, 57}, []int32{27022},
		"30305-00.htm 30305-02.htm 30305-03.htm>30305-04.htm 30305-04.htm 30305-05.htm 30305-06.htm"},
	// CT0 entries
}

type darkPages map[int32]map[string]string

func (p *gamePack) loadDarkVillage(root string) error {
	dir := filepath.Join(root, "data")
	wanted := map[int32]bool{}
	for id, d := range darkVillage {
		path := filepath.Join(dir, "scripts", "quests", d.name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if p.stories == nil {
			return fmt.Errorf("quest %d requires story pages", id)
		}
		pages := map[string]string{}
		for _, edge := range strings.Fields(d.graph) {
			parts := strings.Split(edge, ">")
			file := parts[0]
			body, err := pathHTML(filepath.Join(path, file))
			if err != nil {
				return err
			}
			for _, target := range parts[1:] {
				if !hasBypass(body, "Script "+d.name+" "+target) {
					return fmt.Errorf("quest %d missing link %s to %s", id, file, target)
				}
			}
			npcID, err := strconv.Atoi(file[:5])
			if err != nil {
				return err
			}
			wanted[int32(npcID)] = true
			pages[file] = body
		}
		for _, mob := range d.mobs {
			wanted[mob] = true
		}
		for _, item := range d.items {
			if _, ok := p.defs[item]; ok {
				continue
			}
			v, err := p.readItem(root, item)
			if err != nil {
				return err
			}
			p.defs[item] = v
		}
		if p.darkPages == nil {
			p.darkPages = darkPages{}
		}
		p.darkPages[id] = pages
	}
	if len(wanted) == 0 {
		return nil
	}
	if err := p.appendProfessionSpawns(root, wanted); err != nil {
		return err
	}
	for _, cell := range p.npcs {
		for _, n := range cell {
			id := n.data.ID
			if !wanted[id] {
				continue
			}
			if id >= 30000 && !hasBypass(n.data.pages[0], "Script") {
				var file string
				switch id {
				case 30144, 30145:
					file = filepath.Join(dir, "scripts/ai/others/HealerTrainer", fmt.Sprint(id)+".html")
				case 30358:
					file = filepath.Join(dir, "html/villagemaster/30358.htm")
				default:
					return fmt.Errorf("missing quest menu %d", id)
				}
				h, err := pathHTML(file)
				if err != nil {
					return err
				}
				if !hasBypass(h, "Script") {
					return fmt.Errorf("no Script link at %d", id)
				}
				if n.data.pages == nil {
					n.data.pages = map[int]string{}
				}
				n.data.pages[0] = h
			}
			delete(wanted, id)
		}
	}
	if len(wanted) > 0 {
		return fmt.Errorf("missing dark village spawns %v", wanted)
	}
	return nil
}

func darkSpawn(id int32, kind string) bool {
	switch kind {
	case "Trainer":
		return id == 30143 || id == 30144 || id == 30145 || id == 30360
	case "Guard":
		return id == 30346 || id == 30348 || id == 30349 || id == 30355 || id == 30357
	case "Warehouse":
		return id == 30139 || id == 30350 || id == 30210 || id == 30255
	case "VillageMasterDElf":
		return id == 30358
	case "Teleporter":
		return id == 30134
	}
	return false
}

func (s *play) darkOptions(n *npc) []dwarfQuest {
	var choices []dwarfQuest
	for id, d := range darkVillage {
		if s.game.darkPages[id] == nil || d.start != n.data.ID && s.journal[id] <= 0 {
			continue
		}
		// Roselyn is a contact, never a starter. Other stages have no
		// onTalk branch at this guard in either script.
		if n.data.ID == 30355 {
			stage := s.journal[id]
			if id == 8 && stage != 1 && stage != 2 || id == 168 && stage != 3 && stage != 4 {
				continue
			}
		}
		if strings.Contains(" "+d.graph, " "+strconv.Itoa(int(n.data.ID))+"-") {
			choices = append(choices, dwarfQuest{id, d.start, d.name})
		}
	}
	for _, q := range s.game.darkRepeat {
		if q.npc == n.data.ID {
			choices = append(choices, dwarfQuest{q.id, q.npc, q.name})
		}
	}
	slices.SortFunc(choices, func(a, b dwarfQuest) int { return int(a.id - b.id) })
	return choices
}

// At stage 8 the initial Script click already exchanges the trial items.
// Offer both routes before that click and keep Script bound to the trial.
func (s *play) thifiellTrial(n *npc) bool {
	return n.data.ID == 30358 && (s.journal[217] == 4 || s.journal[217] == 8)
}

func (s *play) thifiellMenu(n *npc, html string) string {
	if !s.thifiellTrial(n) || !s.ownsCharacter() || s.game.darkPages[106] == nil ||
		!s.game.report.PaladinTrials || !s.duty.owns(s) || s.duty.source != n {
		return html
	}
	const link = `<a action="bypass Script">`
	before, rest, ok := strings.Cut(html, link)
	if !ok {
		return html
	}
	label, after, ok := strings.Cut(rest, "</a>")
	if !ok {
		return html
	}
	name := darkVillage[106].name
	return before + link + label + " " + strings.TrimSpace(strings.TrimPrefix(trustScript, "Script ")) +
		`</a><br><a action="bypass Script ` + name + ` talk">` + name + "</a>" + after
}

func darkQuestAction(cmd, name string, target int32) (string, bool) {
	if cmd == "Script" || scriptSelection(cmd, target) == name {
		return "talk", true
	}
	return strings.CutPrefix(cmd, "Script "+name+" ")
}

const darkGuardNoQuest = "<html><body>Сейчас у меня нет для вас заданий.</body></html>"

const roselynNoQuest = "<html><body>Сейчас у меня нет для вас заданий. Обратитесь к Жасмин или Дженне.</body></html>"

func (s *play) darkDialog(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil || n.id != s.target || s.pageSource != n || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return false, nil
	}
	choices := s.darkOptions(n)
	if len(choices) == 0 {
		return false, nil
	}
	if cmd == "Script" {
		if s.thifiellTrial(n) {
			return false, nil
		}
		if s.game.dwarves != nil {
			for _, q := range dwarfQuests {
				if s.game.darkPages[q.id] == nil && s.journal[q.id] > 0 && s.game.dwarves.talks[q.id][n.data.ID] && dwarfClass(q.id, s.selected.ClassID) {
					choices = append(choices, q)
				}
			}
		}
		if len(choices) > 1 {
			h := "<html><body>"
			for _, q := range choices {
				h += fmt.Sprintf(`<a action="bypass Script %s talk">%s</a><br>`, q.name, q.name)
			}
			return true, s.showPage(n, h+"</body></html>")
		}
	}
	for _, q := range choices {
		action, ok := darkQuestAction(cmd, q.name, s.target)
		if !ok {
			continue
		}
		if repeat := s.game.darkRepeat[q.id]; repeat != nil {
			return true, s.darkRepeatTalk(n, repeat, cmd)
		}
		if s.journal[q.id] < 0 {
			return true, s.showPage(n, s.game.stories["alreadycompleted"])
		}
		x := &dwarfStep{q: q.id, n: n.data.ID, action: action}
		if err := s.runDwarf(x); err != nil {
			return true, s.exchangeResult(err)
		}
		h := s.game.darkPages[q.id][x.page]
		if h == "" {
			h = s.game.stories["noquest"]
		}
		return true, s.showPage(n, h)
	}
	return false, nil
}
