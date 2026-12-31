package interlude

import (
	"fmt"
	"time"
)

// XML slot order is stable within a visit. Gates 2..5 lead to waves 3,4,5,7.
// Wave six starts automatically, eight follows the Shadow's death.
var tombLateBoxes = [4][3]point{
	{{185681, -85573, -7216}, {187498, -85566, -7216}, {189306, -85571, -7216}},
	{{183960, -88964, -7216}, {185792, -88966, -7216}, {187625, -88953, -7216}},
	{{173208, -82085, -7216}, {173191, -80290, -7216}, {173198, -78465, -7216}},
	{{175608, -78268, -7216}, {175588, -76472, -7216}, {175594, -74655, -7216}},
}

type tombWaves struct {
	Wave            int
	FifthCheck      int64
	Gates           [6]int64
	Started         [9]int64
	Dead            [9]uint64
	Victim, Boss    [3]int32
	Key             [3]int32
	Taken           bool
	ExecutionerDead bool
}

func (d *dwarfPack) validateWaves(i int) error {
	sizes := [9]int{3: 26, 4: 22, 5: 35, 6: 23, 7: 1, 8: 58}
	if i >= 2 {
		sizes[3] = 25
		sizes[8] = 60
	}
	for _, p := range tombLateBoxes[i] {
		if !d.sepulchers[i].includes(p) {
			return fmt.Errorf("invalid late chest in hall %d", i+1)
		}
	}
	for w := 3; w <= 8; w++ {
		rows := d.waves[i][w]
		if len(rows) != sizes[w] {
			return fmt.Errorf("invalid wave %d size in hall %d", w, i+1)
		}
		counts := map[int32]int{}
		for _, v := range rows {
			counts[v.ID]++
		}
		if w == 3 && counts[18150] != 1 || w == 4 && (counts[18177] != 1 || counts[18196] != 1 || counts[18197] != 1 || counts[18198] != 1 || counts[18199] != 1) || w == 6 && counts[18212] != 1 || w == 7 && sepulcherGoblet(rows[0].ID) != 7256+int32(i) || w == 8 && counts[18256] != sizes[w] {
			return fmt.Errorf("invalid wave %d in hall %d", w, i+1)
		}
	}
	return nil
}

func (st tombRecord) unlock(slot int, now time.Time) (tombRecord, error) {
	w := &st.Late
	if slot == 1 && st.Second.GateUntil == 0 {
		if !st.Taken {
			return st, errNoTombKey
		}
		st.Second.GateUntil = now.Add(15 * time.Second).UnixMilli()
		return st, nil
	}
	if slot < 2 || slot > 5 || w.Gates[slot] != 0 || w.Wave != [6]int{2: 0, 3: 3, 4: 4, 5: 6}[slot] {
		return st, errRefused
	}
	if slot == 2 && !st.Second.Taken || slot > 2 && !w.Taken {
		return st, errNoTombKey
	}
	w.Gates[slot] = now.Add(15 * time.Second).UnixMilli()
	w.Wave = [6]int{2: 3, 3: 4, 4: 5, 5: 7}[slot]
	w.Taken = false
	w.Key = [3]int32{}
	if slot == 5 {
		w.Started[7] = now.UnixMilli()
	}
	return st, nil
}

func (r *tombRoom) lateTransition(n *npc, now time.Time) (tombRecord, bool) {
	next := r.state
	w := &next.Late
	at := n.location()
	pos := [3]int32{at.x, at.y, at.z}
	switch {
	case n == r.box && w.Wave <= 5 && w.Started[w.Wave] == 0:
		w.Started[w.Wave] = now.UnixMilli()
	case n == r.key && w.Key != [3]int32{} && !w.Taken:
		w.Taken = true
	case n == r.executioner && w.Wave == 3 && !w.ExecutionerDead:
		w.ExecutionerDead = true
		w.Key = pos
	default:
		for wave := 3; wave <= w.Wave; wave++ {
			for i, m := range r.lateMobs[wave] {
				if n != m {
					continue
				}
				bit := uint64(1) << i
				if w.Dead[wave]&bit != 0 || n.data.ID == 18232 && now.UnixMilli() < w.Started[wave]+300000 {
					return next, false
				}
				w.Dead[wave] |= bit
				if wave == 5 && w.Dead[5] == (1<<35)-1 {
					elapsed := now.UnixMilli() - w.Started[5]
					w.FifthCheck = w.Started[5] + max(1, (elapsed+4999)/5000)*5000
				}
				switch n.data.ID {
				case 18150:
					w.Victim = pos
				case 18177, 18212:
					w.Key = pos
				case 25346, 25342, 25339, 25349:
					w.Boss = pos
					w.Wave = 8
					w.Started[8] = now.UnixMilli()
				}
				return next, true
			}
		}
		return next, false
	}
	return next, true
}

