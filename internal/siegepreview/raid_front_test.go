package siegepreview

import (
	"encoding/json"
	"testing"
)

func epicScene() (World, RegionalTerrain) {
	w, tr := raidScene()
	tr.boss.hours = map[int][2]int{10001: {36, 17}}
	w.EpicEntrances = map[int][]Point{10001: {{X: 100}, {X: 500}}}
	w.Squads[7].Clan.Alliance = 44
	w.Squads[7].Clan.Enemies = map[int64]bool{8: true, 9: true}
	for _, id := range []int64{8, 9} {
		other, _ := raidScene()
		s := other.Squads[7]
		start := 100 * (id - 7)
		s.Clan.ID = id
		s.Clan.Leader = 7 + start
		s.Clan.Enemies = map[int64]bool{7: true, 8: true, 9: true}
		if id == 9 {
			s.Clan.Alliance = 44
			w.Battle.Registrations[id] = "attacker"
		}
		o := other.Battle.Orders[7]
		o.Clan = id
		o.Leader = 7 + start
		for i, m := range s.Clan.Members {
			u := s.Units[m.ID]
			delete(s.Units, m.ID)
			m.ID += start
			s.Units[m.ID] = u
			s.Clan.Members[i] = m
			o.Parties[0][i] = m.ID
			u.Actor.Position.X = 200
			if id == 9 {
				u.Actor.Position.X = 2500
			}
		}
		w.Squads[id] = s
		w.Battle.Orders[id] = o
		w.Raids[id] = &RaidPlan{Boss: 10001}
	}
	return w, tr
}

func TestRaidFront(t *testing.T) {
	w, tr := epicScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	guard, enemy, ally := e.byID[10], e.byID[108], e.byID[207]
	if ally == nil || w.Raids[9].Patrol == nil {
		t.Fatal("alliance patrol", w.Raids[9])
	}
	if !guard.patrol || e.target(guard) != enemy || e.byID[7].patrol || !enemy.patrol || guard.enemy(ally) {
		t.Fatal("patrol", w.Raids[7].Patrol, w.Raids[8].Patrol)
	}
	op := w.Raids[9].Patrol
	if op.Post.X != 500 || op.Intel.Enemy != enemy.id || op.Intel.Scout != guard.id || ally.intercept != nil || ally.Actor.Position.X >= 2500 {
		t.Fatal("shared report", op, ally.Actor.Position)
	}
	if e.zoneAccess(ally, e.byID[-bossSlot(10001)]) || e.zoneAccess(enemy, e.byID[-bossSlot(10001)]) {
		t.Fatal("bypassed admission")
	}
	before := enemy.HP
	e.attacks()
	if enemy.HP >= before {
		t.Fatal("no PvP damage", e.events)
	}
	e.damage(blow{guard, ally, 500}, "hit")
	if ally.HP != ally.MaxHP {
		t.Fatal("friendly fire")
	}
	healer := e.byID[208]
	healer.Actor.Position = guard.Actor.Position
	guard.HP = 100
	if !e.support(healer) || guard.HP <= 100 {
		t.Fatal("ally healing")
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var restored World
	if err = json.Unmarshal(data, &restored); err != nil || restored.Raids[9].Patrol.Intel != op.Intel {
		t.Fatal("patrol restore", err)
	}
}

func TestRaidFrontDiplomacy(t *testing.T) {
	for _, mode := range []string{"one-sided", "alliance", "ordinary"} {
		w, tr := epicScene()
		switch mode {
		case "one-sided":
			delete(w.Squads[8].Clan.Enemies, 7)
		case "alliance":
			w.Squads[8].Clan.Alliance = 44
		case "ordinary":
			tr.boss.hours = nil
		}
		e, err := w.encounter(1000, tr)
		if err != nil {
			t.Fatal(err)
		}
		e.raidOrders()
		for _, p := range w.Raids {
			if p.Patrol != nil {
				t.Fatal(mode, p.Patrol)
			}
		}
		if mode != "ordinary" && e.byID[10].enemy(e.byID[108]) {
			t.Fatal("false war", mode)
		}
	}
}

func TestRaidFrontTimers(t *testing.T) {
	w, tr := epicScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	op := w.Raids[7].Patrol
	for _, a := range w.Squads[8].Units {
		a.Actor.Position.X = 4000
	}
	e, err = w.encounter(2000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	if op.Intel.At != 1000 || e.byID[10].intercept != nil {
		t.Fatal("lost sight", op)
	}
	e, err = w.encounter(op.Until, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	if e.byID[10].patrol || op.Intel.Enemy != 0 {
		t.Fatal("expired order")
	}
	e, err = w.encounter(op.Retry, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	if !e.byID[10].patrol || w.Raids[7].Patrol == op {
		t.Fatal("cooldown")
	}
}

type blockedEpicView struct{ Surface }

func (blockedEpicView) Visible(Point, Point) bool { return false }
func TestRaidFrontCover(t *testing.T) {
	w, tr := epicScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.geo = blockedEpicView{e.geo}
	e.raidOrders()
	if op := w.Raids[7].Patrol; op == nil || op.Intel.At != 0 || e.byID[10].intercept != nil {
		t.Fatal("spotted through cover", op)
	}
}

func TestRaidFrontApproach(t *testing.T) {
	w, tr := epicScene()
	for _, a := range w.Squads[8].Units {
		a.Actor.Position.X = 2050
	}
	for _, a := range w.Squads[9].Units {
		a.Actor.Position.X = -4000
	}
	detected := false
	for i := int64(1); i <= 5; i++ {
		out, err := w.Step(0, i*1000, tr)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range out.Combat {
			if event.Action == "raid_intercept" && event.Actor == 10 && event.Target == 108 {
				detected = true
			}
		}
		if i == 1 && (detected || w.Raids[7].Patrol.Intel.At != 0 || w.Squads[8].Units[108].Actor.Position.X >= 2050) {
			t.Fatal("premature detection or stalled march", out.Combat)
		}
	}
	if !detected || w.Squads[7].Units[10].Actor.Position.X <= 70 {
		t.Fatal("reinforcements not intercepted", w.Raids[7].Patrol)
	}
	delete(w.Squads[8].Clan.Enemies, 7)
	if _, err := w.Step(0, 6000, tr); err != nil || w.Raids[7].Patrol != nil {
		t.Fatal("war ended", err)
	}
}
