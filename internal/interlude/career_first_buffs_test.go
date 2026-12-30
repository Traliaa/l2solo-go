package interlude

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func checkFirstBoons(t *testing.T, p gamePack) {
	type lesson struct{ id, rank, level, cost, book int32 }
	trees := map[int32][]lesson{
		15: {{1085, 1, 20, 3300, 1401}, {1077, 1, 25, 6900, 1398}, {1191, 1, 30, 13000, 1414}, {1085, 2, 35, 21000, 0}},
		26: {{1182, 1, 25, 6100, 1412}},
		29: {{1087, 1, 25, 6500, 1402}},
		42: {{1059, 1, 25, 6500, 1391}, {1077, 1, 25, 6500, 1398}, {1189, 1, 35, 23000, 1413}},
	}
	// Even at high character level, a first profession cannot buy a second-class rank.
	for class, tpl := range p.classes {
		if profession.IsAdvanced(int(class)) {
			continue
		}
		s := play{game: &Game{gamePack: p}}
		var got []lesson
		for _, v := range s.lessons(tpl, nil) {
			if secondBoon(v.ID).ranks == 0 {
				continue
			}
			var book int32
			if len(v.Books) > 0 {
				if len(v.Books) != 1 || v.Books[0].Count != 1 {
					t.Fatal("books", v.ID, v.Books)
				}
				book = v.Books[0].ID
			}
			got = append(got, lesson{v.ID, v.Level, v.Required, v.Cost, book})
		}
		if len(got) != len(trees[class]) {
			t.Fatalf("class %d lessons %v want %v", class, got, trees[class])
		}
		for _, expected := range trees[class] {
			if !slices.Contains(got, expected) {
				t.Fatal(class, expected, got)
			}
		}
	}
	for class, lessons := range trees {
		for _, route := range profession.Routes(int(class)) {
			t.Run(fmt.Sprintf("%d_to_%d", class, route.Class), func(t *testing.T) {
				ctx, open, db, c := quest404Database(t)
				must := func(err error) {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
				}
				pos := p.classes[0].points[0]
				_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=$2,pos_x=$3,pos_y=$4,pos_z=$5,sp=500000 WHERE object_id=$1", c.id, class, pos.x, pos.y, pos.z)
				must(err)
				conn := open()
				g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
				var s *play
				defer func() {
					if s != nil {
						s.leave()
					}
				}()
				login := func(level int32) {
					t.Helper()
					if s != nil {
						s.leave()
					}
					_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
					must(err)
					s = &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
					must(s.list(ctx))
					must(s.process(ctx, packet{13}.ints(0)))
					must(s.process(ctx, packet{3}))
				}
				give := func(id int32) {
					_, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, id)
					must(err)
					must(s.loadBags(ctx))
				}
				buy := func(id, rank int32) { must(s.process(ctx, packet{0x6c}.ints(id, rank, 0))) }
				sp := int32(500000)
				learned := map[int32]int32{}
				verify := func() {
					t.Helper()
					if s.selected.Sp != sp {
						t.Fatalf("SP %d want %d", s.selected.Sp, sp)
					}
					for id, rank := range learned {
						if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == id && d.DisplayLevel == rank && d.Attack.peerShield() }) {
							t.Fatal("lost lesson", id, rank)
						}
					}
				}
				if class == 15 {
					login(35)
					visitClassTeacher(t, s)
					buy(1085, 2)
					verify()
				}
				for _, v := range lessons {
					login(v.level - 1)
					visitClassTeacher(t, s)
					if slices.ContainsFunc(s.available(), func(x skillLearn) bool { return x.ID == v.id && x.Level == v.rank }) {
						t.Fatal("early lesson", v.id)
					}
					buy(v.id, v.rank)
					verify()
					login(v.level)
					visitClassTeacher(t, s)
					buy(v.id, v.rank+1)
					verify()
					if v.book != 0 {
						buy(v.id, v.rank)
						verify()
						give(v.book)
					}
					for _, change := range []string{"class_id=0", "xp=0", "sp=0"} {
						_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET "+change+" WHERE object_id=$1", c.id)
						must(err)
						buy(v.id, v.rank)
						verify()
						_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=$2,xp=$3,sp=$4 WHERE object_id=$1", c.id, class, p.experience.ToLevel[v.level], sp)
						must(err)
					}
					buy(v.id, v.rank)
					sp -= v.cost
					learned[v.id] = v.rank
					verify()
					buy(v.id, v.rank)
					verify()
					if v.book != 0 && s.count(v.book) != 0 {
						t.Fatal("book not consumed", v.book)
					}
				}
				login(40)
				verify()
				visitClassTeacher(t, s)
				for _, v := range [][2]int32{{1086, 1}, {1240, 1}, {1242, 1}, {1085, 3}, {1077, 2}, {1087, 2}, {1059, 2}} {
					buy(v[0], v[1])
				}
				verify()
				for _, proof := range route.Proofs() {
					give(int32(proof))
				}
				careerTransfer(t, s, route)
				verify()
				login(40)
				verify()
				login(56)
				verify()
				for id, rank := range learned {
					next := slices.ContainsFunc(s.available(), func(v skillLearn) bool { return v.ID == id && v.Level == rank+1 })
					if next != (route.Class != 16 && route.Class != 28) {
						t.Fatal("next rank after transfer", route.Class, id, rank, next)
					}
				}
				if int(s.selected.ClassID) != route.Class {
					t.Fatal("promotion", s.selected.ClassID)
				}
			})
		}
	}
}