func (g *Game) syncLate(r *tombRoom, spawn func(int32, point, int32) *npc) {
	w := r.state.Late
	if w.Started[w.Wave] == 0 && r.box == nil {
		heading := int32(32768)
		if r.hall >= 2 {
			heading = 49152
		}
		r.box = spawn(31468, tombLateBoxes[r.hall][w.Wave-3], heading)
	}
	for wave := 3; wave <= w.Wave; wave++ {
		if w.Started[wave] == 0 {
			continue
		}
		for i, v := range g.dwarves.waves[r.hall][wave] {
			if w.Dead[wave]&(1<<i) != 0 || r.lateMobs[wave][i] != nil {
				continue
			}
			n := spawn(v.ID, v.at(), v.Heading)
			if v.ID == 18232 {
				n.tombFrozen = w.Started[wave] + 300000
			}
			r.lateMobs[wave][i] = n
		}
	}
	if p := w.Victim; p != [3]int32{} && !w.ExecutionerDead && r.executioner == nil {
		r.executioner = spawn(18158, point{p[0], p[1], p[2]}, 0)
	}
	if p := w.Key; p != [3]int32{} && !w.Taken && r.key == nil {
		r.key = spawn(31467, point{p[0], p[1], p[2]}, 0)
	}
	if p := w.Boss; p != [3]int32{} && r.ghost == nil {
		r.ghost = spawn(31452, point{p[0], p[1], p[2]}, 0)
	}
}

func (st tombRecord) validLate(end time.Time, d *dwarfPack, i int) bool {
	w := st.Late
	if w.Wave == 0 {
		return w == (tombWaves{})
	}
	if w.Wave < 3 || w.Wave > 8 || !st.Second.Taken || w.Gates[0] != 0 || w.Gates[1] != 0 {
		return false
	}
	prior := st.Second.GateUntil - 15000
	for slot, stage := range []int{3, 4, 5, 7} {
		gate := w.Gates[slot+2]
		if stage > w.Wave {
			if gate != 0 {
				return false
			}
			continue
		}
		if gate-15000 < prior || gate-15000 >= end.UnixMilli() {
			return false
		}
		prior = gate - 15000
	}
	if (w.FifthCheck != 0) != (w.Dead[5] == (1<<35)-1) || w.FifthCheck != 0 && (w.FifthCheck < w.Started[5]+5000 || w.FifthCheck > end.UnixMilli()+5000) {
		return false
	}
	var victim, foreman, archon, boss bool
	for wave := 0; wave <= 8; wave++ {
		t := w.Started[wave]
		if wave < 3 || wave > w.Wave || t == 0 {
			if t != 0 || w.Dead[wave] != 0 || wave >= 3 && wave <= w.Wave && (wave < w.Wave || wave > 5) {
				return false
			}
			continue
		}
		rows := d.waves[i][wave]
		if len(rows) == 0 || len(rows) > 60 || w.Dead[wave]>>len(rows) != 0 || t < st.Opens || t >= end.UnixMilli() || t < w.Started[wave-1] {
			return false
		}
		for slot, v := range rows {
			if w.Dead[wave]&(1<<slot) == 0 {
				continue
			}
			switch v.ID {
			case 18150:
				victim = true
			case 18177:
				foreman = true
			case 18212:
				archon = true
			case 25339, 25342, 25346, 25349:
				boss = true
			}
		}
	}
	if victim != (w.Victim != [3]int32{}) || w.ExecutionerDead && !victim || w.Wave >= 4 && !w.ExecutionerDead || w.Wave >= 5 && !foreman || w.Wave >= 6 && w.Dead[5] != (1<<35)-1 || w.Wave >= 7 && !archon || boss != (w.Wave == 8) || boss != (w.Boss != [3]int32{}) {
		return false
	}
	hasKey := w.Wave == 3 && w.ExecutionerDead || w.Wave == 4 && foreman || w.Wave == 6 && archon
	if hasKey != (w.Key != [3]int32{}) || w.Taken && !hasKey {
		return false
	}
	for _, v := range [][3]int32{w.Key, w.Victim, w.Boss} {
		if v != [3]int32{} && !d.sepulchers[i].includes(point{v[0], v[1], v[2]}) {
			return false
		}
	}
	return true
}
