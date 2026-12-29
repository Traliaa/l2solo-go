package interlude

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestKillRates(t *testing.T) {
	var r liveRates
	if r.current() != (rewardRates{1, 1, 1, 1}) {
		t.Fatal("defaults")
	}
	if !r.apply([]byte(`{"General.expRate":"2","General.spRate":"3","General.adenaRate":"1.5","General.dropChanceRate":"4"}`)) {
		t.Fatal("valid snapshot")
	}
	for _, bad := range []string{"null", "{", `{"General.expRate":"NaN"}`, `{"General.spRate":"0"}`, `{"General.dropChanceRate":"10001"}`} {
		if r.apply([]byte(bad)) || r.current() != (rewardRates{2, 3, 1.5, 4}) {
			t.Fatal(bad)
		}
	}
	rates := r.current()
	d := &npcData{Level: 1}
	d.Reward.XP, d.Reward.SP = 29, 2
	a := &participant{id: 1}
	a.here.Store(&presence{level: 1})
	n := &npc{data: d}
	n.damage = map[*participant]int64{a: 10}
	shares, id := n.splitRated(nil, 0, rates)
	if id != 1 || len(shares) != 1 || shares[0].xp != 58 || shares[0].sp != 6 {
		t.Fatal(shares)
	}
	if rates.amount(57, 3) != 5 || rates.amount(99, 3) != 3 {
		t.Fatal("currency")
	}
	d.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Chance: 25}, {ID: 99, Chance: 25}}}}
	random := func() float64 { return .75 }
	got := d.rollRated(1, random, rates.drop)
	if len(got) != 1 || got[0].ID != 99 || len(d.roll(1, random)) != 0 || len(d.rollRated(20, random, rates.drop)) != 0 {
		t.Fatal(got)
	}
}

func TestRateRefreshPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_CT0_RATES_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	exec := func(q string) {
		t.Helper()
		if _, e := db.ExecContext(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE TEMP TABLE bot_profile (revision bigint, server_id integer, settings jsonb)")
	exec(`INSERT INTO pg_temp.bot_profile VALUES (1,1,'{}'),(1,2,'{"General.expRate":"2"}')`)
	var g, first Game
	g.server.ID = 2
	first.server.ID = 1
	first.WatchRates(ctx, db)
	g.WatchRates(ctx, db)
	if g.rates.current() != (rewardRates{2, 1, 1, 1}) {
		t.Fatal("initial")
	}
	exec(`UPDATE pg_temp.bot_profile SET revision=2, settings='{"General.spRate":"5","General.adenaRate":"4"}' WHERE server_id=2`)
	deadline := time.Now().Add(8 * time.Second)
	for g.rates.current() != (rewardRates{1, 5, 4, 1}) {
		if time.Now().After(deadline) {
			t.Fatal("refresh timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if first.rates.current() != (rewardRates{1, 1, 1, 1}) {
		t.Fatal("cross-world update")
	}
}
