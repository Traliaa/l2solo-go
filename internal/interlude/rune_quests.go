// Adapted from Living Worlds CT0 0.1.27 quests 15 through 18. See NOTICE.
package interlude

import "fmt"

const (
	vladimir        = 31302
	hierarch        = 31517
	mysteriousNecro = 31518
	firstEvilAltar  = 31512
	lastEvilAltar   = 31516
	sealCrystal     = 7167
	saintBlood      = 7168
	firstSaintAltar = 31508
	lastSaintAltar  = 31511
	donal           = 31314
	daisy           = 31315
	abercrombie     = 31555
	supplyBox       = 7245
)

func validateRunePages(q dwarfQuest, pages map[string]string) error {
	required := []string{"31302-00a.htm", "31302-01a.htm", "31518-01a.htm"}
	links := map[string]string{"31302-00.htm": "31302-01.htm", "31518-00.htm": "31518-01.htm", "31517-00.htm": "31517-01.htm"}
	switch q.id {
	case 16:
		required = []string{"31517-0a.htm", "31517-3.htm", "31517-3a.htm", "31517-4.htm", "altar_nocrystal.htm"}
		links = map[string]string{"31517-0.htm": "31517-1.htm", "31517-1.htm": "31517-2.htm"}
		for id := firstEvilAltar; id <= lastEvilAltar; id++ {
			links[fmt.Sprintf("%d-0.htm", id)] = fmt.Sprintf("%d-1.htm", id)
			required = append(required, fmt.Sprintf("%d-2.htm", id))
		}
	case 17:
		required = []string{"31517-03.htm", "31517-05.htm", "31517-06.htm", "31517-07.htm"}
		links = map[string]string{"31517-01.htm": "31517-02.htm", "31517-02.htm": "31517-04.htm"}
		for id := firstSaintAltar; id <= lastSaintAltar; id++ {
			links[fmt.Sprintf("%d-01.htm", id)] = fmt.Sprintf("%d-02.htm", id)
			required = append(required, fmt.Sprintf("%d-03.htm", id), fmt.Sprintf("%d-04.htm", id))
		}
	case 18:
		required = []string{"31314-02.htm", "31314-04.htm", "31315-03.htm"}
		links = map[string]string{"31314-01.htm": "31314-03.htm", "31315-01.htm": "31315-02.htm", "31555-01.htm": "31555-02.htm"}
	}
	for from, to := range links {
		if !hasBypass(pages[from], "Script "+q.name+" "+to) {
			return fmt.Errorf("quest %d missing link from %s to %s", q.id, from, to)
		}
		required = append(required, to)
	}
	for _, name := range required {
		if pages[name] == "" {
			return fmt.Errorf("quest %d missing %s", q.id, name)
		}
	}
	return nil
}

func (x *dwarfStep) sweetWhispers() {
	x.page = ""
	switch x.n {
	case vladimir:
		if x.stage == 0 {
			if x.level < 60 {
				x.page = "31302-00a.htm"
			} else if x.action == "talk" {
				x.page = "31302-00.htm"
			} else if x.action == "31302-01.htm" {
				x.stage, x.page = 1, x.action
			}
		} else if x.action == "talk" {
			x.page = "31302-01a.htm"
		}
	case mysteriousNecro:
		if x.stage == 1 {
			switch x.action {
			case "talk":
				x.page = "31518-00.htm"
			case "31518-01.htm":
				x.stage, x.page = 2, x.action
			}
		} else if x.stage == 2 && x.action == "talk" {
			x.page = "31518-01a.htm"
		}
	case hierarch:
		if x.stage == 2 {
			switch x.action {
			case "talk":
				x.page = "31517-00.htm"
			case "31517-01.htm":
				x.stage, x.page, x.xp = -1, x.action, 60217
			}
		}
	}
}

