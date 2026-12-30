// Adapted from CT0 0.1.27 Q00111_ElrokianHuntersProof. See NOTICE.
package interlude

type elrokianDrop struct {
	item    int32
	percent int
}

var elrokianDrops = map[int32]elrokianDrop{
	22196: {8768, 51}, 22197: {8768, 51}, 22198: {8768, 51}, 22218: {8768, 25},
	22200: {8770, 66}, 22201: {8770, 33}, 22202: {8770, 66}, 22219: {8770, 33},
	22203: {8771, 65}, 22204: {8771, 32}, 22205: {8771, 66}, 22220: {8771, 32},
	22208: {8772, 50}, 22209: {8772, 50}, 22210: {8772, 50}, 22221: {8772, 49},
}

// The script never writes memoState. Use its explicit isCond checks
// and distinguish the diary from the three parts by item ID.
func (d elrokianDrop) limit(stage int32) int32 {
	if stage == 4 && d.item == 8768 {
		return 50
	}
	if stage == 10 && d.item >= 8770 && d.item <= 8772 {
		return 10
	}
	return 0
}

func (s *play) elrokianKill(n *npc, d elrokianDrop) error {
	c := s.weightedRecipient(n, func(a *participant) *sealRun { return a.elrokian.Load() })
	if c.run == nil {
		return nil
	}
	limit := d.limit(c.run.stage)
	if limit == 0 || s.pathRoll(100) >= d.percent {
		return nil
	}
	return s.collectQuest(c, 111, d.item, c.run.stage, limit)
}

func partsComplete(parts [3]int32) bool {
	return parts[0] >= 10 && parts[1] >= 10 && parts[2] >= 10
}

func (x *dwarfStep) huntersProof() {
	if x.stage < 0 {
		return
	}
	if x.stage == 0 {
		if x.n != 32113 {
			return
		}
		switch {
		case x.level < 75:
			x.page = "32113-000.htm"
		case x.action == "talk":
			x.page = "32113-001.htm"
		case x.action == "32113-002.htm":
			x.stage = 1
		}
		return
	}
	switch x.n {
	case 32113:
		if x.action == "talk" {
			x.page = map[int32]string{1: "32113-002.htm", 2: "32113-002.htm", 3: "32113-003.htm", 4: "32113-009.htm", 5: "32113-010.htm"}[x.stage]
		} else if x.stage == 3 && x.action == "32113-009.htm" {
			x.stage = 4
		} else if x.stage == 5 && x.action == "32113-018.htm" {
			x.clear(8768)
			x.swap(8769)
			x.stage = 6
		}
	case 32114:
		if x.action == "talk" {
			if x.stage == 1 {
				x.stage = 2
			}
			x.page = "32114-001.htm"
		}
	case 32115:
		switch x.action {
		case "talk":
			x.page = map[int32]string{2: "32115-001.htm", 3: "32115-002.htm", 8: "32115-003.htm", 9: "32115-004.htm", 10: "32115-006.htm", 11: "32115-007.htm"}[x.stage]
			if x.stage == 11 {
				x.clear(8770, 8771, 8772)
				x.swap(8773)
				x.stage = 12
			}
		case "32115-002.htm":
			if x.stage == 2 {
				x.stage = 3
			}
		case "32115-004.htm":
			if x.stage == 8 {
				x.stage = 9
			}
		case "32115-006.htm":
			if x.stage == 9 {
				x.stage = 10
			}
		}
	case 32116:
		switch x.action {
		case "talk":
			switch {
			case x.stage < 6:
				x.page = "32116-008.htm"
			case x.stage == 6:
				x.page = "32116-001.htm"
				if x.has(8769) {
					x.swap(-8769)
				}
			case x.stage == 7:
				x.page = "32116-004.htm"
			case x.stage == 12:
				x.page = "32116-006.htm"
			}
		case "32116-003.htm":
			if x.stage == 6 {
				x.stage = 7
			}
		case "32116-005.htm":
			if x.stage == 7 {
				x.stage = 8
			}
		case "32116-007.htm":
			if x.stage == 12 && x.has(8773) {
				x.stage = -1
				x.delta[8763], x.delta[8764], x.delta[57] = 1, 100, 1022636
			}
		}
	}
}
