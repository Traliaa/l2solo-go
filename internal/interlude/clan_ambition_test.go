package interlude

import (
	"encoding/json"
	"testing"
)

func TestAmbitionStages(t *testing.T) {
	for _, end := range []string{"30760-20.htm", "30760-23.htm"} {
		p := &clanTrial{self: 1, leader: 1, rank: 3}
		x := &dwarfStep{q: 503, proof: p, items: map[int32]int32{}}
		step := func(n int32, action string, want int32) {
			t.Helper()
			proofMove(x, n, action)
			if x.stage != want {
				t.Fatalf("%d %s stage %d want %d", n, action, x.stage, want)
			}
			data, err := json.Marshal(p.vars)
			if err != nil {
				t.Fatal(err)
			}
			p.vars = trialVars{}
			if err = json.Unmarshal(data, &p.vars); err != nil {
				t.Fatal(err)
			}
		}
		step(30760, "30760-08.htm", 0)
		p.rank = 4
		p.self = 2
		step(30760, "30760-08.htm", 0)
		p.self = 1
		step(30760, "30760-08.htm", 1)
		step(30645, "30645-03.htm", 2)
		if !p.shareClan || x.items[3866] != 0 {
			t.Fatal("clan stage")
		}
		for range 2 {
			step(30761, "30761-02.htm", 2)
			step(30762, "30762-02.htm", 2)
			step(30763, "30763-02.htm", 2)
		}
		if x.items[3839] != 10 || x.items[3840] != 6 || x.items[3843] != 1 {
			t.Fatal(x.items)
		}
		step(30512, "30512-03.htm", 2)
		step(30645, "talk", 2)
		x.items[3840] += 4
		x.items[3841] = 10
		x.items[3842] = 10
		step(30645, "talk", 3)
		step(30760, "30760-12.htm", 4)
		step(30764, "30764-05.htm", 5)
		step(30764, "30764-06.htm", 5)
		step(30764, "30764-06.htm", 5)
		if x.items[3838] != 1 || x.items[3871] != 0 {
			t.Fatal("recipe")
		}
		x.items[3844] = 10
		x.items[3846] = 9
		step(30764, "talk", 5)
		x.items[3846]++
		step(30764, "talk", 6)
		step(30760, "30760-16.htm", 7)
		step(30868, "30868-04.htm", 8)
		step(30766, "30766-04.htm", 9)
		step(30868, "30868-06a.htm", 10)
		x.items[3847] = 5
		step(30765, "Open", 10)
		x.items[3847]++
		step(30765, "Open", 11)
		step(30765, "Open", 11)
		if x.items[3847] != 0 || x.items[3869] != 1 {
			t.Fatal("coffer")
		}
		step(30868, "30868-10.htm", 12)
		p.self = 2
		step(30760, end, 12)
		p.self = 1
		step(30760, end, -1)
		step(30760, end, -1)
		if x.items[3870] != 1 || x.items[3869] != 0 || x.sp != 250000 || !p.closeClan {
			t.Fatal("reward", x.items)
		}
	}
}
func TestAmbitionRules(t *testing.T) {
	for id, r := range ambitionDrops {
		if r.item == 0 {
			continue
		}
		pass := r.roll(func(n int) int {
			if n == 4 {
				return 0
			}
			return int(r.chance) - 1
		})
		if len(pass) == 0 || pass[0] != r.item || r.item == 3844 && (len(pass) != 2 || pass[1] != 3845) {
			t.Fatal(id, pass)
		}
		if r.chance < 1000000 && len(r.roll(func(n int) int { return min(n-1, int(r.chance)) })) != 0 {
			t.Fatal("chance", id)
		}
	}
	p := &clanTrial{self: 1, leader: 1, rank: 4, vars: trialVars{Phase: 10}}
	x := &dwarfStep{q: 503, stage: 10, items: map[int32]int32{3847: 6}, proof: p}
	proofMove(x, 0, "abort")
	x.cleanup()
	if x.stage != 0 || !p.closeClan || x.count(3847) != 0 {
		t.Fatal("abort")
	}
}

func TestAmbitionRefusalAndRestart(t *testing.T) {
	p := &clanTrial{self: 1, leader: 1, rank: 4, vars: trialVars{Phase: 12, Run: 123, Fritz: 1, Lutz: 1, Kurt: 2}}
	x := &dwarfStep{q: 503, stage: 12, proof: p, items: map[int32]int32{3869: 1}}
	proofMove(x, 30760, "30760-22.htm")
	if x.stage != 1 || x.items[3870] != 0 || x.sp != 0 || p.closeClan {
		t.Fatal(x)
	}
	proofMove(x, 30645, "30645-03.htm")
	for _, id := range []int32{30761, 30762, 30763} {
		for range 2 {
			proofMove(x, id, proofPage(id, 2))
		}
	}
	if x.items[3839] != 10 || x.items[3840] != 6 || p.vars.Run != 123 {
		t.Fatal(x.items)
	}
	proofMove(x, 0, "abort")
	if p.closingRun != 123 || p.vars.Run != 0 || x.stage != 0 {
		t.Fatal(p)
	}
	p.closeClan = false
	proofMove(x, 30760, "30760-08.htm")
	if x.stage != 1 || p.vars.Run == 123 || x.items[3866] != 1 {
		t.Fatal(x)
	}
}

func TestAmbitionLeaderVisibility(t *testing.T) {
	a, b := &participant{}, &participant{}
	n := &npc{data: &npcData{}}
	a.here.Store(&presence{})
	a.view.Store(&peerView{dead: true})
	if ambitionInRange(a, b, n) || !ambitionInRange(a, a, n) {
		t.Fatal("dead leader")
	}
	a.view.Store(&peerView{})
	if !ambitionInRange(a, b, n) {
		t.Fatal("live leader")
	}
	a.here.Store(&presence{point: point{x: 5000}})
	if ambitionInRange(a, b, n) {
		t.Fatal("distant leader")
	}
	a.here.Store(nil)
	if ambitionInRange(a, b, n) {
		t.Fatal("departed leader")
	}
}
