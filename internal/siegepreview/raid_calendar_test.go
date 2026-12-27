package siegepreview

import (
	"encoding/json"
	"testing"
)

func scheduledScene() (World, RegionalTerrain) {
	w, tr := raidScene()
	tr.boss.hours = map[int][2]int{10001: {2, 0}}
	w.Raids[7].Calendar = &EpicCalendar{}
	return w, tr
}

func calendarStep(t *testing.T, w *World, tr RegionalTerrain, at int64) *encounter {
	t.Helper()
	e, err := w.encounter(at, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	return e
}

func TestRaidCalendar(t *testing.T) {
	w, tr := scheduledScene()
	e := calendarStep(t, &w, tr, 1000)
	p := w.Raids[7]
	slot := bossSlot(10001)
	if p.Stage != "fight" || p.Calendar.SeenAt != 1000 {
		t.Fatal(p)
	}
	e.damage(blow{e.byID[7], e.byID[-slot], 2000}, "hit")
	due := w.Guards[slot].ReturnAt
	if due != 7201000 || p.Stage != "won" {
		t.Fatal(due, p)
	}
	calendarStep(t, &w, tr, 2000)
	start := due - 900000
	if p.Calendar.Result != "won" || p.Calendar.MobilizeAt != start || p.Calendar.SpawnAt != due || p.Stage != "scheduled" || len(p.Members) != 0 {
		t.Fatal(p, p.Calendar)
	}
	calendarStep(t, &w, tr, start-1)
	if len(p.Members) != 0 {
		t.Fatal("early mobilization")
	}
	w.Squads[7].Units[10].Actor.Position.X = 500
	e = calendarStep(t, &w, tr, start)
	if p.Stage != "scout" || p.Calendar.Scout != 10 || e.byID[10].Actor.Position.X >= 500 || w.Guards[slot].Raid.Zone.Clan != 0 {
		t.Fatal("early entry or no scout", p, p.Calendar)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var restored World
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	p = restored.Raids[7]
	calendarStep(t, &restored, tr, due-1)
	if p.Stage != "scout" || p.Calendar.SeenAt != 0 || restored.Guards[slot].Unit.Actor.Alive {
		t.Fatal("early respawn")
	}
	calendarStep(t, &restored, tr, due)
	if p.Stage != "fight" || p.Calendar.SeenAt != due || restored.Guards[slot].Raid.Zone.Clan != 7 {
		t.Fatal("late activation", p, p.Calendar)
	}
}

func TestRaidCalendarDefeat(t *testing.T) {
	w, tr := scheduledScene()
	p := w.Raids[7]
	s := p.Calendar
	at := int64(1000)
	for i := 1; i <= 2; i++ {
		e := calendarStep(t, &w, tr, at)
		if p.Stage != "fight" {
			t.Fatal("recruitment", p, s)
		}
		boss := e.byID[-bossSlot(10001)]
		boss.HP = 300
		healer := e.byID[8]
		e.damage(blow{boss, healer, 5000}, "hit")
		e.raidOrders()
		if p.Stage != "withdraw" || s.Failures[10001].Count != i || s.defeat(10001, boss, at).Count != i {
			t.Fatal("casualty", p, s)
		}
		e = calendarStep(t, &w, tr, at+15000)
		e.restart(e.byID[8])
		if p.Stage != "scheduled" || s.ResumeAt != at+15000+1800000 || len(p.Members) != 0 {
			t.Fatal("regroup", p, s)
		}
		at = s.ResumeAt
		calendarStep(t, &w, tr, at-1)
		if len(p.Members) > 0 {
			t.Fatal("cooldown")
		}
	}
	calendarStep(t, &w, tr, at)
	if s.Result != "raid_failure_limit" || len(p.Members) != 0 || p.Review.Reason != "raid_failure_limit" {
		t.Fatal(p, s)
	}
}

func TestRaidCalendarSelection(t *testing.T) {
	w, tr := scheduledScene()
	tr.boss.hours[10004] = [2]int{1, 0}
	tr.templates[10004] = tr.templates[10001]
	tr.boss.sites[10004] = []Point{{X: 150}}
	p := w.Raids[7]
	s := p.Calendar
	e := calendarStep(t, &w, tr, 1000)
	if p.Boss != 10001 {
		t.Fatal("tie")
	}
	b := e.byID[-bossSlot(p.Boss)]
	b.HP = 301
	if s.defeat(p.Boss, b, 1000).Reason != "raid_failure_high_hp" {
		t.Fatal(s)
	}
	p.reschedule("test", 2000)
	calendarStep(t, &w, tr, 2000)
	if p.Boss != 10004 || p.Stage != "fight" {
		t.Fatal("alternate target", p)
	}
}

func TestRaidCalendarRival(t *testing.T) {
	w, tr := epicScene()
	p := w.Raids[8]
	p.Calendar = &EpicCalendar{}
	e := calendarStep(t, &w, tr, 1000)
	if p.Stage != "waiting" {
		t.Fatal(p)
	}
	boss := e.byID[-bossSlot(10001)]
	e.damage(blow{e.byID[7], boss, boss.HP}, "hit")
	calendarStep(t, &w, tr, 2000)
	if p.Stage != "scheduled" || p.Calendar.Result != "raid_taken" || p.Calendar.SpawnAt <= 2000 || len(p.Calendar.Failures) != 0 {
		t.Fatal(p, p.Calendar)
	}
}

func TestRaidCalendarVisibility(t *testing.T) {
	w, tr := scheduledScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.geo = blockedEpicView{e.geo}
	e.raidOrders()
	p := w.Raids[7]
	if p.Stage != "scout" || p.Calendar.SeenAt != 0 || p.Calendar.NextCheck != 6000 {
		t.Fatal(p)
	}
	calendarStep(t, &w, tr, 5999)
	if p.Stage != "scout" {
		t.Fatal("early sighting")
	}
	calendarStep(t, &w, tr, 6000)
	if p.Stage != "fight" {
		t.Fatal("no sighting", p)
	}
}

func TestRaidCalendarEarliestSpawn(t *testing.T) {
	w, tr := scheduledScene()
	tr.boss.hours[10004] = [2]int{1, 0}
	tr.templates[10004] = tr.templates[10001]
	tr.boss.sites[10004] = []Point{{X: 150}}
	p := w.Raids[7]
	p.Calendar.LeadMS = 60000
	e := calendarStep(t, &w, tr, 1000)
	for _, id := range []int{10001, 10004} {
		boss := e.byID[-bossSlot(id)]
		boss.HP = 0
		boss.Actor.Alive = false
		e.raidDeath(w.Guards[-boss.id])
	}
	calendarStep(t, &w, tr, 2000)
	if p.Stage != "scheduled" || p.Boss != 10004 || p.Calendar.SpawnAt != 3601000 || p.Calendar.MobilizeAt != 3541000 {
		t.Fatal(p, p.Calendar)
	}
}
