// Adapted from CT0 0.1.27 Q00115_TheOtherSideOfTruth. See NOTICE.
package interlude

import "time"

// Keep the four visited flags and Java's "talk" flag in the saved stage.
// The client only sees condition 7, including after reconnect.
var iceSculptures = map[int32]int32{32021: 1, 32077: 2, 32078: 4, 32079: 8}

const iceTalk int32 = 16

func (x *dwarfStep) otherTruth() {
	if x.stage < 0 {
		return
	}
	switch x.n {
	case 32020:
		if x.stage == 0 {
			switch {
			case x.level < 53:
				x.page = "32020-00.htm"
			case x.action == "talk":
				x.page = "32020-01.htm"
			case x.action == "32020-02.htm":
				x.stage = 1
			}
			return
		}
		switch x.action {
		case "talk":
			x.page = map[int32]string{1: "32020-03.htm", 2: "32020-04.htm", 3: "32020-05.htm", 4: "32020-11.htm", 5: "32020-13.htm", 6: "32020-14.htm", 9: "32020-15.htm", 10: "32020-17.htm", 11: "32020-20.htm", 12: "32020-18.htm"}[x.stage]
			if x.stage == 5 {
				x.stage = 6
				x.swap(8080)
			} else if x.stage == 12 {
				x.stage = -1
				x.delta[57] = 60044
			}
		case "32020-05.htm":
			if x.stage == 2 {
				x.stage = 3
				x.swap(-8079)
			}
		case "32020-06.htm":
			if x.stage == 2 {
				x.stage = 0
			}
		case "32020-08a.htm":
			if x.stage == 3 {
				x.stage = 0
			}
		case "32020-08.htm", "32020-07a.htm":
			if x.stage == 3 {
				x.stage = 4
			}
		case "32020-12.htm":
			if x.stage == 4 {
				x.stage = 5
			}
		case "32020-16.htm":
			if x.stage == 9 {
				x.stage = 10
				x.swap(-8082)
			}
		case "32020-18.htm", "32020-19.htm":
			if x.stage == 10 {
				if x.action == "32020-18.htm" && x.has(8081) {
					x.stage = -1
					x.delta[57] = 115673
					x.xp, x.sp = 493595, 40442
				} else {
					x.stage = 11
					x.page = "32020-19.htm"
				}
			}
		}
	case 32018:
		if x.action == "talk" {
			x.page = map[int32]string{1: "32018-01.htm", 2: "32018-02.htm", 6: "32018-03.htm", 7: "32018-05.htm"}[dwarfCond(115, x.stage)]
			if x.stage == 1 {
				x.stage = 2
				x.swap(8079)
			}
		} else if x.action == "32018-04.htm" && x.stage == 6 {
			x.stage = 7
			x.swap(-8080)
		}
	case 32022:
		if x.action == "talk" {
			if x.stage == 8 {
				x.page = "32022-01.htm"
			} else if x.stage == 9 {
				x.page = "32022-03.htm"
			}
		} else if x.action == "32022-02.htm" && x.stage == 8 {
			x.stage, x.spawn = 9, 32019
			x.swap(8082)
		}
	default:
		if bit := iceSculptures[x.n]; bit != 0 {
			x.iceSculpture(bit)
		}
	}
}

func (x *dwarfStep) iceSculpture(bit int32) {
	if dwarfCond(115, x.stage) != 7 {
		if x.action == "talk" {
			switch x.stage {
			case 8:
				x.page = "Sculpture-04.htm"
			case 11:
				x.page = "Sculpture-07.htm"
				x.stage = 12
				x.swap(8081)
			case 12:
				x.page = "Sculpture-08.htm"
			}
		}
		return
	}
	flags := max(x.stage-700, 0)
	if x.action == "talk" {
		switch {
		case flags&bit != 0:
			x.page = "Sculpture-02.htm"
		case bit >= 4:
			x.page = "Sculpture-01.htm"
			x.stage = 700 + (flags | bit)
		case flags&iceTalk != 0:
			x.page = "Sculpture-06.htm"
		default:
			x.page = "Sculpture-03.htm"
		}
		return
	}
	if bit >= 4 || flags&bit != 0 {
		return
	}
	if flags&iceTalk == 0 {
		if x.action == "Sculpture-04.htm" || x.action == "Sculpture-05.htm" {
			if x.action == "Sculpture-04.htm" {
				flags |= iceTalk
			}
			x.page = "Sculpture-05.htm"
			x.stage = 700 + (flags | bit)
		}
	} else if x.action == "Sculpture-04a.htm" {
		x.page = "Sculpture-04.htm"
		x.stage, x.spawn = 8, 32019
		// CT0 checks both flags even though picking up the first clue sets one.
		if flags&3 == 0 {
			x.swap(8081)
		}
	}
}

func (g *Game) suspiciousMan(stage int32, now time.Time) {
	at, first, second := point{117890, -126478, -2584}, 1, 2
	if stage == 9 {
		at, first, second = point{104562, -107598, -3688}, 0, 3
	}
	w := &g.spirits
	end := now.Add(4 * time.Second)
	w.mu.Lock()
	n := g.spawnTemporaryLocked(g.dwarves.summons[32019], at, end)
	w.mu.Unlock()
	say := func(i int) {
		g.broadcast(nil, at, packet{2}.ints(n.id, 0, 1000000+n.data.ID).text(g.dwarves.forestLines[115][i]))
	}
	say(first)
	time.AfterFunc(3700*time.Millisecond, func() {
		w.mu.Lock()
		live := time.Now().Before(w.live[n])
		w.mu.Unlock()
		if live {
			say(second)
		}
	})
}
