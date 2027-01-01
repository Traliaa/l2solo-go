package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"l2solo"
	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

// These are intentions for new accounts, never a character update. One
// rotation of the nine starters advances each class's own branch counter.
func qaPathsChoice(base int32, wave int) (int32, int32) {
	choices := map[int32][]int32{
		0:  {warriorPath.class, 4, roguePath.class},
		10: {11, 15},
		18: {elfKnightPath.class, elfScoutPath.class},
		25: {26, 29},
		31: {palusPath.class, assassinPath.class},
		38: {darkWizardPath.class, shillienPath.class},
		44: {raiderPath.class, monkPath.class},
		49: {shamanPath.class},
		53: {scavengerPath.class, artisanPath.class},
	}[base]
	if len(choices) == 0 || wave < 0 {
		return 0, 0
	}
	first := choices[wave%len(choices)]
	for _, path := range []fighterStep{bountyPath, warsmithPath} {
		if path.parent == first {
			return first, path.class
		}
	}
	routes := pr.Routes(int(first))
	if len(routes) == 0 {
		return first, 0
	}
	r := routes[(wave/len(choices))%len(routes)]
	if r.Parent != int(first) || pr.Parent(r.Class) != int(first) || r.Script() == "" || slices.Contains(r.Quests[:], 0) {
		return first, 0
	}
	return first, int32(r.Class)
}

func TestQAPathsChoice(t *testing.T) {
	if len(starters) != 9 {
		t.Fatal("unexpected CT0 starter roster")
	}
	for _, tc := range []struct {
		base          int32
		first, second []int32
	}{
		{0, []int32{1, 4, 7}, []int32{2, 3, 5, 6, 8, 9}},
		{10, []int32{11, 15}, []int32{12, 13, 14, 16, 17}},
		{18, []int32{19, 22}, []int32{20, 21, 23, 24}},
		{25, []int32{26, 29}, []int32{27, 28, 30}},
		{31, []int32{32, 35}, []int32{33, 34, 36, 37}},
		{38, []int32{39, 42}, []int32{40, 41, 43}},
		{44, []int32{45, 47}, []int32{46, 48}},
		{49, []int32{50}, []int32{51, 52}},
		{53, []int32{54, 56}, []int32{55, 57}},
	} {
		a, b := map[int32]bool{}, map[int32]bool{}
		for wave := range 6 {
			f, s := qaPathsChoice(tc.base, wave)
			a[f], b[s] = true, true
		}
		if !slices.Equal(slices.Sorted(maps.Keys(a)), tc.first) || !slices.Equal(slices.Sorted(maps.Keys(b)), tc.second) {
			t.Fatalf("base %d: %v %v", tc.base, a, b)
		}
	}
	// Report the ordinary planner's ceiling separately. Future production
	// coverage may grow without changing the CT0 reference roster above.
	current := map[int32]bool{}
	for first, fallback := range secondChoices {
		current[fallback] = true
		for _, path := range pr.Routes(int(first)) {
			current[int32(path.Class)] = true
		}
	}
	t.Logf("ordinary planner first keys=%v possible second targets=%v", slices.Sorted(maps.Keys(secondChoices)), slices.Sorted(maps.Keys(current)))
}

