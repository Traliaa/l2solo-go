package siegepreview

import (
	"encoding/json"
	"testing"
)

func TestRaidAccessRoutes(t *testing.T) {
	r := highIndex(t)
	for _, id := range []int{12372, 12211, 12899} {
		w, tr := highScene(id)
		tr.RegionIndex = r
		if id == 12899 {
			w.Raids[7].Calendar = &EpicCalendar{Targets: []int{id}}
		}
		h := highEpics[id]
		u := w.Squads[7].Units[15]
		delete(u.Bag.Items, h.pass)
		u.Speed = 500000
		if id == 12372 {
			u.PetPlan = &PetPlan{Adena: 100, Reserve: 40, Done: true}
			w.RaidOffers = []RaidOffer{{Item: 1831, Count: 5, Price: 10, Position: accessStops[7864]}, {Item: 1061, Count: 1, Price: 10, Position: accessStops[7864]}}
		}
		saved := false
		for i := int64(1); i < 1800; i++ {
			if _, err := w.Step(0, i*1000, tr); err != nil {
				t.Fatal(id, i, err)
			}
			p := w.Raids[7]
			if p.Admitted {
				break
			}
			q := u.Bag.Access[id]
			if !saved && q != nil && q.Step >= 2 && (id != 12899 || q.Items[7265] >= 20) {
				data, err := json.Marshal(w)
				if err != nil {
					t.Fatal(err)
				}
				w = World{}
				if err = json.Unmarshal(data, &w); err != nil {
					t.Fatal(err)
				}
				u = w.Squads[7].Units[15]
				saved = true
			}
		}
		p := w.Raids[7]
		if !saved || !p.Admitted || u.Bag.Access[id] != nil || u.Bag.Items[h.pass] != 0 {
			t.Fatal(id, p.Stage, p.Review.Reason, u.Bag.Access[id], u.Actor.Position, u.Bag.Items)
		}
		if id == 12372 && (u.PetPlan.Adena != 40 || u.Bag.Items[1831] != 0 || u.Bag.Items[1061] != 0) {
			t.Fatal(u.PetPlan.Adena, u.Bag.Items)
		}
	}
}

func TestRaidAccessReserve(t *testing.T) {
	w, tr := highScene(12372)
	tr.RegionIndex = highIndex(t)
	u := w.Squads[7].Units[15]
	delete(u.Bag.Items, 4295)
	u.PetPlan = &PetPlan{Adena: 60, Reserve: 11, Done: true}
	u.Actor.Position = accessStops[7864]
	w.RaidOffers = []RaidOffer{{Item: 1831, Count: 5, Price: 10, Position: u.Actor.Position}}
	calendarStep(t, &w, tr, 1000)
	q := u.Bag.Access[12372]
	for i, s := range accessRoutes[12372] {
		if s.item == 1831 {
			q.Step = i
		}
	}
	calendarStep(t, &w, tr, 2000)
	if q.Reason != "quest_funds" || u.PetPlan.Adena != 60 || w.RaidOffers[0].Count != 5 {
		t.Fatal(q, u.PetPlan.Adena)
	}
	u.PetPlan.Adena++
	calendarStep(t, &w, tr, 3000)
	if u.PetPlan.Adena != 11 || u.Bag.Items[1831] != 5 || w.RaidOffers[0].Count != 0 {
		t.Fatal(q, u.PetPlan.Adena, u.Bag.Items)
	}
}

func TestRaidAccessWholeParty(t *testing.T) {
	for _, id := range []int{12372, 12211, 12899} {
		w, tr := highScene(id)
		expected := int64(946)
		if id == 12372 {
			expected = 100
		}
		tr.RegionIndex = highIndex(t)
		w.PetStops = map[int]Point{7063: accessStops[7864]}
		for _, m := range w.Squads[7].Clan.Members {
			u := w.Squads[7].Units[m.ID]
			u.Bag.Items = nil
			u.Speed = 500000
			u.PetPlan = &PetPlan{Done: true, Adena: 946, Reserve: 100}
		}
		for i := int64(1); i <= 5000 && !w.Raids[7].Admitted; i++ {
			if _, err := w.Step(0, i*1000, tr); err != nil {
				t.Fatal(i, err)
			}
		}
		for _, m := range w.Squads[7].Clan.Members {
			u := w.Squads[7].Units[m.ID]
			if !w.Raids[7].Admitted || u.PetPlan.Adena != expected || u.Bag.Items[highEpics[id].pass] != 0 || u.Bag.Access[id] != nil {
				t.Fatalf("boss %d member %d stage %s quest %+v funds %d pos %+v", id, m.ID, w.Raids[7].Stage, u.Bag.Access[id], u.PetPlan.Adena, u.Actor.Position)
			}
		}
	}
}
