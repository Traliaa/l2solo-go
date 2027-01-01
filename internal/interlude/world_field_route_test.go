package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestOrdinaryMissingMerchantReturn(t *testing.T) {
	for _, mode := range []string{"stationary", "deadline", "save failed", "readmit", "return timeout", "other world"} {
		t.Run(mode, func(t *testing.T) { checkMissingMerchantReturn(t, mode) })
	}
}

func checkMissingMerchantReturn(t *testing.T, mode string) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	db := &qaErrandDB{}
	g := &Game{q: storage.New(db)}
	g.server.ID = 1
	g.geo = geo
	c := fixtureRoster()[0]
	c.mods = &statMods{}
	c.hp = 100
	g.classes, g.mods = roster{0: c}, c.mods
	user := "w1_starter_4"
	field := point{spawnX, spawnY, spawnZ}
	s := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: user, worldBot: true, inside: true,
		selected: &character{OwnerName: user, ObjectID: 1, PosX: field.x, PosY: field.y, PosZ: field.z}, visible: make(map[int32]*npc), cell: cellID(field)}
	s.enter()
	defer s.leave()
	vendor := &npc{id: 71, data: &npcData{ID: 30101, Type: "Merchant"}, point: point{field.x + 512, field.y, field.z}}
	now := time.Now()
	run := &supplyRun{vendor: vendor, field: field}
	step := courseStep{npc: vendor.data.ID, list: 42, restock: run}
	p := &huntingParty{members: []*play{s}, campus: &courseMap{errands: true}, trip: &courseTrip{actor: s, step: step, target: vendor, until: now.Add(8 * time.Minute)}}
	tick := func(at time.Time) bool {
		t.Helper()
		s.advance(at)
		busy, err := p.coursePulse(at)
		if err != nil {
			t.Fatal(err)
		}
		return busy
	}
	if !tick(now) || len(s.move.path) == 0 || s.errand == nil {
		t.Fatal("no outbound trip", db.calls)
	}
	now = now.Add(15 * time.Second)
	if !tick(now) || position(s.selected) != vendor.point || s.errand.HeadingBack {
		t.Fatal("did not reach missing shop", position(s.selected), db.calls)
	}
	now = now.Add(20 * time.Second)
	switch mode {
	case "other world":
		g.server.ID = 2
		if tick(now) || p.trip != nil || s.errand != nil {
			t.Fatal("unexpected fallback in other world")
		}
		return
	case "deadline":
		now = p.trip.until
	case "save failed":
		db.fail = "ReturningErrand"
		if busy, err := p.coursePulse(now); !busy || err != errRefused || s.errand == nil || s.errand.HeadingBack || p.trip == nil || p.trip.back {
			t.Fatal("lost intent after write failure", err, db.calls)
		}
		db.fail = ""
	}
	if !tick(now) || p.trip == nil || !p.trip.back || s.errand == nil || !s.errand.HeadingBack {
		t.Fatal("lost field before returning", position(s.selected), db.calls)
	}
	if mode == "readmit" {
		p.trip = nil
		p.resumeErrand(now)
		if p.trip == nil || !p.trip.back || p.trip.target != nil || p.trip.step.restock.field != field {
			t.Fatal("unexpected shop replay")
		}
	}
	if mode == "return timeout" {
		if tick(p.trip.until) || p.trip != nil || s.errand != nil {
			t.Fatal("unbounded return")
		}
		return
	}
	if !tick(now.Add(time.Second)) || len(s.move.path) == 0 || position(s.selected) != vendor.point {
		t.Fatal("no return walk")
	}
	now = now.Add(16 * time.Second)
	if tick(now) || position(s.selected) != field || s.errand != nil || p.trip != nil || s.nextSupply != now.Add(time.Minute) || len(s.bag()) != 0 || s.selected.Xp != 0 {
		t.Fatal("failed to return", position(s.selected), db.calls)
	}
	if len(db.calls) < 4 || db.calls[len(db.calls)-2] != "SaveInterludePosition" || db.calls[len(db.calls)-1] != "FinishErrand" {
		t.Fatal("missing position commit", db.calls)
	}
}
