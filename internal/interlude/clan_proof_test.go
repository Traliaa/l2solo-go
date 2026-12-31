package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func proofMove(x *dwarfStep, n int32, action string) {
	x.n, x.action, x.page = n, action, ""
	x.delta = map[int32]int32{}
	x.resolve()
	for id, d := range x.delta {
		x.items[id] += d
	}
}
func TestAllianceProof(t *testing.T) {
	now := time.Unix(100, 0)
	p := &clanTrial{rank: 3, leader: 7, self: 7, online: true, now: now}
	x := &dwarfStep{q: 501, proof: p, items: map[int32]int32{}, roll: func(int) int { return 1 }}
	p.rank = 2
	proofMove(x, 30756, "30756-07.htm")
	if x.stage != 0 {
		t.Fatal("rank")
	}
	p.rank = 3
	p.self = 8
	proofMove(x, 30756, "30756-07.htm")
	if x.stage != 0 {
		t.Fatal("leader")
	}
	p.self = 7
	proofMove(x, 30756, "30756-07.htm")
	proofMove(x, 30759, "30759-03.htm")
	if x.stage != 2 {
		t.Fatal(x)
	}
	p.self = 9
	y := &dwarfStep{q: 501, level: 39, proof: p, items: map[int32]int32{}, roll: x.roll}
	proofMove(y, 30757, "30757-03.htm")
	if y.stage != 0 {
		t.Fatal("under 40")
	}
	y.level = 40
	proofMove(y, 30757, "30757-03.htm")
	proofMove(y, 0, "symbol")
	if y.items[3837] != 0 {
		t.Fatal("early symbol")
	}
	p.now = now.Add(time.Second)
	proofMove(y, 0, "sacrifice")
	p.now = now.Add(4 * time.Second)
	proofMove(y, 0, "symbol")
	proofMove(y, 0, "symbol")
	if y.items[3837] != 1 {
		t.Fatal(y)
	}
	for _, id := range []int32{10, 11, 12} {
		p.self = id
		y.stage = 0
		y.items = map[int32]int32{}
		y.roll = func(int) int { return 6 }
		proofMove(y, 30757, "30757-03.htm")
		if (y.items[3837] == 1) != (id != 12) {
			t.Fatal(id)
		}
	}
	p.self = 7
	x.items[3837] = 3
	proofMove(x, 30759, "30759-07.htm")
	data, err := json.Marshal(p.vars)
	if err != nil {
		t.Fatal(err)
	}
	p.vars = trialVars{}
	if err = json.Unmarshal(data, &p.vars); err != nil {
		t.Fatal(err)
	}
	if x.stage != 3 || p.vars.Poison != p.now.Add(4200*time.Second).UnixMilli() {
		t.Fatal(x)
	}
	p.self = 9
	p.member = trialVars{Leader: 7, Run: p.vars.Run}
	y.stage = 1
	y.roll = x.roll
	for i, n := range []int32{20644, 20685, 20576} {
		p.self = int32(9 + i)
		y.items = map[int32]int32{}
		proofMove(y, n, "kill")
		if y.items[int32(3832+i)] != 1 {
			t.Fatal(n)
		}
	}
	p.self = 9
	p.recipe = true
	y.items = map[int32]int32{3832: 1, 57: 9999}
	proofMove(y, 30758, "30758-03.htm")
	if p.spawn {
		t.Fatal("unpaid")
	}
	y.items[57]++
	proofMove(y, 30758, "30758-03.htm")
	if !p.spawn || y.items[57] != 0 || p.vars.Boxes != p.now.Add(5*time.Minute).UnixMilli() {
		t.Fatal(p)
	}
	for range 16 {
		proofMove(y, 27173, "kill")
	}
	proofMove(y, 30758, "talk")
	proofMove(y, 30758, "talk")
	if y.items[3835] != 1 {
		t.Fatal(y)
	}
	p.self = 7
	x.items[3835] = 1
	proofMove(x, 30759, "talk")
	proofMove(x, 30756, "talk")
	proofMove(x, 30756, "talk")
	if x.stage != 0 || x.items[3874] != 1 || x.sp != 120000 || x.items[3889] != 1 {
		t.Fatal(x)
	}
}
func TestAllianceExpired(t *testing.T) {
	p := &clanTrial{self: 1, leader: 1, rank: 3, now: time.Unix(2, 0), vars: trialVars{Phase: 3, Poison: 2000}}
	x := &dwarfStep{proof: p, q: 501, stage: 3, items: map[int32]int32{3872: 1}}
	proofMove(x, 30759, "talk")
	if x.stage != 1 || x.items[3872] != 0 {
		t.Fatal(x)
	}
	proofMove(x, 0, "abort")
	if x.stage != 0 || p.vars.Phase != 0 {
		t.Fatal(x)
	}
}

