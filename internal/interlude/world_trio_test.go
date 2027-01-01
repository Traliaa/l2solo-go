package interlude

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query); must(e) }
	if os.Getenv("TEST_TRIO_AID") == "1" {
		must(goose.UpTo(db, "migrations", 72))
		exec("CREATE ROLE l2solo_game; CREATE ROLE l2solo_web")
		must(goose.UpTo(db, "migrations", 73))
		var allowed bool
		must(db.QueryRowContext(ctx, `SELECT has_table_privilege('l2solo_game','public.bot_aid_memory','SELECT')
		 AND has_table_privilege('l2solo_game','public.bot_aid_memory','INSERT')
		 AND has_column_privilege('l2solo_game','public.bot_aid_memory','trust','UPDATE')
		 AND has_table_privilege('l2solo_game','public.bot_aid_memory','DELETE')
		 AND NOT has_table_privilege('l2solo_game','public.bot_aid_memory','TRUNCATE')
		 AND NOT has_table_privilege('l2solo_web','public.bot_aid_memory','SELECT,INSERT,UPDATE,DELETE')`).Scan(&allowed))
		if !allowed {
			t.Fatal("bot aid privileges")
		}
		must(goose.DownTo(db, "migrations", 72))
		must(db.QueryRowContext(ctx, "SELECT to_regclass('public.bot_aid_memory') IS NULL").Scan(&allowed))
		if !allowed {
			t.Fatal("empty aid journal survived downgrade")
		}
		must(goose.Up(db, "migrations"))
	} else if os.Getenv("TEST_TRIO_LEDGER") == "1" {
		must(goose.UpTo(db, "migrations", 69))
		exec("CREATE ROLE l2solo_game; CREATE ROLE l2solo_web")
		must(goose.Up(db, "migrations"))
		var ok bool
		must(db.QueryRowContext(ctx, `SELECT has_table_privilege('l2solo_game','public.bot_clan_issues','SELECT')
		 AND has_table_privilege('l2solo_game','public.bot_clan_issues','INSERT')
		 AND has_column_privilege('l2solo_game','public.bot_clan_issues','returned','UPDATE')
		 AND NOT has_column_privilege('l2solo_game','public.bot_clan_issues','issued','UPDATE')
		 AND NOT has_table_privilege('l2solo_game','public.bot_clan_issues','DELETE')
		 AND NOT has_table_privilege('l2solo_web','public.bot_clan_issues','SELECT,INSERT,UPDATE,DELETE')`).Scan(&ok))
		if !ok {
			t.Fatal("journal privileges")
		}
	} else {
		must(goose.Up(db, "migrations"))
		exec("CREATE ROLE l2solo_game; CREATE ROLE l2solo_web")
	}
	if os.Getenv("TEST_TRIO_ROSTER") == "1" {
		testWorldOneRoster(t, db)
		return
	}
	exec(`INSERT INTO game_servers(id,name,address,port,chronicle) VALUES (1,'Solo','127.0.0.1',7777,'interlude'),(2,'Second','127.0.0.1',7778,'interlude');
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
	mixed := os.Getenv("TEST_TRIO_MIXED") == "1"
	if mixed {
		if os.Getenv("TEST_TRIO_PACK") != "" {
			t.Fatal("mixed test uses fixture classes")
		}
		exec("SET l2solo.mixed_cedric='on';" + string(install))
	} else {
		exec(string(install))
	}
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
	g := &Game{autoLoot: true, gamePack: pack, db: db, q: storage.New(db), active: map[string]bool{}, pending: map[string]pass{}, reference: midnight(time.Now())}
	g.dialogue = make(chan botQuestion, 3)
	g.server.ID = 1
	t.Setenv("L2SOLO_WORLD_ONE_TRIO", "")
	t.Setenv("L2SOLO_WORLD_TWO_BOTS", "")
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
		if os.Getenv("TEST_TRIO_PACT") == "1" {
			testBartzPactStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_ROUTINE") == "1" {
			testBartzRoutineStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_REFERRAL") == "1" {
			testBartzReferralStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_INTEREST") == "1" {
			testBartzInterestStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_MEETUPS") == "1" {
			testBartzMeetupsStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_PROMISE") == "1" {
			testBartzPromiseStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_ARRIVAL") == "1" {
			testBartzArrivalStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RECRUIT") == "1" {
			testBartzRecruitStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_SITE") == "1" {
			t.Setenv("TEST_TRIO_RESALE", "1")
			t.Setenv("TEST_TRIO_TRANSFER", "1")
		}
		if os.Getenv("TEST_TRIO_CONTACT") == "1" {
			testBartzContactStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_AVAILABILITY") == "1" || os.Getenv("TEST_TRIO_CLAN_STATUS") == "1" {
			t.Setenv("TEST_TRIO_CLAN_GROWTH", "1")
		}
		if os.Getenv("TEST_TRIO_COACH") == "1" || os.Getenv("TEST_TRIO_OUTING") == "1" {
			t.Setenv("TEST_TRIO_RAID", "1")
		}
		if os.Getenv("TEST_TRIO_ESCORT") == "1" {
			t.Setenv("TEST_TRIO_TREASURY", "1")
		}
		if os.Getenv("TEST_TRIO_AFTER") == "1" || os.Getenv("TEST_TRIO_TRADETALK") == "1" || os.Getenv("TEST_TRIO_SHIFT") == "1" {
			t.Setenv("TEST_TRIO_STALLS", "1")
		}
		if os.Getenv("TEST_TRIO_FOOTPATH") == "1" {
			testBartzFootpathStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_TERMS") == "1" {
			testBartzTermsStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_TRAVEL_LOG") == "1" {
			testBartzTravelLogStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_NEARBY") == "1" {
			testBartzNearbyStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_OFFER") == "1" {
			testBartzOfferStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_STORY") == "1" {
			testBartzStoryStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_THREAD") == "1" {
			testBartzThreadStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_CAPTAIN") == "1" {
			testBartzCaptainStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RUMOR_NET") == "1" {
			testBartzRumorNetStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_STREET") == "1" {
			testBartzStreetStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_FOLLOW") == "1" {
			testBartzFollowStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RETURN") == "1" {
			testBartzReturnStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_PURCHASE") == "1" {
			testBartzPurchaseStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_JOURNEY") == "1" {
			testBartzJourneyStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_AID") == "1" {
			testBartzAidStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_REPLY") == "1" {
			testBartzReplyStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RECRUIT_DESK") == "1" {
			testBartzRecruitDeskStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RUMORS") == "1" {
			testBartzRumorsStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_SQUARE") == "1" {
			testBartzSquareStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_PUBLIC_PARTY") == "1" {
			testBartzPublicPartyStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_STANDING") == "1" {
			testBartzStandingStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_NEIGHBOURS") == "1" {
			testBartzNeighboursStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_FIELD_DEFENSE") == "1" {
			testBartzFieldDefenseStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_WITNESS") == "1" {
			testBartzWitnessStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_BAZAAR") == "1" {
			testBartzBazaarStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_HUNT_LESSON") == "1" {
			testBartzHuntLessonStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_OFFICER") == "1" {
			testBartzOfficerStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RECIPE_DEPOT") == "1" {
			testBartzRecipeDepotStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_TOWN_NAMES") == "1" {
			testBartzTownNamesStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_BANTER") == "1" {
			testBartzBanterStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_MARKET_TRIP") == "1" {
			testBartzMarketTripStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_PLACE") == "1" {
			testBartzPlaceStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_CLAN_REGULARS") == "1" {
			testBartzClanRegularsStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_NAVIGATOR") == "1" {
			testBartzNavigatorStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_SPELL_FLOW") == "1" {
			testBartzSpellFlowStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_URGENT") == "1" {
			testBartzUrgentStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_STALL_TIMEOUT") == "1" {
			testBartzStallTimeoutStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RAID_MODEL") == "1" {
			testBartzRaidModelStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_ROUTE") == "1" {
			testBartzRouteStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_RESTOCK") == "1" {
			t.Setenv("TEST_TRIO_SUPPLY", "1")
		}
		if os.Getenv("TEST_TRIO_PRODUCTION") == "1" {
			t.Setenv("TEST_TRIO_SPECIALTY", "1")
		}
		if os.Getenv("TEST_TRIO_COALITION") == "1" {
			t.Setenv("TEST_TRIO_MASS", "1")
			if os.Getenv("TEST_TRIO_RAID_TRAVEL") == "1" {
				t.Setenv("L2SOLO_BARTZ_COALITION_TRAVEL", "1")
			} else {
				t.Setenv("TEST_TRIO_RAID_BUY", "1")
			}
			t.Setenv("L2SOLO_BARTZ_COALITION", "1")
		}
		if os.Getenv("TEST_TRIO_LEDGER") == "1" {
			t.Setenv("TEST_TRIO_SUPPLY", "1")
			t.Setenv("L2SOLO_BARTZ_CLAN_LEDGER", "1")
		}
		if os.Getenv("TEST_TRIO_SPECIALTY") == "1" {
			t.Setenv("TEST_TRIO_DEMAND", "1")
			t.Setenv("L2SOLO_BARTZ_SPECIALTY", "1")
		}
		if os.Getenv("TEST_TRIO_SUPPLY") == "1" {
			t.Setenv("TEST_TRIO_TREASURY", "1")
		}
		if os.Getenv("TEST_TRIO_DEMAND") == "1" {
			t.Setenv("TEST_TRIO_STALLS", "1")
			t.Setenv("L2SOLO_BARTZ_DEMAND", "1")
			t.Setenv("L2SOLO_BARTZ_PRICE_HISTORY", "1")
			t.Setenv("L2SOLO_BARTZ_RESALE", "")
			t.Setenv("L2SOLO_BARTZ_COMPETITION", "")
		}
		if os.Getenv("TEST_TRIO_RAID") == "1" || os.Getenv("TEST_TRIO_MASS") == "1" || os.Getenv("TEST_TRIO_CLAN_GROWTH") == "1" ||
			os.Getenv("TEST_TRIO_RAID_TRAVEL") == "1" || os.Getenv("TEST_TRIO_CLAN_CREATE") == "1" ||
			os.Getenv("TEST_TRIO_RAID_KIT") == "1" || os.Getenv("TEST_TRIO_CLAN_FUND") == "1" ||
			os.Getenv("TEST_TRIO_RAID_BUY") == "1" || os.Getenv("TEST_TRIO_TREASURY") == "1" {
			testBartzRaidStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_PEER") == "1" || os.Getenv("TEST_TRIO_STALLS") == "1" || os.Getenv("TEST_TRIO_GIRAN_TRAVEL") == "1" || os.Getenv("TEST_TRIO_COMPETITION") == "1" || os.Getenv("TEST_TRIO_RESALE") == "1" {
			testBartzPeerStorage(t, g)
			return
		}
		if os.Getenv("TEST_TRIO_JOINT") == "1" {
			testJointHunt(t, g)
			return
		}
		if mixed {
			if os.Getenv("TEST_TRIO_CAREER") == "1" {
				upgrade, err := os.ReadFile("../../scripts/world_one_careers.sql")
				must(err)
				exec(string(upgrade))
				testCareerHunt(t, g)
				return
			}
			testMixedParty(t, g)
		}
		t.Run("client", func(t *testing.T) { testTrioClient(t, g) })
		if mixed {
			return
		}
		if t.Failed() {
			return
		}
	}
	if dur := os.Getenv("TEST_HUNT_DURATION"); dur != "" && os.Getenv("TEST_TRIO_PACK") != "" {
		testHunt500(t, g, dur)
		return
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
	resuming := false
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
				if resuming {
					// The trio resumes at saved positions. After a long hunt the
					// original observer may be several cells away from all three.
					checkResumedHunters(t, g, player, n)
				} else if len(player.peers) != n {
					t.Fatal("wrong visibility", len(player.peers))
				}
				for _, peer := range player.peers {
					if peer.actor.owner == player.user || peer.actor.roster() == nil || len(peer.actor.roster().members) != 3 {
						t.Fatal("unexpected party")
					}
				}
				t.Log("visible", len(player.peers))
				return
			}
		}
		t.Fatal("timeout", n)
	}
	wait(0)
	exec(enabled)
	wait(3)
	if os.Getenv("TEST_TRIO_PACK") == "" {
		exec(`UPDATE bot_profile SET revision=revision+1,settings=settings||'{"BotPopulation.ambientScenesEnabled":"true","BotPopulation.speechLanguage":"ru"}'::jsonb WHERE server_id=1`)
		wait(3)
		checkAmbientChat(t, player)
	}
	testHunterDialogue(t, g, player, exec)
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
	must(player.process(ctx, packet{0x38}.text("Куда идём после охоты?").ints(3)))
	select {
	case q := <-g.dialogue:
		if q.group == nil || q.player != player.actor || q.bot.name != "AldenVale" || q.text != "Куда идём после охоты?" {
			t.Fatal("unexpected party dialogue")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("missing party dialogue")
	}
	if err := (&worldTrio{g: g}).run(ctx); err == nil {
		t.Fatal("second owner")
	}
	if os.Getenv("TEST_TRIO_PACK") != "" {
		upgrade, e := os.ReadFile("../../scripts/world_one_population.sql")
		must(e)
		exec(string(upgrade))
		testSecondPopulation(t, raw, db, g)
		exec(`BEGIN; SET LOCAL ROLE l2solo_game; SELECT * FROM public.world_one_population_ready; ROLLBACK;`)
		var permitted bool
		must(db.QueryRowContext(ctx, `SELECT has_function_privilege('l2solo_game','public.ensure_world_one_starters(integer,integer)','EXECUTE') AND NOT has_function_privilege('l2solo_web','public.ensure_world_one_starters(integer,integer)','EXECUTE')`).Scan(&permitted))
		if !permitted {
			t.Fatal("starter allocation permissions")
		}
		resize := func(n int) {
			t.Helper()
			_, e := db.ExecContext(ctx, `UPDATE bot_profile SET revision=revision+1,settings=jsonb_set(settings,'{BotPopulation.maxPlayingPopulation}',to_jsonb($1::text)) WHERE server_id=1`, strconv.Itoa(n))
			must(e)
			deadline := time.Now().Add(20 * time.Second)
			for time.Now().Before(deadline) {
				select {
				case e := <-done:
					t.Fatalf("population stopped %v", e)
				case <-time.After(100 * time.Millisecond):
				}
				var active int
				must(db.QueryRowContext(ctx, `SELECT coalesce((SELECT active FROM local_bot_runtime r JOIN bot_profile p ON r.world=p.server_id AND p.revision=r.revision WHERE r.world=1),-1)`).Scan(&active))
				if active == n {
					t.Log("online", n)
					return
				}
			}
			t.Fatal("resize timeout", n)
		}
		resize(18)
		if r := player.actor.roster(); r == nil || len(r.members) != 4 {
			t.Fatal("guest disconnected")
		}
		g.mu.Lock()
		groups := map[*partyRoster]int{}
		for a := range g.chat {
			groups[a.roster()]++
		}
		g.mu.Unlock()
		if len(groups) != 6 || groups[nil] > 0 {
			t.Fatal("expected six parties", groups)
		}
		for _, n := range groups {
			if n != 3 && n != 4 {
				t.Fatal("incomplete party")
			}
		}
		for _, q := range []string{"UPDATE player_accounts SET disabled=false WHERE username='w1_starter_4'", "SELECT ensure_world_one_starters(1,2)", "SELECT ensure_world_one_starters(19,20)"} {
			if _, e = db.ExecContext(ctx, q); e == nil {
				t.Fatal("invalid allocation or unblock accepted")
			}
		}
		deadline := time.Now().Add(75 * time.Second)
		for {
			select {
			case e := <-done:
				t.Fatalf("population stopped %v", e)
			case <-time.After(time.Second):
			}
			var zones, earned int
			must(db.QueryRowContext(ctx, `SELECT count(DISTINCT starter),count(*) FILTER(WHERE xp>0) FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor`).Scan(&zones, &earned))
			if zones == 6 && earned == 18 {
				t.Log("all 18 earned XP in six zones")
				break
			}
			if time.Until(deadline) < time.Second {
				var missing string
				must(db.QueryRowContext(ctx, `SELECT string_agg(r.name||':'||r.starter,',') FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE xp=0`).Scan(&missing))
				t.Fatal("missing XP", missing)
			}
		}
		for _, n := range []int{7, 2, 1, 0, 19, 18, 3} {
			resize(n)
		}
	}
	exec(`UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"false","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`)
	wait(0)
	if player.actor.roster() != nil {
		t.Fatal("stale roster")
	}
	resuming = os.Getenv("TEST_TRIO_PACK") != ""
	exec(enabled)
	wait(3)
	cancel()
	must(<-done)
	must(player.syncPeers())
	if len(player.peers) != 0 || len(g.active) != 0 {
		t.Fatal("trio survived shutdown")
	}
}

