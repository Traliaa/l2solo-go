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

func TestTombEntryRules(t *testing.T) {
	a, b := &participant{id: 1}, &participant{id: 2}
	r := &partyRoster{members: []*participant{a, b, {id: 3}, {id: 4}}}
	now := time.Date(2026, 1, 1, 23, 55, 0, 0, time.UTC)
	for _, tc := range []struct {
		offset time.Duration
		leader *participant
		r      *partyRoster
		busy   bool
		want   string
	}{
		{0, a, nil, false, "-SP"}, {0, b, r, false, "-NL"}, {0, a, r, true, "-FULL"}, {0, a, &partyRoster{members: r.members[:3]}, false, "-SP"},
		{-time.Nanosecond, a, r, false, "-NE"}, {0, a, r, false, ""}, {5*time.Minute - time.Nanosecond, a, r, false, ""}, {5 * time.Minute, a, r, false, "-NE"},
	} {
		if got := tombCheck(now.Add(tc.offset), tc.leader, tc.r, tc.busy); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	for _, stage := range []int32{-1, 0, 1, 2, 3} {
		if tombQuestOK(stage, true) != (stage == 1 || stage == 2) || tombQuestOK(stage, false) != (stage == 1 || stage == 2 || stage == -1) {
			t.Fatal(stage)
		}
	}
	a.questRadius, b.questRadius = 10, 5
	b.here.Store(&presence{point: point{z: 715}})
	if !tombNear(a, b, point{}) {
		t.Fatal("range boundary")
	}
	b.here.Store(&presence{point: point{z: 716}})
	if tombNear(a, b, point{}) {
		t.Fatal("out of range")
	}
}

func TestTombClaimReplay(t *testing.T) {
	var entry tombEntry
	now := time.Now()
	v := tombVisit{manager: 31921, expires: now.Add(50 * time.Minute), actors: []*participant{{id: 1}, {id: 2}}}
	first := entry.claim(now, v)
	if first == nil || entry.claim(now, v) != nil {
		t.Fatal("duplicate admission")
	}
	other := v
	other.manager = 31922
	other.actors = []*participant{{id: 2}}
	if entry.claim(now, other) != nil {
		t.Fatal("relogin double payment")
	}
	other.actors = []*participant{{id: 3}}
	if entry.claim(now, other) == nil {
		t.Fatal("independent hall blocked")
	}
	entry.release(v.manager, first)
	if entry.claim(now, v) == nil {
		t.Fatal("rollback blocked retry")
	}
	entry.release(v.manager, first)
	if entry.claim(now, v) != nil {
		t.Fatal("late rollback cleared newer visit")
	}
	next := v
	next.expires = v.expires.Add(time.Hour)
	if entry.claim(v.expires, next) == nil {
		t.Fatal("expired claim")
	}
}

type tombExec struct {
	storage.DBTX
	calls []string
	stale bool
}

func (e *tombExec) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	e.calls = append(e.calls, strings.Fields(query)[2])
	if e.stale {
		return driver.RowsAffected(0), nil
	}
	return driver.RowsAffected(1), nil
}

func TestTombPrice(t *testing.T) {
	a := &participant{id: 9}
	stock := []storage.InterludeItem{
		{ObjectID: 10, ItemID: 7075, Quantity: 2, EquippedSlot: -1},
		{ObjectID: 11, ItemID: 7260, Quantity: 3, EquippedSlot: -1},
		{ObjectID: 12, ItemID: 7262, Quantity: 1, EquippedSlot: -1},
	}
	c, slots := tombPrice(a, stock)
	if slots != 2 || !c.brooch || len(c.keys) != 1 {
		t.Fatal(c, slots)
	}
	db := &tombExec{}
	if err := c.pay(t.Context(), storage.New(db)); err != nil || strings.Join(db.calls, ",") != "SpendStack,RemoveStack" {
		t.Fatal(db.calls, err)
	}
	db.calls = nil
	db.stale = true
	if err := c.pay(t.Context(), storage.New(db)); !errors.Is(err, errRefused) || len(db.calls) != 1 {
		t.Fatal(db.calls, err)
	}
	stock[0].Quantity = 1
	c, slots = tombPrice(a, stock[:2])
	if slots != 1 || c.brooch || c.used.ObjectID != 0 {
		t.Fatal(c, slots)
	}
	c, _ = tombPrice(a, stock[1:])
	if err := c.pay(t.Context(), nil); !errors.Is(err, errRefused) {
		t.Fatal("missing pass")
	}
	defs := itemDefs{7075: {weight: 1}}
	stock[0].Quantity = 79
	if tombOverloaded(stock[:1], defs, 100) {
		t.Fatal("below threshold")
	}
	stock[0].Quantity++
	if !tombOverloaded(stock[:1], defs, 100) {
		t.Fatal("80 percent")
	}
}

func TestTombDialogSource(t *testing.T) {
	s, _ := peerPair(t)
	n := &npc{id: 707, data: &npcData{ID: 31921}, point: position(s.selected)}
	s.visible = map[int32]*npc{n.id: n}
	pages := map[string]string{"quest": `<a action="bypass -h Script FourSepulchers ENTER">`, "-SP": "party"}
	s.game.dwarves = &dwarfPack{managers: map[int32]map[string]string{31921: pages}}
	s.target, s.pageSource, s.page = n.id, n, `<a action="bypass Script">`
	s.journal[620] = 1
	if ok, _ := s.dwarfDialog(tombEnter); ok {
		t.Fatal("unauthorized bypass")
	}
	for _, cmd := range []string{"Script", tombEnter} {
		if ok, err := s.dwarfDialog(cmd); err != nil || !ok {
			t.Fatal(cmd, err)
		}
	}
	if s.page != pages["-SP"] {
		t.Fatal(s.page)
	}
	if ok, _ := s.dwarfDialog(tombEnter); ok {
		t.Fatal("replayed bypass")
	}
}

func TestTombPaymentRequiresEncounter(t *testing.T) {
	var entry tombEntry
	db := &tombExec{}
	q := storage.New(db)
	now := time.Now()
	a := &participant{id: 1}
	visit := tombVisit{manager: 31921, actors: []*participant{a}, expires: now.Add(50 * time.Minute)}
	cost := []tombCost{{actor: a, pass: storage.InterludeItem{ObjectID: 10, ItemID: 7075, Quantity: 1, EquippedSlot: -1}, brooch: true}}
	if c, err := entry.prepare(t.Context(), q, now, visit, cost); c != nil || !errors.Is(err, errRefused) || len(db.calls) != 0 {
		t.Fatal("charged without encounter", err)
	}
	entry.stage = func(context.Context, *storage.Queries, tombVisit) error { return context.DeadlineExceeded }
	c, err := entry.prepare(t.Context(), q, now, visit, cost)
	if c == nil || !errors.Is(err, context.DeadlineExceeded) || len(db.calls) != 0 {
		t.Fatal("charged on failed handoff", err)
	}
	entry.release(visit.manager, c)
	entry.stage = func(context.Context, *storage.Queries, tombVisit) error { return nil }
	if _, err = entry.prepare(t.Context(), q, now, visit, cost); err != nil || len(db.calls) != 1 || db.calls[0] != "RemoveStack" {
		t.Fatal(err, db.calls)
	}
	if _, err = entry.prepare(t.Context(), q, now, visit, cost); !errors.Is(err, errTombTaken) || len(db.calls) != 1 {
		t.Fatal("repeated payment", err, db.calls)
	}
}
