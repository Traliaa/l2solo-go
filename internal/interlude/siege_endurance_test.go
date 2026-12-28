//go:build siegepreview

package interlude

import (
	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

func trainedBattle(t *testing.T, n int) (sp.World, sp.TrainingTerrain) {
	w, tr := gludioFixture(t, 1)
	academy, err := sp.ReadAcademy(os.DirFS(os.Getenv("SIEGE_DATA")))
	if err != nil {
		t.Fatal(err)
	}
	w.Squads = map[int64]*sp.Squad{}
	w.Guards = nil
	w.Battle.Flags = map[int64]p.SiegeStructure{}
	classes := [...]int{5, 16, 17, 12, 9, 2, 40, 8, 3}
	weapons := [...]int{79, 79, 79, 79, 284, 2566, 79, 229, 97}
	roles := [...]string{"tank", "healer", "buffer", "mage", "archer", "fighter", "mage", "dagger", "fighter"}
	for i := range n / 9 {
		clan := int64(100 + i)
		leader := clan * 100
		s := &sp.Squad{Clan: p.SiegeClan{ID: clan, Leader: leader, Level: 4, Autonomous: true}, Units: map[int64]*sp.Fighter{}}
		order := p.SiegeOrder{Castle: 1, Start: 1, End: w.Battle.End, Leader: leader, Clan: clan}
		var party []int64
		camp := sp.Point{X: -18464 + float64(i%10)*20, Y: 113470 - float64(i/10)*20, Z: -2768}
		w.Battle.Flags[clan] = p.SiegeStructure{HP: 50000, MaxHP: 50000, Position: camp}
		for j, role := range roles {
			id := leader + int64(j)
			party = append(party, id)
			s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Role: role, Healer: j == 1, Tank: j == 0, Bot: true, Level: 65})
			pos := camp
			pos.X += float64(j%3) * 6
			pos.Y -= float64(j/3) * 6
			u := &sp.Fighter{Actor: p.AssaultActor{Position: pos, Alive: true, OnField: true}, Speed: 135, Cooldown: 1000, Vitals: sp.Vitals{HP: 5200, MaxHP: 5200, MP: 2400, CP: 400, Defence: 500}}
			u.Training = &sp.Training{ClassID: classes[j], WeaponID: weapons[j], Armor: sp.Armor{Kind: "Armor.Chain", PDef: 300, MDef: 200}}
			if j == 0 {
				u.Training.Armor.ShieldID = 104
			}
			if j == 1 {
				u.Heal = 700
				u.EmergencyHeal = 1400
				u.HealCost = 35
				u.SupportRange = 600
				u.ReviveHP = 3000
				u.ReviveMS = 2000
				u.ReviveCost = 100
			}
			u.MaxMP = 2400
			u.RegenPerSecond = 10
			u.SeatedMPPerSecond = 12
			u.Shots = map[int]int{1465: 80, 2512: 60, 3950: 12}
			u.Bag = &sp.RaidBag{Items: map[int]int{1061: 6, 1539: 4, 1540: 2}}
			s.Units[id] = u
		}
		order.Parties = [][]int64{party}
		w.Squads[clan] = s
		w.Battle.Registrations[clan] = "attacker"
		w.Battle.Orders[clan] = order
	}
	return w, sp.TrainingTerrain{Terrain: tr, Academy: academy}
}

func TestEnduranceCT0(t *testing.T) {
	if testing.Short() {
		t.Skip("long simulation")
	}
	n, ticks := 360, 300
	if os.Getenv("SIEGE_SOAK") == "1" {
		n, ticks = 900, 600
	}
	w, tr := trainedBattle(t, n)
	counts := map[string]int{}
	casts := map[int64]int{}
	classes := map[int]int{}
	var times []time.Duration
	var samples []uint64
	var warm, end runtime.MemStats
	var finalHits int
	for i := 1; i <= ticks; i++ {
		start := time.Now()
		r, err := w.Step(0, 1+int64(i)*1000, tr)
		times = append(times, time.Since(start))
		if err != nil || r.Phase != "battle" {
			t.Fatal(i, err, r.Phase)
		}
		for _, ev := range r.Combat {
			counts[ev.Action]++
			if ev.Action == "cast" {
				casts[ev.Amount]++
				classes[w.Squads[ev.Actor/100].Units[ev.Actor].BaseClass]++
			}
			if i > ticks-30 && (ev.Action == "hit" || ev.Action == "cast") {
				finalHits++
			}
		}
		if i == 20 || i%60 == 0 {
			runtime.GC()
			runtime.ReadMemStats(&end)
			if i == 20 {
				warm = end
			}
			samples = append(samples, end.HeapAlloc)
		}
	}
	runtime.KeepAlive(tr)
	usedPotions := 0
	consumed := map[int]int{}
	for _, s := range w.Squads {
		for _, u := range s.Units {
			if u.HP < 0 || u.HP > u.MaxHP || u.MP < 0 || u.MP > u.MaxMP || u.Actor.Alive != (u.HP > 0) {
				t.Fatal("invalid final vitals")
			}
			for id, initial := range map[int]int{1061: 6, 1539: 4, 1540: 2} {
				left := u.Bag.Items[id]
				if left < 0 || left > initial {
					t.Fatal("potion balance", id, left)
				}
				usedPotions += initial - left
			}
			for id, initial := range map[int]int{1465: 80, 2512: 60, 3950: 12} {
				left := u.Shots[id]
				if left < 0 || left > initial {
					t.Fatal("shot balance", id, left)
				}
				consumed[id] += initial - left
			}
		}
	}
	if usedPotions != counts["potion"] {
		t.Fatal("potion events", usedPotions, counts["potion"])
	}
	t.Logf("consumed shots=%v", consumed)
	slices.Sort(times)
	t.Logf("actors=%d ticks=%d median=%s p95=%s heapBytes=%v allocated/tick=%d collections=%d", n, ticks, times[ticks/2], times[ticks*95/100], samples, (end.TotalAlloc-warm.TotalAlloc)/uint64(ticks-20), end.NumGC-warm.NumGC)
	t.Logf("events=%v distinctSkills=%d classes=%v last30=%d", counts, len(casts), classes, finalHits)
	for _, action := range []string{"cast", "heal", "death", "revived", "control", "shot", "potion", "potion_heal"} {
		if counts[action] == 0 {
			t.Errorf("missing %s", action)
		}
	}
	if finalHits == 0 || len(classes) < 4 || len(casts) < 8 {
		t.Fatal("insufficient sustained combat")
	}
}
