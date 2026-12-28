// Adapted from CT0 0.1.27 Q00406 and Q00407. See NOTICE.
package interlude

import "fmt"

// Only these items belong to the quest. The last entry is the transfer proof.
var elvenItems = map[int32][]int32{
	416: {1616, 1617, 1618, 1619, 1620, 1621, 1622, 1623, 1624, 1625, 1626, 1627, 1628, 1629, 1630, 1631},
	418: {1632, 1633, 1634, 1636, 1637, 1638, 1639, 1640, 1641, 1635},
	417: {1643, 1644, 1645, 1646, 1647, 1648, 1649, 1650, 1651, 1652, 1653, 1654, 1655, 1656, 1657, 8543, 1642},
	414: {1578, 1579, 1580, 1589, 1590, 1591, 8544, 1592},
	415: {1593, 1594, 1595, 1596, 1597, 1598, 1599, 1600, 1601, 1602, 1603, 1604, 1605, 1606, 1607, 1608, 1609, 1610, 1611, 1612, 1613, 1614, 8545, 8546, 1615},
	412: {1253, 1254, 1255, 1256, 1257, 1258, 1259, 1260, 1277, 1278, 1279, 1261},
	413: {1262, 1263, 1264, 1265, 1266, 1267, 1268, 1269, 1270},
	410: {1237, 1238, 1239, 1240, 1241, 1242, 1243, 1244},
	411: {1245, 1246, 1247, 1248, 1250, 1251, 1252},
	408: {1218, 1219, 1220, 1221, 1222, 1223, 1224, 1225, 1226, 1229, 1272, 1273, 1274, 1230},
	409: {1231, 1232, 1233, 1234, 1236, 1275, 1235},
	406: {1202, 1203, 1205, 1206, 1276, 1204},
	407: {1207, 1208, 1209, 1210, 1211, 1212, 1214, 1215, 1216, 1293, 1217},
}

func elvenMob(id int32) bool { return id == 20782 || id == 20053 || id == 27031 }
func elvenNPC(id int32) int32 {
	switch id {
	case 30327, 30317:
		return 406
	case 30328, 30334, 30337, 30426:
		return 407
	}
	return 0
}

func pathLimit(q int32) int32 {
	if q == 416 {
		return 21
	}
	if q == 417 || q == 418 {
		return 12
	}
	if q == 415 {
		return 20
	}
	if q == 414 {
		return 7
	}
	if q == 408 || q == 412 {
		return 1
	}
	if q == 409 || q == 411 || q == 413 {
		return 7
	}
	if q == 407 {
		return 8
	}
	return 6
}
func (s fighterState) elven(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage == 0 {
		id, prof, script := int32(30327), int32(19), elfKnightScript
		if q == 407 {
			id, prof, script = 30328, 22, elfScoutScript
		}
		if e.npc != id {
			return s, ""
		}
		if e.cmd == "Script" {
			return s, "01"
		}
		ask := script + fmt.Sprintf("%d-05.htm", id)
		if e.cmd != ask && (q != 406 || e.cmd != elfKnightScript+"30327-06.htm") {
			return s, ""
		}
		switch {
		case class == prof:
			return s, "02a"
		case class != 18:
			return s, "02"
		case level < 19:
			return s, "03"
		case s.items[len(elvenItems[q])-1] != 0:
			return s, "04"
		case s.items != (pathItems{}):
			return s, ""
		case q == 407:
			s.stage = 1
			s.items[0] = 1
			return s, "05"
		case e.cmd == ask:
			return s, "05"
		default:
			s.stage = 1
			return s, "06"
		}
	}
	if class != 18 {
		return s, ""
	}
	if e.cmd == pathKill {
		if e.roll < 0 || e.roll >= s.elvenChance(q, e.npc) {
			return s, ""
		}
		if q == 406 {
			idx := 2
			if s.stage == 4 {
				idx = 3
			}
			if s.items[idx] < 20 {
				s.items[idx]++
				if s.items[idx] == 20 {
					s.stage++
				}
			}
		} else if s.stage == 2 {
			for j := 1; j <= 4; j++ {
				if s.items[j] == 0 {
					s.items[j] = 1
					if j == 4 {
						s.stage = 3
					}
					break
				}
			}
		} else {
			s.items[9] = 1
			s.stage = 6
		}
		return s, ""
	}
	if q == 406 {
		return s.elvenKnight(e)
	}
	return s.elvenScout(e)
}

