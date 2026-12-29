// CT0 AbstractSagaQuest, Q00099 and Q00100. See NOTICE.
package interlude

import (
	"fmt"
	"time"
)

type sagaPath struct {
	profession int32
	masters    [12]int32
	items      [11]int32
	mobs       [3]int32
	positions  [3]point
}

var dwarfSagas = map[int32]sagaPath{
	99:  {117, [12]int32{31594, 31623, 31600, 31600, 31601, 31646, 31649, 31650, 31654, 31655, 31657, 31600}, [11]int32{7080, 7608, 7081, 7514, 7297, 7328, 7359, 7390, 7421, 7452, 7109}, [3]int32{27259, 27248, 27309}, [3]point{{191046, -40640, -3042}, {46066, -36396, -1685}, {46087, -36372, -1685}}},
	100: {118, [12]int32{31592, 31273, 31597, 31597, 31596, 31646, 31648, 31653, 31654, 31655, 31656, 31597}, [11]int32{7080, 7607, 7081, 7515, 7298, 7329, 7360, 7391, 7422, 7453, 7108}, [3]int32{27260, 27249, 27308}, [3]point{{164650, -74121, -2871}, {47429, -56923, -2383}, {47391, -56929, -2370}}},
}

func sagaOwned(q, id int32) bool {
	for i, v := range dwarfSagas[q].items {
		if i != 0 && i != 2 && id == v {
			return true
		}
	}
	return false
}
func (x *dwarfStep) saga() {
	d := dwarfSagas[x.q]
	a, m := d.items, d.mobs
	k := dwarfCond(x.q, x.stage)
	finish := func() { x.finish(6622, 2299404, 0); x.delta[57] = 5000000; x.profession = d.profession }
	switch x.action {
	case "kill":
		switch {
		case k == 6 && x.n >= 27214 && x.n <= 27216:
			switch x.stage {
			case 609:
				x.stage = 7
				x.swap(a[5])
			case 6:
				x.stage = 601
			default:
				x.stage++
			}
		case k == 8 && x.n == m[0]:
			x.stage = 9
			x.swap(a[6])
		case k == 15 && x.n >= 21646 && x.n <= 21651:
			if x.count(a[3]) >= 700 {
				x.delta[a[3]] = -20
				x.spawn = m[1]
			} else {
				x.delta[a[3]] = 1 + int32(x.roll(4))
			}
		case k == 15 && x.n == m[1]:
			x.stage = 16
			x.clear(a[3])
			x.swap(a[8])
		case k == 17 && x.n == m[2]:
			x.stage = 1701
		}
	case "talk":
		if x.n == d.masters[4] && x.stage == 1701 {
			x.page = "4-06.htm"
			return
		}
		if x.n == d.masters[4] && k == 17 {
			x.page = "4-03.htm"
			return
		}
		if x.n == d.masters[0] && k == 20 {
			if x.level >= 76 {
				x.page = "0-09.htm"
				finish()
			} else {
				x.page = "0-010.htm"
			}
			return
		}
		// Each pair lists the current contact and the previous contact's reminder.
		pages := [][4]int{{0, 1, -1, 0}, {2, 1, 0, 4}, {1, 1, 2, 2}, {1, 2, -1, 0}, {2, 3, 1, 4}, {5, 1, 2, 4}, {6, 1, 5, 3}, {6, 2, -1, 0}, {7, 1, 6, 4}, {7, 5, -1, 0}, {3, 1, 7, 7}, {3, 4, -1, 0}, {3, 4, -1, 0}, {8, 1, 3, 6}, {11, 1, 8, 3}, {9, 1, 11, 2}, {9, 2, -1, 0}, {10, 1, 9, 4}, {10, 5, -1, 0}, {0, 6, 10, 7}}
		if k < 0 || int(k) >= len(pages) {
			return
		}
		row := pages[k]
		if k == 3 && x.has(a[0]) {
			row[1] = 3
		}
		if (k == 11 || k == 12) && x.has(a[2]) {
			row[1] = 5
		}
		for i := 0; i <= 2; i += 2 {
			if row[i] >= 0 && x.n == d.masters[row[i]] {
				x.page = fmt.Sprintf("%d-0%d.htm", row[i], row[i+1])
				return
			}
		}
	case "0-1":
		x.page = "0-02.htm"
		if x.level >= 76 {
			x.page = "0-05.htm"
		}
	case "accept":
		if k == 0 && x.level >= 76 {
			x.stage = 1
			x.swap(a[10])
			x.page = "0-03.htm"
		}
	case "0-2":
		if k == 19 && x.has(a[10]) {
			if x.level >= 76 {
				finish()
				x.page = "0-07.htm"
			} else {
				x.clear(a[10])
				x.stage = 20
				x.page = "0-08.htm"
			}
		}
	case "2-1":
		if k == 1 {
			x.stage = 2
			x.page = "2-05.htm"
		}
	case "1-3":
		if k == 2 {
			x.stage = 3
			x.page = "1-05.htm"
		}
	case "1-4":
		if k == 3 {
			x.stage = 4
			x.swap(-a[0], a[1])
			x.page = "1-06.htm"
		}
	case "2-2":
		if k == 4 {
			x.stage = 5
			x.swap(-a[1], a[4])
			x.page = "2-06.htm"
		}
	case "5-1":
		if k == 5 {
			x.stage = 6
			x.swap(-a[4])
			x.page = "5-02.htm"
		}
	case "6-1":
		if k == 7 {
			x.stage = 8
			x.swap(-a[5])
			x.page = "6-03.htm"
		}
	case "7-1":
		if k == 8 {
			x.spawn = m[0]
			x.page = "7-02.htm"
		}
	case "7-2":
		if k == 9 {
			x.stage = 10
			x.swap(-a[6])
			x.page = "7-06.htm"
		}
	case "3-5":
		x.page = "3-07.htm"
	case "3-6", "3-7":
		if k == 10 {
			x.stage = 11
			x.page = "3-02.htm"
			if x.action == "3-7" {
				x.stage = 12
				x.page = "3-03.htm"
			}
		}
	case "3-8":
		if k == 11 || k == 12 {
			x.stage = 13
			x.swap(-a[2], a[7])
			x.page = "3-08.htm"
		}
	case "8-1":
		if k == 13 {
			x.stage = 14
			x.swap(-a[7])
			x.page = "8-02.htm"
		}
	case "11-9":
		if k == 14 {
			x.stage = 15
			x.page = "11-03.htm"
		}
	case "9-1":
		if k == 16 {
			x.stage = 17
			x.swap(-a[8])
			x.page = "9-03.htm"
		}
	case "10-1":
		if k == 17 {
			x.spawn = m[2]
			x.page = "10-02.htm"
		}
	case "4-1":
		if x.stage == 1701 {
			x.page = "4-010.htm"
		}
	case "4-2", "4-3":
		if x.stage == 1701 {
			x.stage = 18
			x.swap(a[9])
			x.page = "4-011.htm"
		}
	case "10-2":
		if k == 18 {
			x.stage = 19
			x.swap(-a[9])
			x.page = "10-06.htm"
		}
	}
}

func (s *play) spawnDwarf(id int32) {
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	for n, end := range w.live {
		if n.dwarfOwner == s.actor.id && n.data.ID == id && now.Before(end) {
			return
		}
	}
	add := func(kind int32, at point, seconds int) {
		d := s.game.dwarves.summons[kind]
		n := s.game.spawnTemporaryLocked(d, at, now.Add(time.Duration(seconds)*time.Second))
		n.dwarfOwner = s.actor.id
		if kind == 20150 || kind == 27248 || kind == 27249 {
			n.hate = map[*participant]int64{s.actor: 999}
		}

	}
	switch id {
	case 20150:
		for _, at := range []point{{140333, -194153, -3138}, {140395, -194147, -3146}, {140304, -194082, -3157}} {
			add(id, at, 200)
		}
	case 30628:
		add(id, point{10098, 157287, -2406}, 300)
	case 27092:
		add(id, position(s.selected), 200)
	default:
		for _, d := range dwarfSagas {
			switch id {
			case d.mobs[0]:
				add(id, d.positions[0], 300)
			case d.mobs[1]:
				add(id, position(s.selected), 600)
			case d.mobs[2]:
				add(id, d.positions[1], 59)
				add(d.masters[4], d.positions[2], 60)
			}
		}
	}
}