func TestOfferingReconnectAndWithdrawal(t *testing.T) {
	p := &clanTrial{self: 3, leader: 1, rank: 3, online: true, now: time.Unix(100, 0), vars: trialVars{Phase: 2, Run: 77, One: 2}}
	x := &dwarfStep{proof: p, q: 501, level: 40, items: map[int32]int32{}, roll: func(int) int { return 0 }}
	proofMove(x, 30757, "30757-03.htm")
	due := p.member.Due
	if due != 104000 || p.vars.Two != 3 {
		t.Fatal(p)
	}
	p.now = time.UnixMilli(due - 3001)
	proofMove(x, 0, "sacrifice")
	if p.strike {
		t.Fatal("early hit")
	}
	p.now = time.UnixMilli(due - 3000)
	proofMove(x, 0, "sacrifice")
	if !p.strike {
		t.Fatal("missing hit")
	}
	raw, err := json.Marshal(p.member)
	if err != nil {
		t.Fatal(err)
	}
	p.member = trialVars{}
	if err = json.Unmarshal(raw, &p.member); err != nil {
		t.Fatal(err)
	}
	p.strike = false
	proofMove(x, 0, "sacrifice")
	if p.strike {
		t.Fatal("second hit after reconnect")
	}
	p.now = time.UnixMilli(due)
	p.online = false
	proofMove(x, 0, "symbol")
	p.online = true
	p.leader = 4
	proofMove(x, 0, "symbol")
	p.leader = 1
	p.vars.Run++
	proofMove(x, 0, "symbol")
	if x.items[3837] != 0 {
		t.Fatal("stale symbol")
	}
	p.vars.Run--
	p.vars.Three = 5
	proofMove(x, 0, "abort")
	if p.vars.Two != 5 || p.vars.Three != 0 || p.member.Due != 0 {
		t.Fatal(p)
	}
	proofMove(x, 30757, "30757-03.htm")
	if p.vars.Three != 3 || p.member.Due <= due || x.stage != 1 {
		t.Fatal("restart", p)
	}
}

func TestAthreaDeadlineAndRestart(t *testing.T) {
	p := &clanTrial{self: 1, leader: 1, rank: 3, online: true, now: time.UnixMilli(1000), vars: trialVars{Phase: 4, Run: 77, Boxes: 1000, Poison: 500000, Bingo: 3, Chests: 15}}
	x := &dwarfStep{proof: p, q: 501, stage: 3, items: map[int32]int32{57: 20000}, roll: func(int) int { return 0 }}
	proofMove(x, 27173, "kill")
	if p.vars.Bingo != 3 {
		t.Fatal("expired chest")
	}
	proofMove(x, 30758, "30758-03.htm")
	if !p.spawn || x.items[57] != 10000 || p.vars.Boxes != 301000 || p.vars.Bingo != 0 || p.vars.Chests != 0 {
		t.Fatal(p)
	}
	p.spawn = false
	proofMove(x, 30758, "30758-03.htm")
	if p.spawn || x.items[57] != 10000 {
		t.Fatal("second charge")
	}
	p.now = time.UnixMilli(p.vars.Poison)
	proofMove(x, 30758, "30758-03.htm")
	if p.spawn || x.items[57] != 10000 {
		t.Fatal("expired poison")
	}
	proofMove(x, 30759, "talk")
	if x.stage != 1 || p.vars.Run == 77 || p.vars.Boxes != 0 {
		t.Fatal("expired run", p)
	}
	proofMove(x, 0, "abort")
	proofMove(x, 30756, "30756-07.htm")
	if x.stage != 1 || p.vars.Phase != 1 {
		t.Fatal("restart")
	}
}

func TestOfferingTransferredSymbol(t *testing.T) {
	for _, held := range []int32{0, 1} {
		p := &clanTrial{self: 2, leader: 1, rank: 3, vars: trialVars{Phase: 2, One: 2, Run: 77}, member: trialVars{Leader: 1, Run: 77}}
		x := &dwarfStep{proof: p, q: 501, stage: 1, items: map[int32]int32{3837: held}}
		proofMove(x, 0, "abort")
		if p.vars.offered(2) != (held == 0) || x.stage != 0 || p.member.Run != 0 {
			t.Fatal(held, p)
		}
	}
}
