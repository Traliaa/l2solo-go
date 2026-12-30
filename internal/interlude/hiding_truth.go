// Adapted from CT0 Living Worlds 0.1.27 Q00025. See NOTICE.
package interlude

import "time"

// Dialogue-only links are authorized against the displayed page in dwarfDialog.
func (x *dwarfStep) hidingTruth() {
	if x.action == "talk" {
		x.hidingTalk()
		return
	}
	switch x.action {
	case "31349-02.htm":
		if x.stage == 0 && x.level >= 66 && x.forest.prequel {
			x.stage = 1
		}
	case "31349-03.htm":
		if x.stage >= 1 && x.stage <= 3 {
			if x.has(7156) {
				x.page = "31349-05.htm"
			} else {
				x.stage = 2
			}
		}
	case "31349-10.htm":
		if (x.stage == 1 || x.stage == 3) && x.has(7156) {
			x.stage = 4
		}
	case "31348-02.htm":
		if x.stage == 4 {
			x.clear(7156)
		}
	case "31348-07.htm":
		if x.stage == 4 && !x.has(7156) {
			x.swap(7157)
			x.stage = 5
		}
	case "31522-04.htm":
		if x.stage == 5 && x.has(7157) {
			x.stage = 6
		}
	case "31535-03.htm":
		switch x.stage {
		case 6, 7:
			// Retry after timeout or relog. Never create two live guardians.
			if x.has(7157) {
				x.stage, x.spawn = 7, 27218
			}
		case 8:
			x.page = "31535-04.htm"
		}
	case "kill":
		if x.n == 27218 && x.stage == 7 && !x.has(7158) {
			x.stage = 8
			x.swap(7158)
		}
	case "31535-05.htm":
		if x.stage == 8 && x.has(7157, 7158) {
			x.clear(7157)
			// The contract is not registered for cleanup on abort.
			if !x.has(7066) {
				x.swap(7066)
			}
			x.stage = 9
		}
	case "31532-02.htm":
		if x.stage == 10 {
			x.clear(7066)
		}
	case "31532-06.htm":
		if x.stage == 10 && !x.has(7066) {
			x.stage = 11
		}
	case "31531-02.htm":
		if x.stage == 11 || x.stage == 12 {
			x.stage, x.spawn = 12, 31536
		}
	case "31532-18.htm":
		if x.stage == 14 {
			x.stage = 15
		}
	case "31522-12.htm":
		if x.stage == 15 {
			x.stage = 16
		}
	case "31348-10.htm":
		if x.stage == 16 {
			x.clear(7158)
		}
	case "31348-15.htm", "31348-16.htm":
		if x.stage == 16 && !x.has(7158) {
			x.stage = 17
			if x.action == "31348-16.htm" {
				x.stage = 18
			}
		}
	case "31532-20.htm", "31522-15.htm":
		if x.stage == 17 && x.n == 31532 && x.action == "31532-20.htm" {
			x.swap(905, 905)
		} else if x.stage == 18 && x.n == 31522 && x.action == "31522-15.htm" {
			x.swap(936)
		} else {
			return
		}
		x.swap(874)
		x.clear(7063)
		// Java exitQuest(true, true) permits a new run, not another turn-in.
		x.stage, x.repeatAward, x.xp, x.sp = 0, true, 572277, 53750
	}
}

func (x *dwarfStep) hidingTalk() {
	x.page = ""
	switch x.n {
	case 31349:
		switch x.stage {
		case 0:
			x.page = "31349-00.htm"
			if x.forest.prequel && x.level >= 66 {
				x.page = "31349-01.htm"
			}
		case 1:
			x.page = "31349-02.htm"
		case 2, 3:
			x.page = "31349-04.htm"
		case 4:
			x.page = "31349-10.htm"
		}
	case 31522:
		switch x.stage {
		case 2:
			if !x.has(7156) {
				x.swap(7156)
			}
			x.stage, x.page = 3, "31522-01.htm"
		case 3:
			x.page = "31522-02.htm"
		case 5:
			x.page = "31522-03.htm"
		case 6:
			x.page = "31522-04.htm"
		case 9, 10:
			x.stage, x.page = 10, "31522-05.htm"
		case 15:
			x.page = "31522-06.htm"
		case 16:
			x.page = "31522-13.htm"
		case 17:
			x.page = "31522-16.htm"
		case 18:
			x.page = "31522-14.htm"
		}
	case 31348:
		x.page = map[int32]string{4: "31348-01.htm", 5: "31348-08.htm", 16: "31348-09.htm", 17: "31348-17.htm", 18: "31348-18.htm"}[x.stage]
	case 31533, 31534:
		if x.stage == 6 {
			x.page = "31533-01.htm"
			if x.n == 31534 {
				x.page = "31534-01.htm"
			}
		}
	case 31535:
		if x.stage >= 6 && x.stage <= 8 {
			x.page = "31535-01.htm"
		} else if x.stage == 9 {
			x.page = "31535-06.htm"
		}
	case 31532:
		switch x.stage {
		case 10:
			x.page = "31532-01.htm"
		case 11, 12:
			x.page = "31532-06.htm"
		case 13:
			if x.has(7155) {
				x.stage, x.page = 14, "31532-07.htm"
				x.clear(7155)
			}
		case 14:
			x.page = "31532-08.htm"
		case 15:
			x.page = "31532-18.htm"
		case 17:
			x.page = "31532-19.htm"
		case 18:
			x.page = "31532-21.htm"
		}
	case 31531:
		switch x.stage {
		case 11, 12:
			x.page = "31531-01.htm"
		case 13:
			x.page = "31531-03.htm"
		}
	case 31536:
		if x.stage == 12 && !x.has(7155) {
			x.swap(7155)
			x.stage, x.page = 13, "31536-01.htm"
		}
	}
}

func (s *play) spawnHiding(id int32) {
	w := &s.game.spirits
	now := time.Now()
	w.mu.Lock()
	if now.Before(w.live[s.hidingNPC]) {
		w.mu.Unlock()
		return
	}
	at, lifetime := point{60104, -35820, -664}, 20*time.Second
	if id == 27218 {
		at, lifetime = point{59712, -47568, -2712}, 300*time.Second
	}
	n := s.game.spawnTemporaryLocked(s.game.dwarves.summons[id], at, now.Add(lifetime))
	n.dwarfOwner = s.actor.id
	n.heading = -1
	if id == 27218 {
		n.hate = map[*participant]int64{s.actor: 999}
	}
	s.hidingNPC = n
	w.mu.Unlock()
	if id == 27218 {
		s.forestSpeech(n, 25, 0)
	}
}

func (s *play) endHiding() {
	if n := s.hidingNPC; n != nil {
		s.game.spirits.claim(n, time.Now())
		s.hidingNPC = nil
	}
}
