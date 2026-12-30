// Adapted from CT0 Living Worlds 0.1.27 Q00019 and Q00020. See NOTICE.
package interlude

import "fmt"

const (
	tunatun          = 31537
	youngMeat        = 7547
	jewelOfInnocence = 7185
)

func validateFarmPages(q dwarfQuest, pages map[string]string) error {
	required := []string{"31302-01.htm", "31302-02.htm", "31302-03.htm", "31537-01.htm", "31537-02.htm"}
	links := [][2]string{{"31302-00.htm", "31302-01.htm"}, {"31537-00.htm", "019_finish"}}
	if q.id == 20 {
		required = nil
		links = nil
		for i := 1; i <= 12; i++ {
			required = append(required, fmt.Sprintf("31537-%02d.htm", i))
		}
		for _, pair := range [][2]int{{1, 3}, {3, 4}, {4, 5}, {4, 6}, {5, 7}, {6, 7}, {7, 8}, {8, 9}, {11, 12}} {
			links = append(links, [2]string{required[pair[0]-1], required[pair[1]-1]})
		}
	}
	for _, name := range required {
		if pages[name] == "" {
			return fmt.Errorf("missing quest %d page %s", q.id, name)
		}
	}
	for _, edge := range links {
		if !hasBypass(pages[edge[0]], "Script "+q.name+" "+edge[1]) {
			return fmt.Errorf("quest %d missing link %s to %s", q.id, edge[0], edge[1])
		}
	}
	return nil
}

func (x *dwarfStep) pastureland() {
	x.page = ""
	switch x.n {
	case vladimir:
		switch {
		case x.stage == 1 && x.action == "talk":
			x.page = "31302-02.htm"
		case x.stage != 0:
			return
		case x.level < 63:
			x.page = "31302-03.htm"
		case x.action == "talk":
			x.page = "31302-00.htm"
		case x.action == "31302-01.htm" && !x.has(youngMeat):
			x.stage, x.page = 1, x.action
			x.delta[youngMeat] = 1
		}
	case tunatun:
		if x.stage != 1 {
			return
		}
		switch x.action {
		case "talk":
			x.page = "31537-00.htm"
		case "019_finish":
			if !x.has(youngMeat) {
				x.page = "31537-02.htm"
				return
			}
			x.stage, x.page = -1, "31537-01.htm"
			x.delta[57] = 30000
		}
	}
}

func (x *dwarfStep) bringUpWithLove() {
	x.page = ""
	if x.n != tunatun {
		return
	}
	switch x.stage {
	case 0:
		if x.level < 65 {
			x.page = "31537-02.htm"
			return
		}
		switch x.action {
		case "talk":
			x.page = "31537-01.htm"
		case "31537-03.htm", "31537-04.htm", "31537-05.htm", "31537-06.htm", "31537-07.htm", "31537-08.htm":
			x.page = x.action
		case "31537-09.htm":
			x.stage, x.page = 1, x.action
		}
	case 1:
		if x.action == "talk" {
			x.page = "31537-10.htm"
		}
	case 2:
		switch x.action {
		case "talk":
			x.page = "31537-11.htm"
		case "31537-12.htm":
			// Java checks the condition on talk and removes all jewels on exit.
			x.stage, x.page = -1, x.action
			x.delta[57] = 68500
		}
	}
}
