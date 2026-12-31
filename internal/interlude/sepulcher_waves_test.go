package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTombLateGates(t *testing.T) {
	now := time.Unix(1000, 0)
	st := tombRecord{Taken: true}
	for slot, wave := range []int{2, 3, 4, 5, 7} {
		gate := slot + 1
		if _, err := st.unlock(gate+1, now); err == nil {
			t.Fatal("skipped gate", gate)
		}
		if gate > 1 {
			if _, err := st.unlock(gate, now); err == nil {
				t.Fatal("missing key", gate)
			}
			if gate == 2 {
				st.Second.Taken = true
			} else {
				st.Late.Taken = true
			}
		}
		next, err := st.unlock(gate, now)
		if err != nil {
			t.Fatal(gate, err)
		}
		if gate > 1 && (next.Late.Wave != wave || next.Late.Gates[gate] != now.Add(15*time.Second).UnixMilli() || next.Late.Taken) {
			t.Fatal(next)
		}
		if _, err := next.unlock(gate, now); err == nil {
			t.Fatal("replayed gate", gate)
		}
		st = next
		if wave == 5 {
			st.Late.Wave = 6
		}
		now = now.Add(time.Minute)
	}
}
func TestTombLateKills(t *testing.T) {
	now := time.Unix(1200, 0)
	r := &tombRoom{until: now.Add(time.Hour)}
	r.state.Late.Wave = 3
	mob := func(id int32) *npc { return &npc{tomb: r, data: &npcData{ID: id}, point: point{1, 2, 3}} }
	hit := func(n *npc) {
		t.Helper()
		next, ok := r.transition(n, now)
		if !ok {
			t.Fatal(n.data.ID)
		}
		raw, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		var restored tombRecord
		if err = json.Unmarshal(raw, &restored); err != nil || restored.Late != next.Late {
			t.Fatal(err)
		}
		r.state = restored
		if _, ok = r.transition(n, now); ok {
			t.Fatal("duplicate", n.data.ID)
		}
	}
	r.lateMobs[3][0] = mob(18150)
	hit(r.lateMobs[3][0])
	if r.state.Late.Key != [3]int32{} {
		t.Fatal("premature key")
	}
	r.executioner = mob(18158)
	hit(r.executioner)
	if r.state.Late.Key != [3]int32{1, 2, 3} {
		t.Fatal("no executioner key")
	}
	r.state.Late.Wave = 5
	r.state.Late.Started[5] = now.UnixMilli()
	r.lateMobs[5][34] = mob(18232)
	if _, ok := r.transition(r.lateMobs[5][34], now.Add(5*time.Minute-time.Millisecond)); ok {
		t.Fatal("petrified statue")
	}
	now = now.Add(5*time.Minute + time.Millisecond)
	r.state.Late.Dead[5] = (1 << 34) - 1
	hit(r.lateMobs[5][34])
	if r.state.Late.FifthCheck != now.UnixMilli()+4999 {
		t.Fatal("poll time")
	}
	r.state.Late.Wave = 7
	r.lateMobs[7][0] = mob(25346)
	hit(r.lateMobs[7][0])
	if r.state.Late.Wave != 8 || r.state.Late.Boss != [3]int32{1, 2, 3} {
		t.Fatal("missing boss reward")
	}
	r.lateMobs[8][59] = mob(18256)
	hit(r.lateMobs[8][59])
	if r.state.Late.Dead[8] != 1<<59 {
		t.Fatal("lost chest")
	}
}

func TestTombLateRestore(t *testing.T) {
	d := &dwarfPack{}
	d.sepulchers[0] = territory{Min: 0, Max: 10, Nodes: []xy{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}
	for wave, id := range []int32{3: 18150, 4: 18177, 5: 18232, 6: 18212, 7: 25346, 8: 18256} {
		if wave >= 3 {
			d.waves[0][wave] = []tombSpawn{{ID: id}}
		}
	}
	d.waves[0][5] = make([]tombSpawn, 35)
	st := tombRecord{Opens: 1000, Second: tombSecond{GateUntil: 16000, Taken: true}}
	w := &st.Late
	w.Wave = 8
	w.Victim = [3]int32{1, 1, 1}
	w.Boss = w.Victim
	w.ExecutionerDead = true
	w.Gates = [6]int64{2: 18000, 3: 19000, 4: 20000, 5: 330000}
	w.Started = [9]int64{3: 3000, 4: 4000, 5: 5000, 6: 310000, 7: 315000, 8: 320000}
	w.FifthCheck = 310000
	w.Dead = [9]uint64{3: 1, 4: 1, 5: 1<<35 - 1, 6: 1, 7: 1}
	valid := func() bool { return st.validLate(time.Unix(1000, 0), d, 0) }
	if !valid() {
		t.Fatal("valid boss kill lost")
	}
	w.Dead[7] = 0
	if valid() {
		t.Fatal("reward wave with live boss")
	}
	w.Dead[7] = 1
	w.Dead[8] = 2
	if valid() {
		t.Fatal("nonexistent reward chest")
	}
	w.Dead[8] = 1
	w.Gates[4] = 0
	if valid() {
		t.Fatal("skipped gate")
	}
}

func TestTombPoisonTiming(t *testing.T) {
	start := time.Unix(100, 0)
	var a tombAffliction
	a.until[2] = start.Add(5 * time.Second)
	a.poison = start.Add(tombPoisonPeriod)
	due := start.Add(3330 * time.Millisecond)
	if a.poisonDue(due.Add(-time.Millisecond)) || !a.poisonDue(due) || a.poisonDue(due) || a.poisonDue(start.Add(7*time.Second)) {
		t.Fatal("unexpected poison tick")
	}
}
