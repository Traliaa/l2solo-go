package interlude

import (
	"encoding/xml"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestQAIvoryRecovery(t *testing.T) {
	dir := os.Getenv("QA_IVORY_GEODATA")
	if dir == "" {
		t.Skip("requires 22_18 and 22_19")
	}
	geo := &region{tiles: map[[2]int32]*region{}}
	for _, y := range []int32{18, 19} {
		v, e := loadTile(filepath.Join(dir, fmt.Sprintf("22_%d.l2j", y)))
		if e != nil {
			t.Fatal(e)
		}
		geo.tiles[[2]int32{22, y}] = v
	}
	now := time.Unix(100, 0)
	p, s, _ := qaHolyHunter(t)
	s.game.geo = geo
	s.game.restart.grid = map[xy]string{{22, 18}: "oren_castle_town"}
	s.game.restart.towns = map[string][]point{"oren_castle_town": {{80304, 56241, -1500}}}
	master := p.campus.teachers[5][0]
	master.point = point{79706, 56914, -1510}
	set := func(a point) { s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z }
	set(qaIvoryRoad[0])
	if p.qaIvoryWalk(s, now) {
		t.Fatal("no book")
	}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 3053, ObjectID: 3, EquippedSlot: -1, Quantity: 1}, s.game.defs[3053]}, held{storage.InterludeItem{ItemID: 736, ObjectID: 4, EquippedSlot: -1, Quantity: 1}, itemDef{handler: "ItemSkills", shotSkill: 2013, shotLevel: 1, stackable: true}})
	if p.qaIvoryWalk(s, now) || !p.qaHolyRecall(s, now) {
		t.Fatal("before charge")
	}
	// Even a remaining stack of one is ambiguous after a reconnect.
	for _, quantity := range []int32{1, 2} {
		s.findItem(736).Quantity = quantity
		s.qaTravel = qaTravel{}
		s.qaResumeIvory()
		trip := p.chooseCourse(now)
		if p.qaHolyRecall(s, now) || trip == nil || len(trip.ivoryWalk) == 0 || s.count(736) != quantity {
			t.Fatal("replayed escape", quantity)
		}
	}
	s.qaTravel = qaTravel{}
	s.bags[1] = s.bag()[:2]
	if p.qaHolyRecall(s, now) || s.count(57) != 0 || s.count(736) != 0 {
		t.Fatal("after charge")
	}
	s.pending = []impact{{spell: &attackSkill{id: 2013}}}
	if p.qaIvoryWalk(s, now) {
		t.Fatal("cast in progress")
	}
	s.pending = nil
	s.boosts = map[int32]herbEffect{368: {id: 368, group: "ROOT_MAGICALLY", until: now.Add(time.Minute)}}
	if p.qaIvoryWalk(s, now) {
		t.Fatal("rooted")
	}
	s.boosts = nil
	old := geo.tiles[[2]int32{22, 19}]
	delete(geo.tiles, [2]int32{22, 19})
	if p.qaIvoryTrip(s, now) != nil {
		t.Fatal("missing Oren tile")
	}
	geo.tiles[[2]int32{22, 19}] = old
	s.selected.Sp--
	if p.qaIvoryWalk(s, now) {
		t.Fatal("insufficient SP")
	}
	s.selected.Sp++
	s.journal[212] = 1
	if p.qaIvoryWalk(s, now) {
		t.Fatal("active trial")
	}
	s.journal[212] = 0
	s.learned = []skillDefinition{qaPaladinLesson(t, 1).Def}
	if p.qaIvoryWalk(s, now) {
		t.Fatal("already trained")
	}
	s.learned = nil
	starts := []point{{89560, 21000, -5128}, qaIvoryRoad[0], {87681, 12715, -5288}, {83539, 12457, -5288}, {81482, 15546, -5288}, {85850, 20859, -5288}, {88758, 19467, -5288}, {89695, 15766, -5288}}
	for _, start := range starts {
		l, ok := geo.entrySurface(start)
		if !ok {
			t.Errorf("surface %v", start)
			continue
		}
		start.z = l.z
		set(start)
		p.trip = p.chooseCourse(now)
		if p.trip == nil || len(p.trip.ivoryWalk) == 0 {
			t.Fatal("no walk", start)
		}
		began := now
		for i := 0; p.trip != nil; i++ {
			if i > len(qaIvoryRoad)+len(qaIvoryWest)+8 {
				t.Fatal("loop", start)
			}
			here := position(s.selected)
			s.writes.at = now
			busy, err := p.qaIvoryPulse(now)
			if err != nil {
				t.Fatal(err)
			}
			if !busy {
				break
			}
			if position(s.selected) != here || !s.move.dirty || len(s.move.path) == 0 {
				t.Fatal("expected movement", here)
			}
			if i == 12 {
				// Simulate losing the trip and motion halfway through a committed walk.
				now = now.Add(time.Duration(float64(time.Second) * float64(len(s.move.path)) / float64(2*s.speed())))
				s.advance(now)
				s.move = motion{}
				s.qaTravel = qaTravel{}
				s.qaResumeIvory()
				p.trip = nil
				p.trip = p.chooseCourse(now)
				if p.trip == nil || len(p.trip.ivoryWalk) == 0 {
					t.Fatal("resume", position(s.selected))
				}
				continue
			}
			now = now.Add(time.Duration(float64(time.Second)*float64(len(s.move.path))/float64(s.speed())) + time.Millisecond)
			s.advance(now)
		}
		if now.Sub(began) >= 14*time.Minute {
			t.Fatal("walk deadline", now.Sub(began))
		}
		trip := p.chooseCourse(now)
		if trip == nil || trip.target != master || trip.step.lesson.ID != 262 || !geo.canSeeTarget(position(s.selected), master.point) {
			t.Fatal("no teacher", start)
		}
		if distance3(position(s.selected), master.point) > 220 {
			t.Fatal("walk did not finish", start)
		}
		if s.count(736) != 0 || s.count(57) != 0 || s.count(3053) != 1 || s.selected.Sp != 12000 {
			t.Fatal("balances")
		}
	}
}