func testSecondPopulation(t *testing.T, raw string, db *sql.DB, first *Game) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	install, err := os.ReadFile("../../scripts/world_two_population.sql")
	must(err)
	_, err = db.ExecContext(t.Context(), string(install))
	must(err)
	for _, q := range []string{"UPDATE player_accounts SET disabled=false WHERE username='w2_starter_1'", "SELECT ensure_world_two_starters(0,1)", "SELECT ensure_world_two_starters(19,19)"} {
		if _, err = db.ExecContext(t.Context(), q); err == nil {
			t.Fatal("unprotected", q)
		}
	}
	_, err = db.ExecContext(t.Context(), `BEGIN; SET LOCAL ROLE l2solo_game; SELECT * FROM public.world_two_population_ready; SELECT public.ensure_world_two_starters(1,18); ROLLBACK;`)
	must(err)
	secondary, err := sql.Open("pgx", raw+"&search_path=world_2")
	must(err)
	defer func() { _ = secondary.Close() }()
	g := &Game{autoLoot: true, db: db, active: map[string]bool{}, pending: map[string]pass{}, reference: first.reference}
	g.server.ID = 2
	if err = (&worldTrio{g: g}).run(t.Context()); err == nil {
		t.Fatal("accepted public schema")
	}
	g.db, g.q = secondary, storage.New(secondary)
	root := os.Getenv("TEST_TRIO_PACK")
	g.gamePack, err = loadGamePack(root, filepath.Join(root, "data/geodata"))
	must(err)
	t.Setenv("L2SOLO_WORLD_TWO_BOTS", "1")
	if !g.trioEnabled() {
		t.Fatal("second world disabled")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- (&worldTrio{g: g}).run(ctx) }()
	defer func() { cancel(); must(<-done) }()
	wait := func(target int) {
		t.Helper()
		until := time.Now().Add(12 * time.Second)
		for time.Now().Before(until) {
			var n int
			must(db.QueryRowContext(ctx, "SELECT active FROM public.local_bot_runtime WHERE world=2").Scan(&n))
			if n == target {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("second world target", target)
	}
	wait(18)
	a := g.Atlas()
	var bots int
	for _, actor := range a.Actors {
		if actor.Kind == "bot" {
			bots++
			if actor.Name == "AldenVale" {
				t.Fatal("first world leaked")
			}
		}
	}
	if bots != 18 || a.Server != 2 {
		t.Fatal(bots, a.Server)
	}
	_, err = db.ExecContext(ctx, `UPDATE bot_profile SET revision=revision+1,settings=settings||'{"BotPopulation.enabled":"false"}' WHERE server_id=2`)
	must(err)
	wait(0)
	var active int
	must(db.QueryRowContext(ctx, "SELECT active FROM public.local_bot_runtime WHERE world=1").Scan(&active))
	if active != 3 {
		t.Fatal("first population changed", active)
	}
}
