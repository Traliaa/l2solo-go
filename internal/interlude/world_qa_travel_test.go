package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQATownExit(t *testing.T) {
	now := time.Now()
	for _, step := range []courseStep{
		{npc: 30561, restock: &supplyRun{}},
		{npc: 30137, restock: &supplyRun{}, sale: &lootSale{}},
		{npc: 30527, lesson: skillLearn{ID: 150, Level: 1}},
	} {
		s := &play{selected: &character{Xp: 3500, PosX: -44030, PosY: -115421, PosZ: -216}}
		from := position(s.selected)
		trip := &courseTrip{actor: s, step: step, back: true}
		p := huntingParty{members: []*play{s}, trip: trip, fieldLevel: 5, home: point{x: 1000}}
		if p.qaOptionalTrip() || p.trip != trip {
			t.Fatal("ordinary bot changed")
		}
		s.qaPilot = true
		if busy, err := p.qaResumeHunt(now); busy || err != nil || p.trip != nil || p.fieldLevel != 0 || p.home != from || position(s.selected) != from || !s.qaHunting(now) {
			t.Fatal("did not release for hunting", step.npc)
		}
		if step.lesson.ID != 0 && s.qaTravel.reason != "lesson_not_learned" {
			t.Fatal(s.qaTravel)
		}
		if s.qaHunting(now.Add(5 * time.Minute)) {
			t.Fatal("indefinite pause")
		}
		s.selected.Xp++
		if s.qaHunting(now) {
			t.Fatal("XP did not reopen errands")
		}
		p.trip = &courseTrip{actor: s, back: true, step: courseStep{trial: 402}}
		if p.qaOptionalTrip() {
			t.Fatal("quest interrupted")
		}
	}
}

func TestQAWalkLoop(t *testing.T) {
	now := time.Now()
	var q qaTravel
	goal := point{x: 2000}
	for i := range 6 {
		if q.stalled(now.Add(time.Duration(i)*10*time.Second), point{x: -200 * int32(i%2)}, goal) {
			t.Fatal(i)
		}
	}
	if !q.stalled(now.Add(time.Minute), point{}, goal) || q.stalled(now.Add(time.Minute), point{x: 100}, goal) {
		t.Fatal(q)
	}
	q.rejected = 3
	if !q.stalled(now.Add(time.Minute), point{x: 100}, goal) {
		t.Fatal("ignored rejected movement")
	}
}

func TestQATalkPoint(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	from, to := point{spawnX, spawnY, spawnZ}, point{spawnX + 500, spawnY, spawnZ}
	at, ok := r.qaTalkPoint(from, to)
	if !ok || at == to || distance3(at, to) > 220 || !r.canMoveToTarget(from, at, geoPolicy{}) || !r.canSeeTarget(at, to) {
		t.Fatal(at)
	}
	to.z += 600
	if _, ok = r.qaTalkPoint(from, to); ok {
		t.Fatal("accepted a different floor")
	}
}

func TestQAFieldDetourTimeout(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := responseFighter(t, r, point{spawnX + 80, spawnY, spawnZ})
	s.qaPilot = true
	s.inside = true
	now := time.Now()
	old := point{spawnX + 3000, spawnY, spawnZ}
	p := huntingParty{members: []*play{s}, home: old}
	from := position(s.selected)
	if p.qaAvoidField(now) || !p.qaAvoidField(now.Add(time.Minute)) || p.survey.avoid != old || p.home != from || position(s.selected) != from {
		t.Fatal("failed to retire stalled field", s.qaTravel)
	}
}

type qaErrandDB struct {
	storage.DBTX
	calls []string
	fail  string
}

func (d *qaErrandDB) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	name := strings.Fields(query)[2]
	d.calls = append(d.calls, name)
	if name == d.fail {
		return nil, errRefused
	}
	return driver.RowsAffected(1), nil
}

func TestQAReturningErrand(t *testing.T) {
	now := time.Now()
	for _, failure := range []string{"SaveInterludePosition", "FinishErrand", ""} {
		for _, shop := range []int32{0, 42} {
			db := &qaErrandDB{fail: failure}
			s := &play{ctx: t.Context(), qaPilot: true, inside: true, selected: &character{ObjectID: 3}, game: &Game{q: storage.New(db)}, move: motion{dirty: true}, errand: &storage.BotErrand{Actor: 3, Shop: shop, HeadingBack: true}}
			p := huntingParty{members: []*play{s}, campus: &courseMap{errands: true}}
			p.resumeErrand(now)
			trip := p.trip
			if trip == nil || !trip.back || trip.target != nil || (trip.step.sale != nil) != (shop == 0) {
				t.Fatal("trade replay", trip)
			}
			busy, err := p.coursePulse(now)
			if failure != "" {
				if !busy || !errors.Is(err, errRefused) || p.trip != trip || s.errand == nil || s.qaHunting(now) {
					t.Fatal("lost return", failure, db.calls)
				}
				if failure == "SaveInterludePosition" && len(db.calls) != 1 {
					t.Fatal(db.calls)
				}
				db.fail = ""
				busy, err = p.coursePulse(now)
			}
			if busy || err != nil || s.errand != nil || p.trip != nil || !s.qaHunting(now) || db.calls[0] != "SaveInterludePosition" || db.calls[len(db.calls)-1] != "FinishErrand" {
				t.Fatal(db.calls, err)
			}
			if shop == 0 && !s.nextUnload.Equal(now.Add(2*time.Minute)) || shop != 0 && !s.nextSupply.Equal(now.Add(time.Minute)) {
				t.Fatal("cooldown", shop)
			}
			p.resumeErrand(now)
			if p.trip != nil {
				t.Fatal("repeated return")
			}
		}
	}
}

func TestQARejectedWalkKeepsFailedErrand(t *testing.T) {
	now := time.Now()
	dest := point{x: 1000}
	db := &qaErrandDB{fail: "FinishErrand"}
	s := &play{ctx: t.Context(), qaPilot: true, selected: &character{ObjectID: 3}, game: &Game{q: storage.New(db)}, errand: &storage.BotErrand{Actor: 3}}
	s.qaTravel = qaTravel{deadline: now.Add(time.Minute), goal: dest, best: 1000, rejected: 3}
	trip := &courseTrip{actor: s, step: courseStep{restock: &supplyRun{}, sale: &lootSale{}}}
	p := huntingParty{members: []*play{s}, trip: trip}
	if busy, err := p.qaTripWalk(dest, now); !busy || !errors.Is(err, errRefused) || p.trip != trip || s.errand == nil || !s.nextUnload.IsZero() {
		t.Fatal(err)
	}
	db.fail = ""
	if busy, err := p.qaTripWalk(dest, now); busy || err != nil || p.trip != nil || s.errand != nil || !s.nextUnload.Equal(now.Add(5*time.Minute)) {
		t.Fatal(err)
	}
}
