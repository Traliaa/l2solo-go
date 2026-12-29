package interlude

import (
	"database/sql"
	"fmt"
	"l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"
)

func TestProfessionEntry(t *testing.T) {
	socket := os.Getenv("LW_TEST_SOCKET")
	if !regexp.MustCompile(`^/tmp/ct0-professions\.[a-zA-Z0-9]{8}$`).MatchString(socket) {
		t.Skip("requires disposable profession lab")
	}
	root := os.Getenv("TEST_CT0_0127")
	t.Setenv("CT0_REQUIRE_JSON", "1")
	t.Setenv("CT0_ADVANCED_DIR", os.Getenv("TEST_ADVANCED_DIR"))
	t.Setenv("CT0_QUEST212_DIR", os.Getenv("TEST_QUEST212_PAGES"))
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	before := string(p.classes.templates())
	must(p.loadProfessionTrees(root))
	if before != string(p.classes.templates()) {
		t.Fatal("starter list changed")
	}
	db, err := sql.Open("pgx", "host="+socket+" user=postgres dbname=postgres sslmode=disable")
	must(err)
	defer func() { must(db.Close()) }()
	ctx := t.Context()
	rows, err := db.QueryContext(ctx, "SELECT DISTINCT item_id FROM interlude_items")
	must(err)
	for rows.Next() {
		var id int32
		must(rows.Scan(&id))
		if _, ok := p.defs[id]; !ok {
			d, e := p.readItem(root, id)
			if e != nil {
				t.Fatal(id, e)
			}
			p.defs[id] = d
		}
	}
	must(rows.Err())
	must(rows.Close())
	rows, err = db.QueryContext(ctx, "SELECT DISTINCT owner_name,class_id,coalesce(master,0),coalesce(action,0),coalesce(target,class_id) FROM interlude_characters c JOIN trial_test_vars v ON c.object_id=v.character_id LEFT JOIN trial_test_choice x USING(character_id) ORDER BY class_id")
	must(err)
	defer func() { must(rows.Close()) }()
	visited := map[int32]bool{}
	for rows.Next() {
		var owner string
		var class, initial int32
		var master, action int
		must(rows.Scan(&owner, &initial, &master, &action, &class))
		if !profession.IsAdvanced(int(class)) {
			continue
		}
		if visited[class] {
			t.Fatal("duplicate class", class)
		}
		visited[class] = true
		t.Run(owner, func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(class, err)
				}
			}
			if len(p.classes[class].points) != 0 {
				t.Fatal("non-starter has spawn")
			}
			pos := p.classes[0].points[0]
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3 WHERE owner_name=$4", pos.x, pos.y, pos.z, owner)
			check(err)
			q := storage.New(db)
			for visit := 0; visit <= 2; visit++ {
				items, err := q.ListInterludeItems(ctx, owner)
				check(err)
				s := &play{ctx: ctx, user: owner, game: &Game{db: db, q: q, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}}
				check(s.list(ctx))
				check(s.process(ctx, packet{13}.ints(0)))
				check(s.process(ctx, packet{3}))
				if visit == 0 && master != 0 {
					if s.selected.ClassID != initial {
						t.Fatal("wrong parent", initial)
					}
					bag := map[int]int{}
					for _, item := range s.bag() {
						bag[int(item.ItemID)] += int(item.Quantity)
					}
					route, ok := profession.Promotion(master, int(initial), action, int(s.base().level), bag)
					if !ok || route.Class != int(class) {
						t.Fatal("master refused", master, action, initial, class, bag)
					}
					step := fighterStep{class: class, parent: initial, level: 40, coupon: 8870}
					for _, proof := range route.Proofs() {
						step.proofs = append(step.proofs, int32(proof))
					}
					_, err = s.attemptPromotion(step)
					check(err)
					if s.count(8870) != 15 || s.selected.ClassID != class {
						t.Fatal("transfer failed", class)
					}
					for _, proof := range step.proofs {
						if s.count(proof) != 0 {
							t.Fatal("unconsumed mark", proof)
						}
					}
					_, err = s.attemptPromotion(step)
					check(err)
					if s.count(8870) != 15 {
						t.Fatal("duplicate coupons")
					}
					s.leave()
					continue
				}
				if master != 0 && s.count(8870) != 15 {
					t.Fatal("missing coupons")
				}
				if s.selected.ClassID != class || s.actor == nil || len(s.bag()) != len(items) {
					t.Fatal("invalid entry", class)
				}
				s.leave()
			}
		})
	}
	must(rows.Err())
	if len(visited) != 58 {
		t.Fatal("missing classes", len(visited))
	}
}

func TestProfessionPopulation(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	wd := os.Getenv("LW_TRIAL_FIXTURES")
	if wd == "" || root == "" {
		t.Skip("requires private CT0 pack and compiled trials")
	}
	t.Setenv("CT0_REQUIRE_JSON", "1")
	t.Setenv("CT0_ADVANCED_DIR", os.Getenv("TEST_ADVANCED_DIR"))
	t.Setenv("CT0_QUEST212_DIR", os.Getenv("TEST_QUEST212_PAGES"))
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	wanted := map[int32]bool{}
	dynamic := map[int32]bool{}
	var start []int
	paths, err := filepath.Glob(filepath.Join(wd, "*.json"))
	must(err)
	if len(paths) != 20 {
		t.Fatal("missing trials")
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		must(err)
		q, err := profession.ReadRules(raw)
		must(err)
		start = append(start, q.AddStartNpc...)
		for _, n := range q.Summons {
			dynamic[int32(n)] = true
		}
		for _, ids := range [][]int{q.AddTalkId, q.AddAttackId, q.AddKillId} {
			for _, id := range ids {
				wanted[int32(id)] = true
			}
		}
	}
	for id := 70; id <= 98; id++ {
		paths, err := filepath.Glob(filepath.Join(os.Getenv("LW_SAGA_FIXTURES"), "classes", fmt.Sprintf("Q%05d_*.java", id)))
		must(err)
		if len(paths) != 1 {
			t.Fatal(id)
		}
		raw, err := os.ReadFile(paths[0])
		must(err)
		q, err := profession.ParseSaga(id, raw)
		must(err)
		start = append(start, q.NPC[0])
		for i, n := range q.NPC {
			if i != 4 {
				wanted[int32(n)] = true
			}
		}
	}
	for _, id := range []int32{27214, 27215, 27216, 21646, 21647, 21648, 21649, 21650, 21651} {
		wanted[id] = true
	}
	for id := range dynamic {
		delete(wanted, id)
	}
	initial := p.report.NPCs
	must(p.appendProfessionSpawns(root, wanted))
	served := map[int32]bool{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			served[n.data.ID] = true
		}
	}
	var missing []int
	for id := range wanted {
		if !served[id] {
			missing = append(missing, int(id))
		}
	}
	for id := range dynamic {
		if served[id] {
			t.Errorf("scripted spawn %d present without event", id)
		}
	}
	t.Logf("%d scripted spawn types kept separate", len(dynamic))
	slices.Sort(missing)
	if !slices.Equal(missing, []int{20279}) || !served[20235] {
		t.Fatal("unexpected static spawn gaps", missing)
	}
	for _, id := range start {
		if !served[int32(id)] {
			t.Errorf("missing starter %d", id)
		}
	}
	t.Logf("added %d spawns, %d/%d templates present, absent fixed %v", p.report.NPCs-initial, len(wanted)-len(missing), len(wanted), missing)
}
