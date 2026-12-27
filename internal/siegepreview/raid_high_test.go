package siegepreview

import (
	"encoding/json"
	"slices"
	"testing"
)

func highScene(id int) (World, RegionalTerrain) {
	w, tr := raidScene()
	w.Raids[7].Boss = id
	h := highEpics[id]
	for i, m := range w.Squads[7].Clan.Members {
		w.Squads[7].Clan.Members[i].Level = 78
		if id == 12374 {
			w.Squads[7].Clan.Members[i].Level = 60
		}
		u := w.Squads[7].Units[m.ID]
		u.Actor.Position = h.gate
		if h.pass != 0 {
			u.Bag.Items = map[int]int{h.pass: 1}
		}
		u.HP = 10000000
		u.MaxHP = u.HP
		u.Attack = 1000000
		u.MDef = 10000
		if m.Healer {
			u.Heal = 1000000
		}
	}
	return w, tr
}

func highIndex(t *testing.T) *RegionIndex {
	t.Helper()
	_, base := raidScene()
	r := base.RegionIndex
	r.byID = map[int][]site{}
	r.profiles = map[int]behavior{}
	gear := r.boss.items
	err := r.loadRaids(func(name string, dst any) error {
		if name == "RaidBoss/c4_grand_bosses" {
			return json.Unmarshal([]byte(`{"RespawnHours":{}}`), dst)
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for id, item := range gear {
		r.boss.items[id] = item
	}
	return r
}
func TestRaidHighEpic(t *testing.T) {
	r := highIndex(t)
	for _, id := range []int{12211, 12372, 12374, 12899} {
		w, tr := highScene(id)
		tr.RegionIndex = r
		h := highEpics[id]
		p := w.Raids[7]
		if id == 12899 {
			p.Calendar = &EpicCalendar{Targets: []int{id}}
		}
		if h.pass != 0 {
			delete(w.Squads[7].Units[15].Bag.Items, h.pass)
			calendarStep(t, &w, tr, 500)
			if p.Review.Reason != "raid_access_item" || p.Admitted || len(p.Members) > 0 || w.Squads[7].Units[7].Bag.Items[h.pass] != 1 {
				t.Fatal("partial charge", id)
			}
			w.Squads[7].Units[15].Bag.Items[h.pass] = 1
		}
		at := int64(1000)
		if id == 12374 {
			calendarStep(t, &w, tr, 300000)
			if p.Admitted {
				t.Fatal("closed door")
			}
			w.Raids[7] = &RaidPlan{Calendar: &EpicCalendar{Targets: []int{id}}}
			p = w.Raids[7]
			calendarStep(t, &w, tr, 301000)
			if p.Calendar.SpawnAt != gameDayMS || len(p.Members) > 0 {
				t.Fatal("midnight schedule", p.Calendar)
			}
			at = gameDayMS
		}
		e := calendarStep(t, &w, tr, at)
		if !p.Admitted {
			t.Fatal(id, p.Stage, p.Review.Reason, len(p.Members))
		}
		if h.wait > 0 {
			if p.Stage != "awakening" {
				t.Fatal("early combat", id)
			}
			data, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			w = World{}
			if err = json.Unmarshal(data, &w); err != nil {
				t.Fatal(err)
			}
			p = w.Raids[7]
			calendarStep(t, &w, tr, at+h.wait-1)
			if p.Stage != "awakening" || p.Gift != (id == 12372) || id == 12372 && w.Squads[7].Units[7].HP == 10000000 {
				t.Fatal("wake", id, p.Stage, p.Gift)
			}
			e = calendarStep(t, &w, tr, at+h.wait)
		}
		if p.Stage != "fight" {
			t.Fatal(id, p.Stage, p.Review.Reason)
		}
		for _, key := range p.Members {
			if e.byID[key].Bag.Items[h.pass] != 0 {
				t.Fatal("pass", id, key)
			}
		}
		b := e.byID[-bossSlot(id)]
		a := e.byID[7]
		e.damage(blow{a, b, 1000}, "hit")
		e = calendarStep(t, &w, tr, e.at+1000)
		b = e.byID[-bossSlot(id)]
		a = e.byID[7]
		e.raidActions()
		if b.Casting == nil {
			t.Fatal("no special cast", id, e.events)
		}
		before := a.HP
		e.at = b.Casting.Due
		e.magic()
		if a.HP >= before || b.Casting != nil {
			t.Fatal("special impact", id, e.events)
		}
		e.damage(blow{a, b, b.HP}, "hit")
		if p.Stage != "won" || len(p.Drops) != 1 || p.Drops[0].Item != h.jewel || p.Drops[0].Count != 1 || p.Next <= e.at {
			t.Fatal("reward", id, p.Stage, p.Drops, p.Next)
		}
	}
}

func TestRaidHighNecklace(t *testing.T) {
	w, tr, store := storeScene()
	tr.boss.items[6657] = raidGear{Rank: "s", Kind: "Armor.Jewel", Slot: 3, Stats: equipmentStats{MDef: 95, MaxMP: 42}}
	tr.boss.items[100] = raidGear{Kind: "Armor.Jewel", Slot: 3, Stats: equipmentStats{MDef: 65, MaxMP: 20}}
	store.Stock[6657] = 1
	w.Squads[7].Clan.Members[0].Level = 78
	u := w.Squads[7].Units[7]
	u.Bag.Equipped = append(u.Bag.Equipped, 100)
	calendarStep(t, &w, tr, 1000)
	if !slices.Contains(u.Bag.Equipped, 6657) || slices.Contains(u.Bag.Equipped, 100) || store.Stock[100] != 1 || u.Bag.JewelDef != 30 || u.MaxMP != 122 {
		t.Fatal(u.Bag, store)
	}
}
