package interlude

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"l2solo"
	"l2solo/internal/storage"
)

func TestWorldOneTrio(t *testing.T) {
	raw := os.Getenv("TEST_TRIO_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("pgx", raw)
	must(err)
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname='public'").Scan(&count))
	if count != 0 {
		t.Fatal("nonempty database")
	}
	goose.SetBaseFS(l2solo.Assets)
	must(goose.SetDialect("postgres"))
	must(goose.Up(db, "migrations"))
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query); must(e) }
	exec(`CREATE ROLE l2solo_game; CREATE ROLE l2solo_web;
 INSERT INTO game_servers(id,name,address,port,chronicle) VALUES (1,'Solo','127.0.0.1',7777,'interlude'),(2,'Second','127.0.0.1',7778,'interlude');
 INSERT INTO player_accounts(username,password_hash) VALUES ('world1_trio_11','ordinary');
 INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z) VALUES ('world1_trio_11',0,'AldenValeX',0,0,0,0,0,-71354,258267,-3104)`)
	install, err := os.ReadFile("../../scripts/world_one_trio.sql")
	must(err)
	// Even a final character name collision must roll back all account inserts.
	exec("UPDATE interlude_characters SET name='CorinVale' WHERE owner_name='world1_trio_11'")
	setup, e := db.Conn(ctx)
	must(e)
	if _, e = setup.ExecContext(ctx, string(install)); e == nil {
		t.Fatal("adopted existing name")
	}
	_, e = setup.ExecContext(ctx, "ROLLBACK")
	must(e)
	must(setup.Close())
	exec("UPDATE interlude_characters SET name='AldenValeX' WHERE owner_name='world1_trio_11'")
	exec(string(install))
	exec(`BEGIN; SET LOCAL ROLE l2solo_game;
 SELECT * FROM public.world_one_trio_ready;
 SELECT revision,settings FROM public.bot_profile WHERE server_id=1;
 UPDATE public.local_bot_runtime SET revision=0,active=0,state='off',seen=now() WHERE world=1;
 SET LOCAL ROLE l2solo_web; SELECT world,revision,active,state,seen FROM public.local_bot_runtime; ROLLBACK;`)
	exec("UPDATE interlude_characters SET owner_name='world1_trio_11',slot=1 WHERE name='BrinaVale'")
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM world_one_trio_ready").Scan(&count))
	if count != 2 {
		t.Fatal("substituted owner accepted")
	}
	exec("UPDATE interlude_characters SET owner_name='world1_trio_2',slot=0 WHERE name='BrinaVale'")
	for _, query := range []string{
		"UPDATE player_accounts SET disabled=false WHERE username='world1_trio_1'",
		"INSERT INTO player_accounts(username,password_hash) VALUES ('world1_trio_1','ordinary')",
		"INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face) VALUES ('world1_trio_11',1,'aldenvale',0,0,0,0,0)",
	} {
		if _, e := db.ExecContext(ctx, query); e == nil {
			t.Fatal("identity not protected", query)
		}
	}
	var pack gamePack
	if root := os.Getenv("TEST_TRIO_PACK"); root != "" {
		pack, err = loadGamePack(root, filepath.Join(root, "data/geodata"))
		must(err)
		t.Log("pack", pack.report.JSONFiles, len(pack.npcs))
	} else {
		pack.geo, err = parseRegion(flatMap(-3104))
		must(err)
		pack.classes = fixtureRoster()
		pack.mods = &statMods{}
		f := pack.classes[0]
		f.hp, f.mp, f.mSpeed, f.pSpeed, f.reach, f.mods = 100, 100, 333, 300, 60, pack.mods
		pack.classes[0] = f
	}
	g := &Game{gamePack: pack, db: db, q: storage.New(db), active: map[string]bool{}, pending: map[string]pass{}, reference: midnight(time.Now())}
	g.server.ID = 1
	t.Setenv("L2SOLO_WORLD_ONE_TRIO", "")
	if g.trioEnabled() {
		t.Fatal("implicit enable")
	}
	t.Setenv("L2SOLO_WORLD_ONE_TRIO", "1")
	g.server.ID = 2
	if g.trioEnabled() {
		t.Fatal("second world admitted")
	}
	g.server.ID = 1
	if !g.trioEnabled() {
		t.Fatal("first world refused")
	}
	if os.Getenv("TEST_TRIO_PACK") == "" {
		t.Run("client", func(t *testing.T) { testTrioClient(t, g) })
		if t.Failed() {
			return
		}
	}
	player := &play{ctx: ctx, game: g, user: "world1_trio_11", stream: &stream{Conn: &packetSink{}}}
	must(player.list(ctx))
	must(player.process(ctx, packet{13}.ints(0)))
	must(player.process(ctx, packet{3}))
	defer player.leave()
	player.publishPeer()
	enabled := `UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`
	exec(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"1700"}'`)
	done := make(chan error, 1)
	go func() { done <- (&worldTrio{g: g}).run(ctx) }()
	wait := func(n int) {
		t.Helper()
		until := time.Now().Add(8 * time.Second)
		for time.Now().Before(until) {
			select {
			case e := <-done:
				t.Fatalf("trio stopped %v", e)
			case <-time.After(100 * time.Millisecond):
			}
			var active int
			must(db.QueryRowContext(ctx, `SELECT coalesce((SELECT active FROM local_bot_runtime r JOIN bot_profile p ON r.world=p.server_id AND p.revision=r.revision WHERE r.world=1),-1)`).Scan(&active))
			if active == n {
				must(player.syncPeers())
				if len(player.peers) != n {
					t.Fatal("wrong visibility", len(player.peers))
				}
				for _, peer := range player.peers {
					if peer.actor.owner == player.user || peer.actor.roster() == nil || len(peer.actor.roster().members) != 3 {
						t.Fatal("unexpected party")
					}
				}
				t.Log("visible", n)
				return
			}
		}
		t.Fatal("timeout", n)
	}
	wait(0)
	exec(enabled)
	wait(3)
	must(player.process(ctx, packet{0x38}.text("AldenVale, пати").ints(0)))
	until := time.Now().Add(4 * time.Second)
	for !player.actor.pendingInvite.Load() && time.Now().Before(until) {
		time.Sleep(50 * time.Millisecond)
	}
	if !player.actor.pendingInvite.Load() || player.actor.roster() != nil {
		t.Fatal("missing invitation or automatic join")
	}
	must(player.process(ctx, packet{0x2a}.ints(1)))
	if r := player.actor.roster(); r == nil || len(r.members) != 4 {
		t.Fatal("player did not join")
	}
	t.Log("guest joined")
	if err := (&worldTrio{g: g}).run(ctx); err == nil {
		t.Fatal("second owner")
	}
	exec(`UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"false","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`)
	wait(0)
	if player.actor.roster() != nil {
		t.Fatal("stale roster")
	}
	exec(enabled)
	wait(3)
	cancel()
	must(<-done)
	must(player.syncPeers())
	if len(player.peers) != 0 || len(g.active) != 0 {
		t.Fatal("trio survived shutdown")
	}
}
