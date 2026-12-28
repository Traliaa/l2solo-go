// Adapted from CT0 0.1.27 Q00408, Q00409 and ElfHumanWizardChange1. See NOTICE.
package interlude

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

const (
	mageName     = "Q00408_PathOfTheElvenWizard"
	oracleName   = "Q00409_PathOfTheElvenOracle"
	mageScript   = "Script " + mageName + " "
	oracleScript = "Script " + oracleName + " "
	spawnLizards = oracleScript + "spawn_lizards"
	spawnTamil   = oracleScript + "30428-06.htm"
	greenisMenu  = `<html><body>Magister Greenis:<br><a action="bypass Script">What Women Want</a><br><a action="bypass Script Q00408_PathOfTheElvenWizard ruby">Path to an Elven Wizard</a></body></html>`
)

// Rosella keeps condition 1 throughout. The active errand is encoded by
// the invitation or the hunting token, not by an extra journal stage.
type gemTask struct {
	npc, mob                           int32
	invitation, token, trophy, gem     int
	limit                              int32
	odds                               int
	choice, done, sent, hunting, ready string
}

var gemTasks = []gemTask{
	{30157, 20466, 0, 10, 1, 2, 5, 7, "07", "10", "08", "09", "25"},
	{30371, 20019, 4, 11, 5, 3, 5, 4, "14", "13", "15", "16", "26"},
	{30423, 20047, 6, 12, 7, 8, 2, 4, "18", "17", "19", "20", "27"},
}

func mageHunt(id int32) bool  { return id == 20466 || id == 20019 || id == 20047 }
func oracleMob(id int32) bool { return id >= 27032 && id <= 27035 }
func mageNPC(id int32) int32 {
	switch id {
	case 30414, 30157, 30371, 30423:
		return 408
	case 30293, 30424, 30428:
		return 409
	}
	return 0
}

func (s fighterState) mage(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage == 0 {
		if q == 408 {
			if e.npc != 30414 {
				return s, ""
			}
			switch e.cmd {
			case "Script":
				return s, "01"
			case mageScript + "30414-02.htm":
				return s, "02"
			case mageScript + "30414-06.htm":
				switch {
				case class == 26:
					return s, "02a"
				case class != 25:
					return s, "03"
				case level < 19:
					return s, "04"
				case s.items[13] > 0:
					return s, "05"
				case s.items == (pathItems{}):
					s.stage = 1
					s.items[9] = 1
					return s, "06"
				}
			}
		} else if e.npc == 30293 && (e.cmd == "Script" || e.cmd == oracleScript+"30293-05.htm") {
			switch {
			case class == 29:
				return s, "02a"
			case class != 25:
				return s, "02"
			case level < 19:
				return s, "03"
			case s.items[6] > 0:
				return s, "04"
			case e.cmd == "Script":
				return s, "01"
			case s.items == (pathItems{}):
				s.stage = 1
				s.items[0] = 1
				return s, "05"
			}
		}
		return s, ""
	}
	if class != 25 {
		return s, ""
	}
	if q == 409 {
		return s.oracle(e)
	}
	if s.items[9] != 1 {
		return s, ""
	}
	return s.rosella(e)
}

func (s fighterState) rosella(e pathEvent) (fighterState, string) {
	i := &s.items
	for _, g := range gemTasks {
		sent, active := i[g.invitation] == 1, i[g.token] == 1
		if !sent && !active {
			continue
		}
		ready := i[g.trophy] == g.limit
		if e.cmd == pathKill {
			if active && e.npc == g.mob && e.roll >= 0 && e.roll < g.odds && i[g.trophy] < g.limit {
				i[g.trophy]++
			}
			return s, ""
		}
		if e.npc == 30414 && e.cmd == "Script" {
			if sent {
				return s, g.sent
			}
			if ready {
				return s, g.ready
			}
			return s, g.hunting
		}
		if e.npc != g.npc {
			return s, ""
		}
		north := e.npc == 30423
		if sent {
			if north && e.cmd == "Script" {
				i[g.invitation], i[g.token] = 0, 1
				return s, "01"
			}
			if e.cmd == "Script" {
				return s, "01"
			}
			if !north && e.cmd == mageScript+fmt.Sprintf("%d-02.htm", e.npc) {
				i[g.invitation], i[g.token] = 0, 1
				return s, "02"
			}
			return s, ""
		}
		if e.cmd != "Script" {
			return s, ""
		}
		if ready {
			i[g.token], i[g.trophy], i[g.gem] = 0, 0, 1
			if north {
				return s, "03"
			}
			return s, "04"
		}
		if north {
			return s, "02"
		}
		return s, "03"
	}
	if e.npc != 30414 {
		return s, ""
	}
	if e.cmd == "Script" {
		if i[2] == 1 && i[3] == 1 && i[8] == 1 && i[13] == 0 {
			s = fighterState{}
			s.items[13] = 1
			return s, "24"
		}
		return s, "11"
	}
	for _, g := range gemTasks {
		if e.cmd == mageScript+"30414-"+g.choice+".htm" {
			if i[g.gem] != 0 {
				return s, g.done
			}
			i[g.invitation] = 1
			return s, g.choice
		}
	}
	return s, ""
}

