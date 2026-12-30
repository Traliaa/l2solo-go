package interlude

import (
	"testing"
	"time"
)

func siteArrival(t *testing.T) (*worldTrio, *play, *giranJourney, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_GIRAN_SITE", "1")
	w, s, _ := giranTraveller(t)
	now := time.Now()
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	j := w.giranStalls.travel.trips[s]
	if j == nil || len(j.legs) != 1 {
		t.Fatal("missing Giran journey")
	}
	s.selected.PosX = j.legs[0].landing().x
	j.legs = nil
	s.publishPeer()
	return w, s, j, now
}

func TestBartzGiranSiteExhausted(t *testing.T) {
	w, s, j, now := siteArrival(t)
	m := &w.giranStalls.travel
	until := j.until
	for i := 1; i <= 4; i++ {
		old := j.spot
		w.campus.gates = append(w.campus.gates, &npc{point: old})
		if !w.giranSite(s, j, position(s.selected)) || j.replacements != i || distance3(old, j.spot) < 140 || j.until != until || len(j.legs) > 0 {
			t.Fatal("replacement", i, old, j)
		}
	}
	if !w.giranSite(s, j, position(s.selected)) || j.replacements != 4 {
		t.Fatal("valid fourth alternative rejected")
	}
	w.campus.gates = append(w.campus.gates, &npc{point: j.spot})
	now = now.Add(time.Second)
	if err := w.market(now); err != nil || m.trips[s] != nil || s.store != nil || !m.retry[s.actor.id].Equal(now.Add(2*time.Minute)) || s.count(57) != 50000 || s.count(1060) != 80 {
		t.Fatal("trip not released", err, m.trips[s], s.store, m.retry)
	}
	if err := w.market(now.Add(time.Minute)); err != nil || s.store != nil || m.trips[s] != nil {
		t.Fatal("opened during cooldown", err)
	}
}

func TestBartzGiranSiteConstraints(t *testing.T) {
	w, s, j, _ := siteArrival(t)
	from := position(s.selected)
	j.mode = 3
	j.cargo = goodsLine{item: 6105, object: 88, qty: 1, price: 19000}
	cargo, until := j.cargo, j.until
	for i := 0; i < 4; i++ {
		old := j.spot
		switch i {
		case 0:
			w.giranStalls.travel.trips[&play{}] = &giranJourney{spot: old}
		case 1:
			other := &play{selected: s.selected}
			character := *s.selected
			other.selected = &character
			other.selected.PosX, other.selected.PosY = old.x, old.y
			w.giranStalls.active = map[*play]time.Time{other: until}
		case 2:
			x, y := old.x, old.y
			w.g.noStore = append(w.g.noStore, territory{Min: old.z - 5, Max: old.z + 5, Nodes: []xy{{x - 10, y - 10}, {x + 10, y - 10}, {x + 10, y + 10}, {x - 10, y + 10}}})
		case 3:
			j.spot.z += 150
		}
		if !w.giranSite(s, j, from) || j.replacements != i+1 || j.spot == old || j.mode != 3 || j.cargo != cargo || j.until != until {
			t.Fatal("constraint", i, j)
		}
	}
	j.replacements = 0
	w.g.geo.tiles = nil
	if w.giranSite(s, j, from) || j.replacements != 0 {
		t.Fatal("no surface")
	}
}

func TestBartzGiranSiteOpening(t *testing.T) {
	for _, scenario := range []string{"enabled", "disabled", "depleted"} {
		t.Run(scenario, func(t *testing.T) {
			w, s, j, now := siteArrival(t)
			old := j.spot
			w.campus.gates = append(w.campus.gates, &npc{point: old})
			if scenario == "disabled" {
				t.Setenv("L2SOLO_BARTZ_GIRAN_SITE", "")
				j.replacements = 4
			}
			if scenario == "depleted" {
				s.findItem(1060).Quantity = 50
			}
			for i := 0; i < 150 && w.giranTravelBusy(j.party); i++ {
				now = now.Add(200 * time.Millisecond)
				if err := w.market(now); err != nil {
					t.Fatal(err)
				}
			}
			if w.giranTravelBusy(j.party) || j.spot == old || s.count(57) != 50000 || (scenario == "depleted") != (s.store == nil) || (scenario != "disabled" && j.replacements != 1) {
				t.Fatal("arrival", j, s.store, s.count(57))
			}
		})
	}
}
