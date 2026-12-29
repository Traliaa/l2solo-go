//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"maps"
	"testing"
	"time"
)

// Require an actual synchronous WAL sender on the current timeline.
func checkSync(t *testing.T, db *sql.DB, port int) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var flushed string
	if err := db.QueryRowContext(ctx, "SELECT pg_current_wal_flush_lsn()::text").Scan(&flushed); err != nil {
		t.Fatal(err)
	}
	for {
		var timeline string
		var ready bool
		err := db.QueryRowContext(ctx, `SELECT left(pg_walfile_name(pg_current_wal_lsn()),8),
 inet_server_port()=$1 AND NOT pg_is_in_recovery() AND current_setting('synchronous_commit')='remote_apply'
 AND current_setting('fsync')='on' AND current_setting('full_page_writes')='on'
 AND EXISTS(SELECT FROM pg_stat_replication WHERE application_name='lootreplica' AND state='streaming' AND sync_state='sync' AND replay_lsn >= $2::text::pg_lsn)`, port, flushed).Scan(&timeline, &ready)
		if err != nil {
			t.Fatal(err)
		}
		if ready {
			t.Logf("primary timeline=%s streaming sync remote_apply replay >= %s", timeline, flushed)
			return timeline
		}
		select {
		case <-ctx.Done():
			t.Fatal("synchronous standby not ready")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

type replicaSnapshot struct {
	plans map[string]string
	items map[int32][5]int32
}

func (s replicaSnapshot) equal(other replicaSnapshot) bool {
	return maps.Equal(s.plans, other.plans) && maps.Equal(s.items, other.items)
}

func readReplica(t *testing.T, db *sql.DB, standby bool, port int) replicaSnapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var expected bool
	must(db.QueryRowContext(ctx, "SELECT pg_is_in_recovery()=$1 AND inet_server_port()=$2", standby, port).Scan(&expected))
	if !expected {
		t.Fatal("unexpected PostgreSQL role or port")
	}
	s := replicaSnapshot{plans: map[string]string{}, items: map[int32][5]int32{}}
	plans, e := db.QueryContext(ctx, `SELECT batch,created_at::text||'/'||coalesce(delivered_at::text,'pending')||'/'||encode(plan,'hex') FROM public.local_loot_journal`)
	must(e)
	defer func() { _ = plans.Close() }()
	for plans.Next() {
		var id, data string
		must(plans.Scan(&id, &data))
		s.plans[id] = data
	}
	must(plans.Err())
	items, e := db.QueryContext(ctx, "SELECT object_id,character_id,item_id,quantity,equipped_slot,enchant_level FROM interlude_items")
	must(e)
	defer func() { _ = items.Close() }()
	for items.Next() {
		var id int32
		var v [5]int32
		must(items.Scan(&id, &v[0], &v[1], &v[2], &v[3], &v[4]))
		s.items[id] = v
	}
	must(items.Err())
	return s
}