func (s fighterState) oracle(e pathEvent) (fighterState, string) {
	i := &s.items
	if i[0] != 1 {
		return s, ""
	}
	if e.cmd == pathKill {
		if s.stage == 2 && e.npc >= 27032 && e.npc <= 27034 {
			s.stage = 3
			i[3] = 1
		}
		if s.stage == 4 && e.npc == 27035 && i[4] == 1 {
			s.stage = 5
			i[5] = 1
		}
		return s, ""
	}
	switch e.npc {
	case 30293:
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			return s, "06"
		case 2, 3:
			return s, "09"
		case 4, 5, 6:
			return s, "07"
		case 7:
			if i[1] == 1 && i[2] == 1 && i[3] == 1 && i[6] == 0 {
				s = fighterState{}
				s.items[6] = 1
				return s, "08"
			}
		}
	case 30424:
		if s.stage == 1 || s.stage == 2 {
			// Allow a new encounter if the server restarted or another player killed the group.
			switch e.cmd {
			case "Script":
				return s, "01"
			case oracleScript + "30424-07.htm":
				return s, "07"
			case oracleScript + "30424-08.htm":
				return s, "08"
			case oracleScript + "30424-09.htm":
				return s, "09"
			case spawnLizards:
				s.stage = 2
				return s, ""
			}
		}
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 3:
			if i[3] == 1 {
				s.stage = 4
				i[4] = 1
				return s, "02"
			}
		case 4:
			return s, "03"
		case 5:
			return s, "06"
		case 6:
			if i[4] == 1 && i[1] == 1 {
				s.stage = 7
				i[4], i[2] = 0, 1
				return s, "04"
			}
		case 7:
			return s, "05"
		}
	case 30428:
		if s.stage == 4 && i[4] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case oracleScript + "30428-02.htm":
				return s, "02"
			case oracleScript + "30428-03.htm":
				return s, "03"
			case spawnTamil:
				return s, "06"
			}
		}
		if e.cmd == "Script" {
			if s.stage == 5 && i[5] == 1 {
				s.stage = 6
				i[5], i[1] = 0, 1
				return s, "04"
			}
			if s.stage > 5 {
				return s, "05"
			}
		}
	}
	return s, ""
}

func pathItemSound(q int32, e pathEvent, before, after fighterState) bool {
	if q == 412 {
		_, trophy, limit := seedHunt(e.npc)
		return e.cmd == pathKill && after.items[trophy] < limit
	}
	if q != 408 {
		return before.stage == after.stage
	}
	for _, g := range gemTasks {
		if e.cmd == pathKill && e.npc == g.mob {
			return after.items[g.trophy] < g.limit
		}
	}
	return false
}
func (s *play) mageKill(id int32) error {
	if s.selected.ClassID != 25 {
		return nil
	}
	if oracleMob(id) {
		return s.fighterEvent(409, pathEvent{id, pathKill, 0}, nil)
	}
	draw := s.pathDraw
	if draw == nil {
		draw = rand.IntN
	}
	return s.fighterEvent(408, pathEvent{id, pathKill, draw(10)}, nil)
}
func (s *play) mageDialog(cmd string) (bool, error) {
	n := s.visible[s.target]
	if n == nil || n.data == nil || !s.ownsCharacter() {
		return false, nil
	}
	id := n.data.ID
	master := s.game.mageMasters[id] != nil && s.selected.ClassID == 25 && strings.HasPrefix(cmd, levianScript)
	q := mageNPC(id)
	if !master {
		if q == 0 || cmd != "Script" && !strings.HasPrefix(cmd, mageScript) && !strings.HasPrefix(cmd, oracleScript) {
			return false, nil
		}
		if id == 30157 && s.count(1218) == 0 && s.count(1272) == 0 || (id == 30424 || id == 30428) && s.journal[226] > 0 {
			return false, nil
		}
	}
	if n.id != s.target || s.pageSource != n || s.serviceNPC() != n || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	if id == 30157 && s.journal[2] > 0 {
		if cmd == "Script" {
			if s.page == greenisMenu {
				return true, s.storyAction(cmd)
			}
			return true, s.showPage(n, greenisMenu)
		}
		if cmd == mageScript+"ruby" && s.page == greenisMenu {
			cmd = "Script"
		}
	}
	if master {
		return true, s.mageTransfer(n, cmd)
	}
	return true, s.fighterEvent(q, pathEvent{npc: id, cmd: cmd}, n)
}
func (s *play) mageTransfer(n *npc, cmd string) error {
	pages := s.game.mageMasters[n.data.ID]
	page := 8
	switch cmd {
	case levianScript:
	case levianScript + " 26", levianScript + " 29":
		class, proof, q := int32(26), int32(1230), 408
		page = 26
		if cmd == levianScript+" 29" {
			class, proof, q, page = 29, 1235, 409, 30
		}
		switch {
		case s.base().level < 20:
			if s.count(proof) == 0 {
				page++
			}
		case s.count(proof) == 0:
			page += 3
		case s.journal[q] != 0:
			return s.send(packet{37})
		default:
			if err := s.promoteFighter(fighterStep{parent: 25, class: class, proofs: []int32{proof}, level: 20, coupon: 8869}); err != nil {
				return s.exchangeResult(err)
			}
			page += 2
		}
	default:
		return s.showPage(n, pages[strings.TrimPrefix(cmd, levianScript+" ")])
	}
	return s.showPage(n, pages[fmt.Sprintf("%d-%02d.htm", n.data.ID, page)])
}
