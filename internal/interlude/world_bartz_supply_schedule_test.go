package interlude

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBartzSupplyScheduleBoundary(t *testing.T) {
	start := time.Unix(42, 0)
	now := start.Add(-time.Millisecond)
	s := bartzSupplySchedule{clock: func() time.Time { return now }}
	s.finish(start)
	if s.spent != 0 {
		t.Fatal("negative clock")
	}
	var c bartzClanClock
	now = start.Add(supplyBudget - time.Nanosecond)
	s.finish(start)
	if !s.begin(&c) {
		t.Fatal("early refusal")
	}
	now = start.Add(time.Nanosecond)
	s.finish(start)
	if s.begin(&c) || s.spent != 650*time.Millisecond || c.deferred != 1 {
		t.Fatal("exact boundary")
	}
}

func scheduleFixture(t *testing.T) *worldTrio {
	t.Helper()
	for _, flag := range []string{supplyScheduleFlag, clanTreasuryFlag, clanGearFlag, clanSupplyFlag, clanRestockFlag, clanLedgerFlag, clanExpeditionFlag} {
		t.Setenv(flag, "1")
	}
	// No eligible party. A real plan scan advances the cursor and cooldown
	// without dereferencing either of these DB sentinels.
	g := &Game{db: &sql.DB{}, q: &storage.Queries{}}
	g.nobleSkills = []skillDefinition{{ID: 1323}}
	g.server.ID = 1
	return &worldTrio{g: g, parties: []*huntingParty{nil, nil}}
}

func TestBartzSupplyScheduleFairness(t *testing.T) {
	w := scheduleFixture(t)
	plans := &w.clanPlans
	now := time.Unix(44, 0)
	run := func() {
		t.Helper()
		at := now
		clock := func() time.Time { v := at; at = now.Add(supplyBudget); return v }
		if p, err := w.runBartzClanPlans(now, clock); p != nil || err != nil || plans.schedule.spent != supplyBudget || plans.schedule.clock != nil {
			t.Fatal("bad pass", err)
		}
		if !plans.expedition.next.After(now) || !plans.supply.next.After(now) {
			t.Fatal("blocked expedition or settlement")
		}
	}
	plans.restock.turn = 1
	for n := 1; n <= 12; n++ {
		run()
		if int(plans.gear.deferred) != n || int(plans.restock.deferred) != n || plans.restock.turn != 1 || !plans.gear.next.IsZero() || !plans.restock.next.IsZero() {
			t.Fatal("shifted waiting job", n)
		}
		now = now.Add(6 * time.Second)
	}
	run()
	if plans.gear.deferred != 0 || !plans.gear.next.After(now) || plans.restock.deferred != 12 || !plans.restock.next.IsZero() {
		t.Fatal("one overdue job per pass")
	}
	now = now.Add(6 * time.Second)
	run()
	if plans.gear.deferred != 1 || plans.restock.deferred != 0 || !plans.restock.next.After(now) {
		t.Fatal("starved second job")
	}
	if _, err := w.tryBartzClanPlans(now); err != nil || plans.gear.deferred != 0 || !plans.gear.next.After(now) {
		t.Fatal("fresh allowance", err)
	}
}

func TestBartzSupplyScheduleScope(t *testing.T) {
	for _, why := range []string{"off", "qa", "world", "cooldown", "disabled"} {
		t.Run(why, func(t *testing.T) {
			w := scheduleFixture(t)
			now := time.Now()
			plans := &w.clanPlans
			plans.gear.deferred = 4
			switch why {
			case "off":
				t.Setenv(supplyScheduleFlag, "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "cooldown":
				plans.gear.next = now.Add(time.Hour)
			case "disabled":
				t.Setenv(clanGearFlag, "")
			}
			old := plans.gear
			calls := 0
			clock := func() time.Time { calls++; return now.Add(time.Duration(calls) * time.Second) }
			if _, err := w.runBartzClanPlans(now, clock); err != nil {
				t.Fatal(err)
			}
			if why == "off" {
				if calls != 0 || !plans.gear.next.After(now) {
					t.Fatal("changed original order")
				}
			} else if plans.gear != old {
				t.Fatal("counted an ineligible attempt")
			}
			if (why == "qa" || why == "world") && calls != 0 {
				t.Fatal("out of scope")
			}
		})
	}
}

func TestBartzSupplyScheduleComplete(t *testing.T) {
	w, p, _ := clanPlanFixture(t)
	t.Setenv(clanGearFlag, "1")
	w.g.db = &sql.DB{}
	w.g.q = &storage.Queries{}
	plans := &w.clanPlans
	now := time.Now()
	at := now
	plans.schedule.clock = func() time.Time { return at }
	failure := errors.New("database failure")
	for _, err := range []error{failure, nil} {
		plans.gear = bartzClanClock{}
		plans.schedule.spent = 0
		got, e := w.clanPlan(now, clanGearFlag, &plans.gear, func(*huntingParty, *play, time.Time) (bool, error) {
			at = at.Add(time.Second)
			return err == nil, err
		})
		if e != err || err == nil && got != p || err != nil && got != nil || plans.schedule.spent != time.Second {
			t.Fatal("interrupted or unaccounted operation", e)
		}
	}
}