func TestQAPathsPostgres(t *testing.T) {
	if os.Getenv("TEST_TRIO_QA_PATHS") != "1" {
		t.Skip("requires QA_PATHS cluster")
	}
	raw, dir := os.Getenv("TEST_TRIO_DB"), os.Getenv("TEST_QA_PATHS_DIR")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" || filepath.Base(dir) != "data" || !strings.HasPrefix(filepath.Base(filepath.Dir(dir)), "bartz-pg-") || filepath.Dir(filepath.Dir(dir)) != filepath.Clean(os.TempDir()) {
		t.Fatal("requires a fresh local matrix cluster")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", raw)
	must(err)
	defer func() { must(db.Close()) }()
	var actual string
	var empty bool
	must(db.QueryRowContext(ctx, `SELECT current_setting('data_directory'),NOT EXISTS(SELECT FROM pg_tables WHERE schemaname='public') AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ('l2solo_game','l2solo_web'))`).Scan(&actual, &empty))
	if !empty || filepath.Clean(actual) != filepath.Clean(dir) {
		t.Fatal("unexpected or nonempty cluster")
	}
	goose.SetBaseFS(l2solo.Assets)
	must(goose.SetDialect("postgres"))
	must(goose.Up(db, "migrations"))
	exec := func(q string) { t.Helper(); _, err := db.ExecContext(ctx, q); must(err) }
	exec("CREATE ROLE l2solo_game; CREATE ROLE l2solo_web")
	trio, err := os.ReadFile("../../scripts/world_one_trio.sql")
	must(err)
	exec(string(trio))
	population, err := os.ReadFile("../../scripts/world_one_population.sql")
	must(err)
	owner, err := db.Conn(ctx)
	must(err)
	defer func() { must(owner.Close()) }()
	_, err = owner.ExecContext(ctx, "SET l2solo.nine_starters='on'")
	must(err)
	_, err = owner.ExecContext(ctx, string(population))
	must(err)
	_, err = owner.ExecContext(ctx, "RESET l2solo.nine_starters")
	must(err)
	// Legacy upgrade scripts must not silently revert this registry's
	// admission rules or remove its owner-selected capability column.
	for _, name := range []string{"world_one_racial_paths.sql", "world_one_second_paths.sql"} {
		legacy, e := os.ReadFile("../../scripts/" + name)
		must(e)
		if _, e = owner.ExecContext(ctx, string(legacy)); e == nil || !strings.Contains(e.Error(), "SQLSTATE 42P16") {
			t.Fatal("expected view incompatibility", name, e)
		}
		_, e = owner.ExecContext(ctx, "ROLLBACK")
		must(e)
	}
	if _, err = owner.ExecContext(ctx, "SELECT public.world_wipe_registry('public.world_one_starters','public',false)"); err == nil || !strings.Contains(err.Error(), "Invalid registry schema") {
		t.Fatal("six-class wipe must refuse nine-class registry", err)
	}
	alloc := func(a, b int) error {
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer func() {
			if err := tx.Rollback(); err != nil && err != sql.ErrTxDone {
				t.Error(err)
			}
		}()
		if _, e = tx.ExecContext(ctx, "SET LOCAL ROLE l2solo_game; SET LOCAL l2solo.nine_starters='off'"); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "SELECT public.ensure_world_one_starters($1,$2)", a, b); e != nil {
			return e
		}
		return tx.Commit()
	}
	if alloc(4, 4) == nil {
		t.Fatal("disabled profile admitted a starter")
	}
	exec(`UPDATE bot_profile SET settings=settings||'{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"57"}'::jsonb WHERE server_id=1`)
	for _, bounds := range [][2]int{{3, 4}, {4, 22}, {57, 58}} {
		if alloc(bounds[0], bounds[1]) == nil {
			t.Fatal("accepted invalid range", bounds)
		}
	}
	var before []trioID
	plans := map[int32][2]int32{}
	for pass := range 2 {
		for i := 4; i <= 57; i += 18 {
			must(alloc(i, i+17))
		}
		must(alloc(12, 29))
		rows, err := db.QueryContext(ctx, `SELECT r.slot,r.username,r.actor,r.name,c.class_id,c.pos_x,c.pos_y,c.pos_z
 FROM world_one_population_ready r JOIN interlude_characters c ON c.object_id=r.actor
 WHERE r.starter=c.class_id AND r.first_class=c.class_id AND r.normal_paths=(r.slot>3)
 AND c.xp=0 AND c.sp=0 ORDER BY r.slot`)
		must(err)
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, reference: midnight(time.Now())}
		g.server.ID = 1
		g.classes = fixtureRoster()
		g.mods = &statMods{}
		g.kits = map[int32]json.RawMessage{}
		var ids []trioID
		for rows.Next() {
			var slot int
			var id trioID
			var start point
			must(rows.Scan(&slot, &id.user, &id.id, &id.name, &id.class, &start.x, &start.y, &start.z))
			if slot != len(ids)+1 || slot >= 4 && id.user != fmt.Sprintf("w1_starter_%d", slot) {
				t.Fatal("unexpected identity", slot)
			}
			order := [...]int32{0, 10, 18, 31, 44, 53, 25, 38, 49}
			if slot >= 4 && id.class != order[(slot-4)%len(order)] {
				t.Fatal("wrong starter", slot, id.class)
			}
			if want, ok := map[int32]point{25: {46045, 41251, -3440}, 38: {28295, 11063, -4224}, 49: {-56733, -113459, -690}}[id.class]; ok && start != want {
				t.Fatal("wrong mystic spawn", slot, start)
			}
			f, ok := g.classes[id.class]
			if !ok {
				t.Fatal("not a starter", id)
			}
			f.hp, f.mp, f.mods = 100, 100, g.mods
			f.points = []point{start}
			g.classes[id.class] = f
			g.kits[id.class] = json.RawMessage("[]")
			ids = append(ids, id)
		}
		must(rows.Err())
		must(rows.Close())
		if len(ids) != 57 || pass > 0 && !slices.Equal(ids, before) {
			t.Fatal("missing or changed roster", len(ids))
		}
		before = ids
		w := worldTrio{g: g}
		w.campus.racial = true
		must(w.open(ctx, ids))
		base, first, second := map[int32]int{}, map[int32]int{}, map[int32]int{}
		for i, s := range w.members[3:] {
			c := s.selected.ClassID
			if s.qaPilot || !s.worldBot || !s.ownsCharacter() || s.base().level != 1 || s.selected.Xp != 0 || s.selected.Sp != 0 {
				t.Fatal("unexpected entry", s.user)
			}
			f, branch := qaPathsChoice(c, i/9)
			if pass > 0 && plans[s.selected.ObjectID] != [2]int32{f, branch} {
				t.Fatal("plan changed on reentry", s.user)
			}
			plans[s.selected.ObjectID] = [2]int32{f, branch}
			base[c]++
			first[f]++
			second[branch]++
		}
		must(w.close())
		if pass == 0 {
			// A second installation cannot change the layout of an existing pool.
			if _, err = owner.ExecContext(ctx, string(population)); err == nil {
				t.Fatal("accepted reinstall")
			}
			_, err = owner.ExecContext(ctx, "ROLLBACK")
			must(err)
		}
		for _, tpl := range starters {
			if base[tpl.class] != 6 {
				t.Fatal("starter distribution", base)
			}
		}
		if len(first) != 18 || len(second) != 31 || first[0] != 0 || second[0] != 0 {
			t.Fatal("incomplete choices", first, second)
		}
		t.Logf("pass %d admitted starters=%v planned first=%v second=%v", pass+1, base, first, second)
	}
}
