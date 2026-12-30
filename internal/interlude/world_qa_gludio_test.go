package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func qaGludioTrip(t *testing.T, geo *region, i int, from point) (*huntingParty, *npc) {
	t.Helper()
	path := qaPaths[i]
	s := qaMidHunter(t, path)
	tpl := s.game.classes[path.first]
	tpl.class = path.starter
	s.game.classes[path.starter] = tpl
	s.selected.ClassID, s.selected.Xp = path.starter, 1900
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	s.game.geo = geo
	s.game.report.ElvenPaths, s.game.report.DarkFighters = true, true
	gate := &npc{id: 71, data: &npcData{ID: 30146, Type: "Teleporter"}, point: point{46926, 51511, -2976}}
	n := &npc{id: 72, data: &npcData{ID: 30327, Type: "Trainer", pages: map[int]string{0: `<a action="bypass Script">`}}, point: point{-13440, 122643, -3103}}
	fee := int32(9200)
	if i == 2 {
		gate.data.ID, gate.point, fee = 30134, point{9670, 15537, -4568}, 10000
		n.data.ID, n.point = 30329, point{-12791, 123259, -3102}
	}
	s.game.gates = map[int32][]destination{gate.data.ID: {{X: -12694, Y: 122776, Z: -3114, Fee: fee}}}
	m := &courseMap{racial: true, gates: []*npc{gate}, byID: map[int32][]*npc{n.data.ID: {n}}}
	p := &huntingParty{members: []*play{s}, campus: m}
	p.trip = p.chooseCourse(s.writes.at)
	if p.trip == nil || p.trip.target != n || len(p.trip.step.commands) != 3 {
		t.Fatal("missing starter", path, p.trip)
	}
	return p, gate
}

func checkGludioDialog(t *testing.T, p *huntingParty, q int32) {
	t.Helper()
	s, n, step := p.trip.actor, p.trip.target, p.trip.step
	cmd := step.commands[2]
	step.commands = step.commands[:2]
	s.game.pathPages = map[string]string{
		fmt.Sprintf("%d-01.htm", n.data.ID): `<a action="bypass ` + step.commands[1] + `">`,
		fmt.Sprintf("%d-05.htm", n.data.ID): `<a action="bypass ` + cmd + `">`,
	}
	s.visible = map[int32]*npc{n.id: n}
	if err := s.visitCourse(n, step, s.writes.at); err != nil || s.pageSource != n || !hasBypass(s.page, cmd) || s.qaMiss != nil || s.journal[q] != 0 {
		t.Fatal("offer", q, err, s.qaMiss)
	}
	// Check the final transition without issuing the database write.
	after, page := s.pathState(q).advance(q, pathEvent{npc: n.data.ID, cmd: cmd}, s.selected.ClassID, s.base().level)
	if after.stage != 1 || page != "06" {
		t.Fatal("acceptance", q, after, page)
	}
}

func TestQAGludioDialog(t *testing.T) {
	tile, err := parseRegion(flatMap(-3112))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{19, 21}: tile}}
	for i, from := range []point{{-13592, 122776, -3112}, {-12696, 123256, -3112}} {
		p, _ := qaGludioTrip(t, geo, i+1, from)
		checkGludioDialog(t, p, qaPaths[i+1].quest)
	}
}

// travelNear tries 101 independent XY offsets. The centre is also
// the fallback when no candidate passes the radius and terrain checks.
func qaLandingEdges(t *testing.T, geo *region, origin point) []point {
	t.Helper()
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	var points []point
	for _, dx := range []int32{-50, 0, 50} {
		for _, dy := range []int32{-50, 0, 50} {
			candidate := point{origin.x + dx, origin.y + dy, origin.z}
			if candidate != origin && (!geo.canSeeTarget(origin, candidate) || !geo.canMoveToTarget(origin, candidate, policy)) {
				t.Fatal("unreachable offset", origin, candidate)
			}
			at := geo.getValidLocation(origin, candidate, policy)
			at.z += 5
			if at.x != candidate.x || at.y != candidate.y || distance3(at, origin) > 220 {
				t.Fatal("unrecognised landing", origin, at)
			}
			points = append(points, at)
		}
	}
	return points
}

// Independent admission and landing fixtures. No relocation during a walk.
func TestQAGludioTerrain(t *testing.T) {
	dir := os.Getenv("L2SOLO_QA_GEODATA")
	if dir == "" {
		t.Skip("requires CT0 .l2j directory")
	}
	geo := &region{tiles: map[[2]int32]*region{}}
	for _, k := range [][2]int32{{21, 19}, {19, 18}, {20, 18}, {19, 21}} {
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%d_%d.l2j", k[0], k[1])))
		if err != nil {
			t.Fatal(err)
		}
		geo.tiles[k], err = parseRegion(data)
		if err != nil {
			t.Fatal(err)
		}
	}
	landings := qaLandingEdges(t, geo, point{-12694, 122776, -3114})
	for i, start := range []point{{46910, 51595, -3880}, {-5704, 14318, -1976}} {
		for leg, from := range append([]point{start}, landings...) {
			p, gate := qaGludioTrip(t, geo, i+1, from)
			s, trainer := p.trip.actor, p.trip.target
			target := gate
			if leg > 0 {
				target = trainer
			}
			now := s.writes.at
			seen := map[point]bool{}
			for clicks := 0; ; clicks++ {
				at := position(s.selected)
				if distance3(at, target.point) <= 220 && geo.canSeeTarget(at, target.point) {
					break
				}
				if seen[at] {
					t.Fatal("walk cycle", from, at)
				}
				seen[at] = true
				if clicks >= 60 || !now.Before(p.trip.until) {
					t.Fatal("stalled", start, leg, at)
				}
				s.writes.at = now
				if busy, err := p.qaTripWalk(trainer.point, now); err != nil || !busy || len(s.move.path) == 0 {
					t.Fatal("no click", start, leg, at, err)
				}
				for len(s.move.path) > 0 {
					now = s.move.start.Add(time.Second + time.Duration(len(s.move.path))*time.Second/time.Duration(s.speed()))
					s.advance(now)
					if len(s.move.remaining) > 0 && s.nextSegment(now) == nil {
						t.Fatal("blocked", at)
					}
				}
			}
			if leg > 0 {
				checkGludioDialog(t, p, qaPaths[i+1].quest)
			}
		}
	}
}