func TestQAIvoryRecoveryMid(t *testing.T) {
	if os.Getenv("QA_IVORY_GEODATA") == "" {
		t.Skip("requires 22_18 and 22_19")
	}
	r := &region{tiles: map[[2]int32]*region{}}
	for _, y := range []int32{18, 19} {
		v, e := loadTile(filepath.Join(os.Getenv("QA_IVORY_GEODATA"), fmt.Sprintf("22_%d.l2j", y)))
		if e != nil {
			t.Fatal(e)
		}
		r.tiles[[2]int32{22, y}] = v
	}
	_, s, _ := qaHolyHunter(t)
	s.game.geo = r
	set := func(a point) { s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z }
	for _, road := range [][]point{qaIvoryRoad[:], qaIvoryWest[:]} {
		for j, a := range road[:len(road)-1] {
			set(a)
			b, ok := s.game.geo.qaIvoryTurnHome(position(s.selected))
			if !ok {
				t.Errorf("blocked %d %v", j, a)
				continue
			}
			if ds := r.destinations(a, b); len(ds) != 1 || ds[0] != b {
				t.Error("clip", j, a, b, ds)
				continue
			}
			path := r.segment(a, b)
			for _, idx := range []int{len(path) / 4, len(path) / 2, 3 * len(path) / 4} {
				at := path[idx]
				set(at)
				via, ok := s.game.geo.qaIvoryTurnHome(position(s.selected))
				if !ok || via != b {
					t.Error("mid", j, a, at, b, via, ok)
				}
			}
		}
	}
}

func TestQAIvoryRecoverySample(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" || os.Getenv("QA_IVORY_GEODATA") == "" {
		t.Skip("requires unpacked CT0 and 22_18")
	}
	r := &region{tiles: map[[2]int32]*region{}}
	v, e := loadTile(filepath.Join(os.Getenv("QA_IVORY_GEODATA"), "22_18.l2j"))
	if e != nil {
		t.Fatal(e)
	}
	r.tiles[[2]int32{22, 18}] = v
	_, s, _ := qaHolyHunter(t)
	s.game.geo = r
	b, e := os.ReadFile(filepath.Join(root, "dist/game/data/spawns/Oren/IvoryTower.xml"))
	if e != nil {
		t.Fatal(e)
	}
	var doc struct {
		Zones []struct {
			Area territory `xml:"territory"`
			Name string    `xml:"zone,attr"`
			NPC  []struct {
				ID int32 `xml:"id,attr"`
			} `xml:"npc"`
		} `xml:"spawn"`
	}
	if e := xml.Unmarshal(b, &doc); e != nil {
		t.Fatal(e)
	}
	zones := 0
	for _, z := range doc.Zones {
		found := false
		for _, n := range z.NPC {
			if n.ID == 20565 {
				found = true
			}
		}
		if !found {
			continue
		}
		zones++
		var fail []point
		count := 0
		for x := int32(79000); x < 92000; x += 320 {
			for y := int32(9800); y < 22900; y += 320 {
				a := point{x, y, -5288}
				l, ok := r.nearest(a)
				if !ok || l.mask == 0 || l.z < z.Area.Min || l.z > z.Area.Max || !z.Area.contains(x, y) {
					continue
				}
				a.z = l.z
				count++
				s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
				for i := 0; i < 8; i++ {
					via, ok := s.game.geo.qaIvoryTurnHome(position(s.selected))
					if !ok || i == 7 {
						fail = append(fail, a)
						break
					}
					if slices.Contains(qaIvoryRoad[:], via) || slices.Contains(qaIvoryWest[:], via) {
						break
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = via.x, via.y, via.z
				}
			}
		}
		if count == 0 || len(fail) > 0 {
			t.Error(z.Name, count, len(fail), fail[:min(10, len(fail))])
		}
	}
	if zones != 6 {
		t.Fatalf("expected 6 golem zones, found %d", zones)
	}
}
