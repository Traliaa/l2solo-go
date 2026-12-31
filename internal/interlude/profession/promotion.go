package profession

import (
	"fmt"
	"slices"
)

// Second is a validated village-master transfer. Dark Elf menus send a row
// index to DarkElfChange2, other menus send the class id.
type Second struct {
	Parent, Class int
	Quests        [3]int
}

var routes = []Second{
	{1, 2, [3]int{211, 217, 222}}, {1, 3, [3]int{211, 217, 223}},
	{4, 5, [3]int{212, 217, 226}}, {4, 6, [3]int{212, 217, 229}},
	{7, 8, [3]int{213, 217, 225}}, {7, 9, [3]int{213, 217, 224}},
	{11, 12, [3]int{214, 217, 228}}, {11, 13, [3]int{214, 217, 229}}, {11, 14, [3]int{214, 217, 230}},
	{15, 16, [3]int{215, 217, 226}}, {15, 17, [3]int{215, 217, 227}},
	{19, 20, [3]int{212, 218, 226}}, {19, 21, [3]int{211, 218, 222}},
	{22, 23, [3]int{213, 218, 225}}, {22, 24, [3]int{213, 218, 224}},
	{26, 27, [3]int{214, 218, 228}}, {26, 28, [3]int{214, 218, 230}},
	{29, 30, [3]int{215, 218, 226}},
	{32, 33, [3]int{212, 219, 229}}, {32, 34, [3]int{211, 219, 222}},
	{35, 36, [3]int{213, 219, 225}}, {35, 37, [3]int{213, 219, 224}},
	{39, 40, [3]int{214, 219, 228}}, {39, 41, [3]int{214, 219, 230}},
	{42, 43, [3]int{215, 219, 227}},
	{45, 46, [3]int{211, 220, 223}}, {47, 48, [3]int{211, 220, 222}},
	{50, 51, [3]int{215, 220, 232}}, {50, 52, [3]int{215, 220, 233}},
}
var marks = map[int]int{211: 2627, 212: 2633, 213: 2673, 214: 2674, 215: 2721, 217: 2734, 218: 3140, 219: 3172, 220: 3203, 222: 2762, 223: 3276, 224: 3293, 225: 2809, 226: 2820, 227: 2821, 228: 2840, 229: 3307, 230: 3336, 232: 3390, 233: 2879}
var masters = map[string][]int{
	"ElfHumanFighterChange2": {30109, 30187, 30689, 30849, 30900, 31276, 31321, 31965},
	"ElfHumanWizardChange2":  {30115, 30174, 30176, 30694, 30854, 31331, 31755, 31996},
	"ElfHumanClericChange2":  {30120, 30191, 30857, 30905, 31279, 31328, 31968},
	"DarkElfChange2":         {30195, 30699, 30474, 31324, 30862, 30910, 31285, 31334, 31974, 32096},
	"OrcChange2":             {30513, 30681, 30704, 30865, 30913, 31288, 31326, 31336, 31977},
}

func (r Second) Script() string {
	switch r.Parent {
	case 1, 4, 7, 19, 22:
		return "ElfHumanFighterChange2"
	case 11, 26:
		return "ElfHumanWizardChange2"
	case 15, 29:
		return "ElfHumanClericChange2"
	case 32, 35, 39, 42:
		return "DarkElfChange2"
	case 45, 47, 50:
		return "OrcChange2"
	}
	return ""
}
func (r Second) Proofs() [3]int {
	return [3]int{marks[r.Quests[0]], marks[r.Quests[1]], marks[r.Quests[2]]}
}

// RevisitPage follows the CT0 village masters' onTalk after promotion.
// The caller checks every link against the open page. Numeric transfer
// actions must never be accepted through this read-only path.
func RevisitPage(master, class int, script, action string) string {
	for _, r := range routes {
		if r.Class != class || r.Script() != script || !r.Master(master) {
			continue
		}
		switch class {
		case 5, 20, 46:
			if action == "" {
				return r.Entry()
			}
			if pageName.MatchString(action) {
				return action
			}
		case 33:
			if action == "" {
				return "30474-54.html"
			}
		}
		break
	}
	return ""
}

func Promotion(master, parent, action, level int, bag map[int]int) (Second, bool) {
	if level < 40 {
		return Second{}, false
	}
	for _, r := range routes {
		if r.Parent != parent || !slices.Contains(masters[r.Script()], master) {
			continue
		}
		target := actionClass(r.Script(), action)
		if target != r.Class {
			continue
		}
		for _, id := range r.Proofs() {
			if bag[id] <= 0 {
				return Second{}, false
			}
		}
		return r, true
	}
	return Second{}, false
}

func actionClass(script string, action int) int {
	if script != "DarkElfChange2" {
		return action
	}
	order := [...]int{33, 34, 43, 36, 37, 40, 41}
	if action < 0 || action >= len(order) {
		return -1
	}
	return order[action]
}

func IsAdvanced(class int) bool {
	for _, pair := range classes {
		if pair[0] == class || pair[1] == class {
			return true
		}
	}
	return false
}
func Parent(class int) int {
	for _, r := range routes {
		if class == r.Class {
			return r.Parent
		}
	}
	for _, pair := range classes {
		if class == pair[1] {
			return pair[0]
		}
	}
	return -1
}

// Routes returns only second professions available to this first class.
func Routes(parent int) []Second {
	var out []Second
	for _, r := range routes {
		if r.Parent == parent {
			out = append(out, r)
		}
	}
	return out
}
func (r Second) Master(id int) bool { return slices.Contains(masters[r.Script()], id) }
func (r Second) Entry() string      { return entry[r.Parent] }
func (r Second) Action(a int) bool  { return actionClass(r.Script(), a) == r.Class }
func (r Second) Response(level int, bag map[int]int) string {
	missing := false
	for _, id := range r.Proofs() {
		if bag[id] <= 0 {
			missing = true
		}
	}
	off := 0
	if level >= 40 {
		off += 2
	}
	if missing {
		off++
	}
	if r.Script() == "DarkElfChange2" {
		for i := 0; i < 7; i++ {
			if r.Action(i) {
				return fmt.Sprintf("30474-%02d.html", 26+4*i+(off^1))
			}
		}
	}
	first := map[string]int{"ElfHumanFighterChange2": 40, "ElfHumanClericChange2": 16, "ElfHumanWizardChange2": 22, "OrcChange2": 20}[r.Script()]
	for _, v := range routes {
		if v.Class == r.Class {
			break
		}
		if v.Script() == r.Script() {
			first += 4
		}
	}
	return fmt.Sprintf("%s-%02d.htm", entry[r.Parent][:5], first+off)
}
