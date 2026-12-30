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
	if p.qaAvoidField(now, nil) || !p.qaAvoidField(now.Add(time.Minute), nil) || p.survey.avoid != old || p.home != from || position(s.selected) != from {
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

func TestQATownRestart(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	town := point{spawnX, spawnY, spawnZ}
	for _, mode := range []string{"hunt", "outbound", "return", "refused", "save_error", "ordinary"} {
		t.Run(mode, func(t *testing.T) {
			s, n := responseFighter(t, r, point{spawnX + 300, spawnY, spawnZ})
			s.qaPilot = mode != "ordinary"
			s.game.server.ID = 1
			db := &qaErrandDB{}
			s.game.q = storage.New(db)
			if mode == "save_error" {
				db.fail = "SaveInterludePosition"
			}
			if mode != "refused" {
				s.game.restart = restartMap{towns: map[string][]point{"talking_island_town": {town}}}
			}
			old := position(s.selected)
			s.health = 0
			s.huntWalk.retry = now.Add(time.Minute)
			s.qaTravel.rejected = 3
			p := huntingParty{members: []*play{s}, focus: n, home: old, fieldLevel: 1, fieldFound: true, nextField: now.Add(time.Minute), campus: &courseMap{grounds: map[int32][]*npc{1: {n}}}}
			until := now.Add(2 * time.Minute)
			if mode == "outbound" || mode == "return" || mode == "save_error" {
				s.errand = &storage.BotErrand{Actor: s.selected.ObjectID, Shop: 89, HeadingBack: mode == "return"}
				p.trip = &courseTrip{actor: s, until: until, stalled: now, step: courseStep{restock: &supplyRun{out: townLeg{gate: n}}, list: 89}}
			}
			a := qaActor{path: qaPaths[0], session: worldTrio{members: p.members}}
			a.snapshot()
			a.watch.observe(now, a.path, a.current)
			err := p.recoverMember(now, s)
			if mode == "save_error" {
				if !errors.Is(err, errRefused) || !s.move.dirty || p.trip == nil || s.errand == nil {
					t.Fatal("lost recovery state", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "refused" || mode == "ordinary" {
				if p.focus != n || p.home != old || len(db.calls) != 0 || (s.health <= 0) != (mode == "refused") {
					t.Fatal("unexpected restart", s.health, db.calls)
				}
				return
			}
			if s.health <= 0 || distance3(position(s.selected), town) > 80 || p.home != position(s.selected) || p.focus != nil || p.fieldFound || !s.huntWalk.retry.IsZero() || s.qaTravel.rejected != 0 || strings.Join(db.calls, ",") != "SaveInterludePosition" {
				t.Fatal("stale route", p.home, db.calls)
			}
			if mode == "hunt" {
				p.chooseField(now)
				if !p.fieldFound || !p.allowed(n, now) {
					t.Fatal("no new field")
				}
				a.snapshot()
				for i := 1; i <= qaLimit; i++ {
					reason, stop := a.watch.observe(now.Add(time.Duration(i)*qaInterval), a.path, a.current)
					if reason != "no_progress" || stop != (i == qaLimit) {
						t.Fatal("restart counted as progress", i, reason)
					}
				}
				return
			}
			if p.trip == nil || p.trip.back != (mode == "return") || p.trip.step.restock.out.gate != nil || !p.trip.stalled.IsZero() || p.trip.until != until || s.errand == nil {
				t.Fatal("lost trade direction or deadline")
			}
		})
	}
}

// Retain the observed start masks and the height of the 1800-unit
// projection. The surrounding walkable ground is a synthetic fixture.
func TestQAVillageExit(t *testing.T) {
	for _, tc := range []struct {
		from, field, projection point
		mask                    byte
	}{
		{point{-42568, -114872, -224}, point{-40412, -117988, -1920}, point{-41544, -116352, -1920}, 6},
		{point{124024, -189720, -2808}, point{126498, -193723, -2536}, point{124970, -191251, -2240}, 14},
	} {
		from := tc.from
		block := func(p point) int { return int((p.x&32767)/128*256 + (p.y&32767)/128) }
		data := flatMap(int16(from.z))
		le.PutUint16(data[3*block(tc.projection)+1:], uint16(tc.projection.z))
		i := 3 * block(from)
		terrain := append(data[:i:i], 1)
		for j := range 64 {
			mask := byte(15)
			if j == int((from.x>>4&7)*8+(from.y>>4&7)) {
				mask = tc.mask
			}
			terrain = cell(terrain, int16(from.z), mask)
		}
		tile, err := parseRegion(append(terrain, data[i+3:]...))
		if err != nil {
			t.Fatal(err)
		}
		geo := &region{tiles: map[[2]int32]*region{{(from.x >> 15) + 20, (from.y >> 15) + 18}: tile}}
		s := &play{qaPilot: true, game: &Game{gamePack: gamePack{geo: geo}}}
		now := time.Now()
		s.qaPlanWalk(from, tc.field, now)
		if !s.huntWalk.routed || s.huntWalk.goal != tc.field {
			t.Fatal("no route from village", from)
		}
		at := from
		for len(s.huntWalk.remaining) > 0 {
			next, ok := s.huntWalk.waypoint(geo, at, tc.field, now)
			if !ok || !geo.canMoveToTarget(at, next, geoPolicy{}) || next.z != from.z {
				t.Fatal("invalid turn", at, next)
			}
			at = next
		}
		if distance3(at, tc.field) >= distance3(from, tc.field) {
			t.Fatal("no approach", from, at)
		}
	}
}

// Silvera's east approach. Synthetic wall with a one-cell opening and
// the observed raised cell in front of it. The original 16 rays miss it.
func TestQASilveraDoor(t *testing.T) {
	from, to := point{115600, -182692, -1448}, point{115271, -182692, -1440}
	data := flatMap(-1440)
	for _, y := range []int32{-182568, -182696} {
		i := 3 * int((115528&32767)/128*256+(y&32767)/128)
		buf := append(data[:i:i], 1)
		for j := range 64 {
			x, cy := int32(115528&^127)+int32(j/8)*16+8, (y&^127)+int32(j%8)*16+8
			z, mask := int16(-1440), byte(15)
			if x == 115528 && cy != -182680 {
				mask = 13
			}
			if x == 115512 && cy == -182696 {
				z = -1272
			}
			buf = cell(buf, z, mask)
		}
		data = append(buf, data[i+3:]...)
	}
	tile, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &region{tiles: map[[2]int32]*region{{23, 12}: tile}}
	at, ok := r.qaTalkPoint(from, to)
	if !ok || at.z != to.z || distance3(at, to) > 220 || !r.canSeeTarget(at, to) || !r.canMoveToTarget(from, at, geoPolicy{}) || !r.huntSegmentOK(r.segment(from, at)) {
		t.Fatal("missed ground-floor approach", at)
	}
}