func (x *dwarfStep) comingDarkness() {
	x.page = ""
	if x.n == hierarch {
		switch {
		case x.stage == 0:
			if x.level < 62 {
				x.page = "31517-0a.htm"
				return
			}
			switch x.action {
			case "talk":
				x.page = "31517-0.htm"
			case "31517-1.htm":
				x.page = x.action
			case "31517-2.htm":
				if !x.has(sealCrystal) {
					x.stage, x.page = 1, x.action
					x.delta[sealCrystal] = 5
				}
			}
		case x.action != "talk":
			return
		case x.stage == 6:
			x.stage, x.page, x.xp = -1, "31517-4.htm", 221958
		case x.has(sealCrystal):
			x.page = "31517-3.htm"
		default:
			x.stage, x.page = 0, "31517-3a.htm"
		}
		return
	}
	if x.n < firstEvilAltar || x.n > lastEvilAltar {
		return
	}
	order := x.n - firstEvilAltar + 1
	if x.action == "talk" {
		switch {
		case x.stage > order:
			x.page = fmt.Sprintf("%d-2.htm", x.n)
		case x.stage == order && !x.has(sealCrystal):
			x.page = "altar_nocrystal.htm"
		case x.stage == order:
			x.page = fmt.Sprintf("%d-0.htm", x.n)
		}
	} else if x.stage == order && x.action == fmt.Sprintf("%d-1.htm", x.n) {
		// Java checks the crystal when opening the page. A valid click
		// advances the stage even if takeItems finds the stack gone.
		if x.has(sealCrystal) {
			x.swap(-sealCrystal)
		}
		x.stage++
		x.page = x.action
	}
}

func (x *dwarfStep) lightAndDarkness() {
	x.page = ""
	if x.n == hierarch {
		switch {
		case x.stage == 0:
			switch {
			case x.level < 61:
				x.page = "31517-03.htm"
			case x.action == "talk":
				x.page = "31517-01.htm"
			case x.action == "31517-02.htm":
				x.page = x.action
			case x.action == "31517-04.htm" && !x.has(saintBlood):
				x.stage, x.page = 1, x.action
				x.delta[saintBlood] = 4
			}
		case x.action != "talk":
			return
		case x.stage == 5:
			x.stage, x.page, x.xp = -1, "31517-07.htm", 105527
		case x.has(saintBlood):
			x.page = "31517-05.htm"
		default:
			x.stage, x.page = 0, "31517-06.htm"
		}
		return
	}
	if x.n < firstSaintAltar || x.n > lastSaintAltar {
		return
	}
	order := x.n - firstSaintAltar + 1
	switch {
	case x.action == "talk" && x.stage > order:
		x.page = fmt.Sprintf("%d-04.htm", x.n)
	case x.stage != order:
		return
	case x.action == "talk":
		x.page = fmt.Sprintf("%d-01.htm", x.n)
	case x.action == fmt.Sprintf("%d-02.htm", x.n):
		if !x.has(saintBlood) {
			x.page = fmt.Sprintf("%d-03.htm", x.n)
			return
		}
		x.swap(-saintBlood)
		x.stage++
		x.page = x.action
	}
}

func (x *dwarfStep) goldenRam() {
	x.page = ""
	switch x.n {
	case donal:
		switch {
		case x.stage > 0 && x.action == "talk":
			x.page = "31314-04.htm"
		case x.stage != 0:
			return
		case x.level < 66:
			x.page = "31314-02.htm"
		case x.action == "talk":
			x.page = "31314-01.htm"
		case x.action == "31314-03.htm":
			x.stage, x.page = 1, x.action
		}
	case daisy:
		switch {
		case x.stage == 1 && x.action == "talk":
			x.page = "31315-01.htm"
		case x.stage == 1 && x.action == "31315-02.htm" && !x.has(supplyBox):
			x.stage, x.page = 2, x.action
			x.delta[supplyBox] = 1
		case x.stage == 2 && x.action == "talk":
			x.page = "31315-03.htm"
		}
	case abercrombie:
		if x.stage != 2 {
			return
		}
		switch x.action {
		case "talk":
			x.page = "31555-01.htm"
		case "31555-02.htm":
			// Java rewards condition 2 even when takeItems finds no box.
			// Quest cleanup consumes any remaining supply box in this transaction.
			x.stage, x.page, x.xp = -1, x.action, 50000
			x.delta[57] = 15000
		}
	}
}
