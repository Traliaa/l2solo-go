//go:build localdev && botworldtest

package interlude

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	"l2solo/internal/botconfig"
	"l2solo/internal/storage"
)

func TestManagedBots(t *testing.T) {
	db := botWorldDB(t, "TEST_MANAGED_DB")
	g := huntFixture(t, db, 5, false)()
	configureHunt(g, 1)
	g.npcs = nil
	g.mobiles = nil
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Two roles deliberately disagree with the account names.
	g.classes[4], g.classes[1], g.classes[15] = g.classes[0], g.classes[0], g.classes[10]
	_, err := db.ExecContext(ctx, `UPDATE interlude_characters SET class_id=CASE WHEN owner_name LIKE '%tank' THEN 1 WHEN owner_name LIKE '%dps' THEN 4 ELSE 15 END;
 INSERT INTO interlude_bags SELECT object_id FROM interlude_characters`)
	must(err)
	_, err = db.ExecContext(ctx, "INSERT INTO game_servers(id, name, address, port, chronicle) VALUES (1,'Solo','127.0.0.1',7777,'interlude'),(2,'Reserve','127.0.0.1',7778,'interlude')")
	must(err)
	g.server.ID = 1
	g.ln, err = net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	defer func() { _ = g.ln.Close() }()
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "managed")
	g.server.ID = 2
	if loop, e := g.localGroups(g.ln.Addr()); e != nil || loop != nil {
		t.Fatal("managed fixtures leaked to another world")
	}
	g.server.ID = 1
	if _, e := g.localGroups(&net.TCPAddr{IP: net.IPv4zero}); e == nil {
		t.Fatal("public listener accepted")
	}
	loop, err := g.localGroups(g.ln.Addr())
	must(err)
	must(g.prepareLocalLoot(ctx))
	must(g.restoreVisible(ctx))
	save := func(enabled bool, limit int, changes ...string) int64 {
		profile, e := g.q.BotSettings(ctx, g.server.ID)
		must(e)
		v := botconfig.Defaults()
		v["BotPopulation.enabled"] = strconv.FormatBool(enabled)
		v["BotPopulation.maxPlayingPopulation"] = strconv.Itoa(limit)
		for i := 0; i < len(changes); i += 2 {
			v["BotPopulation."+changes[i]] = changes[i+1]
		}
		raw, e := json.Marshal(v)
		must(e)
		revision, e := g.q.UpdateBotSettings(ctx, storage.UpdateBotSettingsParams{ServerID: g.server.ID, Revision: profile.Revision, Settings: raw, Credential: []byte{}, Actor: "operator"})
		must(e)
		return revision
	}
	rev := save(false, 3)
	done := make(chan error, 1)
	go func() { done <- loop(ctx) }()
	wait := func(revision int64, active int) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case e := <-done:
				t.Fatalf("bot loop exited: %v", e)
			case <-time.After(100 * time.Millisecond):
			}
			var got int
			var state string
			e := db.QueryRowContext(ctx, "SELECT active,state FROM public.local_bot_runtime WHERE world=1 AND revision=$1", revision).Scan(&got, &state)
			if e == nil && got == active && (state == "running" && active > 0 || (state == "off" || state == "waiting") && active == 0) {
				g.mu.Lock()
				n := len(g.active)
				g.mu.Unlock()
				if n != active {
					t.Fatalf("reported %d active %d", got, n)
				}
				t.Logf("revision=%d state=%s active=%d", revision, state, got)
				return
			}
		}
		t.Fatal("configuration not applied", revision, active)
	}
	wait(rev, 0)
	wait(save(true, 6, "backgroundPartyEnabled", "false"), 0)
	wait(save(true, 6, "backgroundResolverEnabled", "false"), 0)
	wait(save(true, 6, "maxActivationsPerScan", "2"), 3)
	wait(save(true, 6, "maxActivationsPerScan", "3"), 6)
	wait(save(true, 6, "speechLanguage", "pt", "ambientScenesEnabled", "false"), 6)
	wait(save(true, 6, "speechLanguage", "ru", "ambientScenesEnabled", "true"), 6)
	wait(save(true, 3), 3)
	wait(save(true, 7), 6)
	wait(save(true, 1700), 12)
	wait(save(false, 12), 0)
	_, err = db.ExecContext(ctx, "UPDATE player_accounts SET disabled=false WHERE username LIKE 'localbot%healer' AND username<>'localbot1healer'")
	must(err)
	wait(save(true, 12), 3)
	wait(save(true, 2), 0)
	wait(save(true, 3), 3)
	cancel()
	must(<-done)
	if len(g.active) != 0 {
		t.Fatal("sessions retained")
	}
}