func (s fighterState) elvenChance(q, id int32) int {
	if q == 406 {
		if s.stage == 1 {
			switch id {
			case 20035, 20042, 20045, 20051, 20054, 20060:
				return 7
			}
		}
		if s.stage == 4 && id == 20782 && s.items[4] == 1 {
			return 5
		}
	} else {
		if s.stage == 2 && id == 20053 {
			return 10
		}
		if (s.stage == 4 || s.stage == 5) && id == 27031 && s.items[5] == 1 && s.items[6] == 1 {
			return 6
		}
	}
	return 0
}

func (s fighterState) elvenKnight(e pathEvent) (fighterState, string) {
	i := &s.items
	if e.npc == 30317 && s.stage == 3 && e.cmd == elfKnightScript+"30317-02.htm" && i[0] == 1 {
		s.stage = 4
		i[0], i[4] = 0, 1
		return s, "02"
	}
	if e.cmd != "Script" {
		return s, ""
	}
	switch e.npc {
	case 30327:
		switch s.stage {
		case 1:
			if i[2] == 0 {
				return s, "07"
			}
			return s, "08"
		case 2:
			if i[2] == 20 {
				s.stage = 3
				i[0] = 1
				return s, "09"
			}
		case 3, 4, 5:
			return s, "11"
		case 6:
			if i[1] == 1 && i[4] == 1 && i[5] == 0 {
				s = fighterState{}
				s.items[5] = 1
				return s, "10"
			}
		}
	case 30317:
		switch s.stage {
		case 3:
			return s, "01"
		case 4:
			if i[3] == 0 {
				return s, "03"
			}
			return s, "04"
		case 5:
			if i[2] == 20 && i[3] == 20 && i[4] == 1 {
				s.stage = 6
				i[1], i[2], i[3] = 1, 0, 0
				return s, "05"
			}
		case 6:
			return s, "06"
		}
	}
	return s, ""
}
func (s fighterState) elvenScout(e pathEvent) (fighterState, string) {
	i := &s.items
	if e.npc == 30337 && s.stage == 1 && i[0] == 1 {
		switch e.cmd {
		case elfScoutScript + "30337-02.htm":
			return s, "02"
		case elfScoutScript + "30337-03.htm":
			s.stage = 2
			i[0] = 0
			return s, "03"
		}
	}
	if e.cmd != "Script" {
		return s, ""
	}
	switch e.npc {
	case 30328:
		switch s.stage {
		case 1:
			return s, "06"
		case 8:
			if i[8] == 1 && i[10] == 0 {
				s = fighterState{}
				s.items[10] = 1
				return s, "07"
			}
		default:
			return s, "08"
		}
	case 30334:
		if s.stage == 2 {
			return s, "01"
		}
	case 30337:
		switch s.stage {
		case 1:
			return s, "01"
		case 2:
			if i[1] == 0 {
				return s, "04"
			}
			return s, "05"
		case 3:
			if i[1] == 1 && i[2] == 1 && i[3] == 1 && i[4] == 1 {
				s.stage = 4
				clear(i[1:5])
				i[5], i[6] = 1, 1
				return s, "06"
			}
		case 4, 5, 6:
			return s, "09"
		case 7:
			if i[7] == 1 {
				s.stage = 8
				i[7], i[8] = 0, 1
				return s, "07"
			}
		case 8:
			return s, "08"
		}
	case 30426:
		switch s.stage {
		case 4, 5:
			s.stage = 5
			return s, "01"
		case 6:
			if i[5] == 1 && i[6] == 1 && i[9] == 1 {
				s.stage = 7
				i[5], i[6], i[9], i[7] = 0, 0, 0, 1
				return s, "02"
			}
		case 7:
			return s, "04"
		}
	}
	return s, ""
}
func (p *gamePack) hasFighterPath(q int32) bool {
	switch q {
	case 401, 403:
		return p.pathPages != nil
	case 406, 407:
		return p.report.ElvenPaths
	case 408, 409:
		return p.report.ElvenMystics
	case 418:
		return p.report.Artisan
	case 416, 417:
		return p.report.ShamanScavenger
	case 414, 415:
		return p.report.OrcPaths
	case 412, 413:
		return p.report.DarkMystics
	case 410, 411:
		return p.report.DarkFighters
	}
	return false
}
