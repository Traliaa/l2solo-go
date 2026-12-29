package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHuntSurvey(t *testing.T) {
	var v fieldSurvey
	p := point{1000, 1000, 100}
	now := time.Now()
	for i := range 40 {
		if v.scan(now.Add(time.Duration(i)*200*time.Millisecond), p, p, false) {
			t.Fatal("counted ticks as completed scans")
		}
	}
	if v.scan(now.Add(8*time.Second), p, p, true) {
		t.Fatal("replanned in combat")
	}
	for i := 1; i <= 3; i++ {
		if v.scan(now.Add(time.Duration(8+4*i)*time.Second), p, p, false) != (i == 3) {
			t.Fatal("scan", i)
		}
	}
	if v.avoid != p || !v.until.After(now.Add(20*time.Second)) {
		t.Fatal("did not remember unproductive ground")
	}
}

func TestHuntWalkRetry(t *testing.T) {
	r, err := parseRegion(flatMap(-4000))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 5000, regionY + 5000, -4000}
	goal := from
	goal.x += 5000
	var w huntWalk
	now := time.Now()
	a, ok := w.waypoint(r, from, goal, now)
	if !ok || distance2(a, from) > 2401 {
		t.Fatal(a)
	}
	if _, ok = w.waypoint(r, from, goal, now.Add(time.Second)); ok {
		t.Fatal("blind immediate retry")
	}
	b, ok := w.waypoint(r, from, goal, now.Add(2*time.Second))
	if !ok || a == b || !r.canMoveToTarget(from, b, geoPolicy{}) {
		t.Fatal("missing alternative", b)
	}
}

func TestHuntLessonReturnsToParty(t *testing.T) {
	now := time.Now()
	a := &play{inside: true, selected: &character{PosX: 8000}}
	b := &play{inside: true, selected: &character{PosX: 8050}}
	p := huntingParty{campus: &courseMap{}, members: []*play{a, b}, trip: &courseTrip{actor: a, step: courseStep{lesson: skillLearn{ID: 1}}, back: true, until: now.Add(time.Minute)}}
	if busy, err := p.coursePulse(now); err != nil || busy || p.trip != nil || !p.nextCourse.After(now) {
		t.Fatal("tried to return to starter instead of party", busy, err)
	}
	if p.scattered() {
		t.Fatal("near companions")
	}
	b.selected.PosX = 13000
	if !p.scattered() || p.rendezvous(b) != position(a.selected) {
		t.Fatal("lost returning member")
	}
}

// Exercise both exits around the Orc Village wall using the same click
// validation as a session. Projecting each long click straight at the mob
// previously oscillated between the two corners.
func TestHuntOrcExit(t *testing.T) {
	root := os.Getenv("TEST_TRIO_PACK")
	if root == "" {
		t.Skip("requires local CT0 geodata")
	}
	r, err := loadRegion(filepath.Join(root, "data/geodata"))
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range []point{{-51080, -112037, -232}, {-51164, -115071, -176}} {
		from := point{-56733, -113459, -672}
		var w huntWalk
		now := time.Now()
		for range 12 {
			if distance3(from, goal) <= 240 {
				break
			}
			via, ok := w.waypoint(r, from, goal, now)
			if ok {
				if distance2(from, via) > 2401 {
					t.Fatal("long click", via)
				}
				for _, dest := range r.destinations(from, via) {
					from = dest
				}
			}
			now = now.Add(3 * time.Second)
		}
		if distance3(from, goal) > 240 {
			t.Fatal("blocked", from, goal)
		}
	}
}
