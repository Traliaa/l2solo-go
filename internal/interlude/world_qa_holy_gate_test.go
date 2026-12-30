package interlude

import (
	"testing"
	"time"
)

func TestQAHolyGateBudget(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "1")
	p, s, _ := qaHolyHunter(t)
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 79451, 54973, -1541
	tile, err := parseRegion(flatMap(-3640))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{22, 18}: tile, {22, 19}: tile}}
	gate := &npc{id: 74, data: &npcData{ID: 30177}, point: point{82992, 53171, -1492}}
	p.campus.gates = []*npc{gate}
	s.game.gates = map[int32][]destination{30177: {
		{X: 89914, Y: 46276, Z: -3616, Fee: 780},
		{X: 85391, Y: 16228, Z: -3640, Fee: 3700},
	}}
	to := point{84584, 21992, -5288}
	reserve := stockReserve(41)
	for _, tc := range []struct{ level, money, hour, want int32 }{
		{40, 0, 19, 0}, {41, 3699, 19, -1}, {41, reserve + 3699, 19, -1},
		{41, reserve + 3700, 19, 3700}, {41, reserve + 1849, 20, -1}, {41, reserve + 1850, 20, 1850},
	} {
		now := time.Date(2026, 12, 28, int(tc.hour), 0, 0, 0, time.UTC)
		s.selected.Xp = int64(tc.level) * 100
		s.findItem(57).Quantity = tc.money
		n, i, ok := p.campus.qaIvoryLeg(s, to, now)
		if ok != (tc.want >= 0) || ok && (n != gate || i != 1 || s.game.gates[30177][i].cost(tc.level, now) != tc.want) || s.count(57) != tc.money {
			t.Fatal(tc, ok, i)
		}
	}
	now := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	s.qaTravel.gateRetry = map[*npc]time.Time{gate: now.Add(time.Minute)}
	if _, _, ok := p.campus.qaIvoryLeg(s, to, now); ok {
		t.Fatal("rejected gate")
	}
}
