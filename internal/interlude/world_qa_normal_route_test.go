package interlude

import (
	"path/filepath"
	"testing"
	"time"
)

// CT0 spawns/Others/19_20.xml, Gludin/GludinVillageNPCs.xml and Others/18_19.xml.
var moonstone411 = point{-19129, 80648, -3664}
var leikan411 = point{-82822, 149258, -3120}
var calpico411 = point{-50872, 40816, -3320}

// Synthetic open terrain with low steps between the three original heights.
// The test has no gate destinations and never assigns a travel position.
func route411Terrain(t *testing.T) *region {
	t.Helper()
	g := &region{tiles: map[[2]int32]*region{}}
	for tx := int32(17); tx <= 19; tx++ {
		data := flatMap(0)
		for bx := int32(0); bx < 256; bx++ {
			x := (tx-20)*32768 + bx*128
			a, b := leikan411, calpico411
			if x > calpico411.x {
				a, b = calpico411, moonstone411
			}
			z := a.z + (x-a.x)*(b.z-a.z)/(b.x-a.x)
			for by := int32(0); by < 256; by++ {
				le.PutUint16(data[(bx*256+by)*3+1:], uint16(z))
			}
		}
		tile, e := parseRegion(data)
		if e != nil {
			t.Fatal(e)
		}
		for ty := int32(19); ty <= 22; ty++ {
			g.tiles[[2]int32{tx, ty}] = tile
		}
	}
	return g
}

func TestOrdinaryQ411RouteCT0(t *testing.T) {
	checkTransferCT0WithFollowup(t, 411, func(s *play, root string) {
		if s.qaPilot || s.journal[411] != 4 || s.count(1247) != 1 || s.count(1248) != 10 || distance3(position(s.selected), moonstone411) > 100 {
			t.Fatal("expected earned hand-in at 20369", position(s.selected))
		}
		g := s.game
		g.geo = route411Terrain(t)
		guard := &npc{id: 100382, point: leikan411, data: s.visible[100382].data}
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/27000-27099.xml"))
		if err != nil {
			t.Fatal(err)
		}
		target := &npc{id: 837036, point: calpico411, respawn: 480 * time.Second}
		for _, data := range rows {
			if data.ID == 27036 {
				target.data = data
				break
			}
		}
		if target.data == nil || target.data.Stats.HP.Value <= 0 {
			t.Fatal("missing Calpico template")
		}
		target.maxHP = int32(target.data.Stats.HP.Value)
		target.hp = target.maxHP
		g.npcs = cells{cellID(guard.point): {guard}, cellID(target.point): {target}}
		g.mobiles = []*npc{target}
		s.visible = nil
		m := &courseMap{racial: true, populationSecond: true, byID: map[int32][]*npc{30382: {guard}, 27036: {target}}}
		p := &huntingParty{members: []*play{s}, campus: m, home: position(s.selected)}
		now := time.Now()
		s.writes = &pulseWrites{}
		defer func() { s.writes = nil }()
		other := &participant{id: 17890}
		other.here.Store(&presence{point: target.point})
		target.hate = map[*participant]int64{other: 1}
		if m.find(s, huntForCourse(27036), now) != nil {
			t.Fatal("claimed Calpico selected")
		}
		var dead, retry time.Time
		var firstTimeout, secondTimeout, resumed bool
		for i := 0; i < 4000; i++ {
			now = now.Add(time.Second)
			s.writes.at = now
			before := s.journal[411]
			old := p.trip
			if err := p.pulse(now); err != nil {
				t.Fatal(i, position(s.selected), err)
			}
			if old != nil && p.trip == nil && !now.Before(old.until) {
				retry = now.Add(time.Minute)
				if p.nextCourse != retry {
					t.Fatal("unexpected cooldown", p.nextCourse.Sub(now))
				}
				if !old.back {
					firstTimeout = firstTimeout || old.target == guard
					secondTimeout = secondTimeout || old.target == target
				}
				t.Log("deadline", i, position(s.selected), before, old.back)
			}
			if p.trip != nil && now.Before(retry) {
				t.Fatal("ignored cooldown")
			}
			if before == 4 && s.journal[411] == 5 {
				if !firstTimeout || s.count(1247) != 0 || s.count(1248) != 0 || distance3(position(s.selected), guard.point) > 220 || p.trip == nil || !p.trip.back {
					t.Fatal("invalid turn-in")
				}
				t.Log("Leikan", i, position(s.selected))
				// The other hunter finishes Calpico. Let healthLocked perform
				// the normal respawn during subsequent planning.
				target.health(now, target.maxHP)
				dead = now
			}
			if !dead.IsZero() && now.Before(dead.Add(target.respawn)) {
				if target.hp != 0 || p.trip != nil && !p.trip.back && p.trip.target == target || s.auto == target || s.closingOn == target {
					t.Fatal("chasing dead target")
				}
			} else if !dead.IsZero() && p.trip != nil && p.trip.target == target && !resumed {
				resumed = true
				t.Log("Calpico route resumed", now.Sub(dead), position(s.selected))
			}
			if s.auto == target || s.closingOn == target {
				if !resumed || !secondTimeout || s.journal[411] != 5 || s.visible[target.id] != target {
					t.Fatal("unexpected engagement", i, resumed, secondTimeout)
				}
				t.Log("engaged", i, position(s.selected))
				return
			}
		}
		t.Fatal("no engagement", s.journal[411], position(s.selected))
	})
}
